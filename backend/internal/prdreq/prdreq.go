// Package prdreq — разбор требований PRD без LLM: атомарные требования
// (пункты списков и предложения с модальными глаголами) и ключевые термины
// (латинские названия и термины в кавычках). Вынесено из internal/api
// (ADR-068, B1 MR-23).
package prdreq

import (
	"regexp"
	"sort"
	"strings"

	"arcspace/backend/internal/textsim"
	"arcspace/backend/internal/wbsapi"
)

var (
	reqListRe = regexp.MustCompile(`^\s*(?:[-*•–]|\d+[.)])\s+(.+)$`)
	// \b в RE2 — только ASCII, поэтому границы слова для кириллицы явные.
	reqModalRe    = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}])(должен|должна|должно|должны|необходимо|требуется|обязан\p{L}*|позволя\p{L}*|может|могут|shall|must|should)(?:$|[^\p{L}\p{N}])`)
	sentenceSplit = regexp.MustCompile(`[.!?;]\s+`)
	latinTermRe   = regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9+#.\-]{2,}\b`)
	quotedTermRe  = regexp.MustCompile(`«([^»]{2,60})»|"([^"]{2,60})"`)
	mdHeadingRe   = regexp.MustCompile(`^\s*#+\s`)
	// Разделы PRD, из которых не берутся требования к WBS: контекст и
	// обоснование, исключённое из пилота, допущения, вопросы и NFR (NFR
	// реализуются архитектурой, а не отдельными стори).
	reqSkipSectionRe = regexp.MustCompile(`(?i)out of scope|вне (рамок|скоуп)|backlog|бэклог|следующ\p{L}* фаз|проблем|контекст|\broi\b|метрик|цел[ьи] проекта|опци|guardrail|assumption|допущени|constraint|ограничени|уточня|вопрос|non-functional|\bnfr\b|нефункц|среда развёртыв|инфраструктур|контракт|on-premise|команда|риск|глоссар|обозначени`)
	// Строки-обоснования внутри эпиков и стори.
	reqSkipLineRe = regexp.MustCompile(`(?i)^(бизнес-ценность|не входит|definition of ready|опция\.)`)
	// Пометки в скобках: «(Допущение: …)», «(см. …)» — не суть требования.
	reqRemarkRe = regexp.MustCompile(`\s*\([^()]*\)`)
)

// reqStop — служебные слова требований (основы Stems), не несущие предмета.
var reqStop = map[string]bool{"долж": true, "необ": true, "треб": true, "обяз": true, "позв": true,
	"може": true, "могу": true, "сист": true, "чтоб": true, "быть": true, "что": true,
	"как": true, "это": true, "все": true, "при": true, "не": true, "shal": true, "must": true, "shou": true}

var latinStop = map[string]bool{"the": true, "and": true, "for": true, "with": true, "from": true,
	"this": true, "that": true, "are": true, "not": true, "can": true, "will": true, "should": true,
	"must": true, "may": true, "all": true, "any": true, "via": true, "per": true, "etc": true, "www": true,
	"http": true, "https": true, "com": true,
	// Слова шаблона PRD и BDD-критериев.
	"given": true, "when": true, "then": true, "user": true, "story": true, "epic": true,
	"definition": true, "ready": true, "done": true, "acceptance": true, "criteria": true,
	"draft": true, "baseline": true, "scope": true, "backlog": true, "important": true,
	"critical": true, "nice": true, "have": true, "out": true, "in": true}

var (
	mdTableSepRe = regexp.MustCompile(`^\s*\|?\s*:?-{3,}`)
	// termIDRe — идентификаторы пунктов документа: ep-01, ep-01-st-02, ac1, us-003.
	termIDRe = regexp.MustCompile(`^[a-z]{1,3}-?\d+(?:-[a-z]{1,3}-?\d+)*$`)
)

// Stems — основы слов требования без служебных слов.
func Stems(s string) map[string]bool {
	st := textsim.Stems(s)
	for k := range st {
		if reqStop[k] {
			delete(st, k)
		}
	}
	return st
}

// ExtractRequirements — атомарные требования PRD: пункты списков и
// предложения с модальными глаголами. Без LLM; порядок — как в тексте.
func ExtractRequirements(prd string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if len([]rune(s)) < 20 || len(Stems(s)) < 2 {
			return
		}
		k := strings.Join(strings.Fields(wbsapi.LowerNoYo(s)), " ")
		if !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}
	skip, skipLevel := false, 0
	for _, line := range strings.Split(prd, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" {
			continue
		}
		if mdHeadingRe.MatchString(line) {
			level := len(line) - len(strings.TrimLeft(line, "#"))
			if skip && level > skipLevel {
				continue
			}
			skip, skipLevel = reqSkipSectionRe.MatchString(line), level
			continue
		}
		if skip || reqSkipLineRe.MatchString(line) {
			continue
		}
		line = reqRemarkRe.ReplaceAllString(line, "")
		if m := reqListRe.FindStringSubmatch(line); m != nil {
			add(m[1])
			continue
		}
		for _, s := range sentenceSplit.Split(line, -1) {
			if reqModalRe.MatchString(s) {
				add(s)
			}
		}
	}
	return out
}

// KeyTerms — ключевые термины PRD: латинские названия (технологии, системы,
// аббревиатуры) и термины в кавычках. Оба списка отсортированы.
func KeyTerms(prd string) (latin []string, quoted []string) {
	l, q := map[string]bool{}, map[string]bool{}
	// Латинские термины — из текста, без заголовков и шапок таблиц шаблона PRD
	// ("Business Frame", "| Метрика | Baseline |"), без id (EP-01-ST-02, AC1).
	lines := strings.Split(prd, "\n")
	for i, line := range lines {
		if mdHeadingRe.MatchString(line) || mdTableSepRe.MatchString(line) ||
			(i+1 < len(lines) && mdTableSepRe.MatchString(lines[i+1])) {
			continue
		}
		for _, m := range latinTermRe.FindAllString(line, -1) {
			w := strings.ToLower(strings.TrimRight(m, ".-"))
			if len(w) >= 3 && !latinStop[w] && !termIDRe.MatchString(w) {
				l[w] = true
			}
		}
	}
	for _, m := range quotedTermRe.FindAllStringSubmatch(prd, -1) {
		t := m[1]
		if t == "" {
			t = m[2]
		}
		if len(textsim.Stems(t)) > 0 {
			q[wbsapi.LowerNoYo(strings.TrimSpace(t))] = true
		}
	}
	return sortedKeys(l), sortedKeys(q)
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
