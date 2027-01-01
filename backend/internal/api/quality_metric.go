package api

// Мера качества и связности архитектуры Q (0..100) поверх артефактов проекта:
// PRD, схемы C1/C2/C3/Deploy/Sequence/ERD, OpenAPI, WBS (фазы, эпики, стори,
// задачи) и нормирование. Дополняет штрафной скор консистентности (он входит
// в Q измерением «гигиена»). Детерминирована: без LLM, все обходы map
// отсортированы, один вход — один отчёт.
//
// Q = G_hard · 100 · Π M_i^{w_i} (взвешенное геометрическое среднее применимых
// измерений, веса перенормируются). G_hard = 0 при blocker-находках.

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

const qualityMetricVersion = "q2"

// Пороги вердикта Q.
const (
	qualityPass    = 85.0
	qualityFail    = 70.0
	qualityDimPass = 0.75
	qualityDimFail = 0.60
	qualityFloor   = 0.01 // нижняя граница M_i, чтобы log(0) не обнулял Q
	// qualitySevere — компонента ниже порог·qualitySevere — грубое нарушение,
	// вердикт fail (схема без связей, WBS без стори), а не warn.
	qualitySevere    = 0.8
	qualityMaxMisses = 10
)

type QualityComponent struct {
	Key        string   `json:"key"`
	Title      string   `json:"title"`
	Value      float64  `json:"value"`
	Num        int      `json:"num,omitempty"`
	Den        int      `json:"den,omitempty"`
	Weight     float64  `json:"weight"`
	Applicable bool     `json:"applicable"`
	Misses     []string `json:"misses,omitempty"`
}

type QualityDimension struct {
	Key        string             `json:"key"`
	Title      string             `json:"title"`
	Value      float64            `json:"value"`
	Weight     float64            `json:"weight"`
	Applicable bool               `json:"applicable"`
	Components []QualityComponent `json:"components"`
}

type QualityReport struct {
	Version    string             `json:"version"`
	Q          float64            `json:"q"`
	Verdict    string             `json:"verdict"` // pass|warn|fail|blocked|insufficient
	Dimensions []QualityDimension `json:"dimensions"`
	// Violations — нарушенные жёсткие пороги компонент (вердикт pass невозможен;
	// ниже порог·qualitySevere — fail).
	Violations []string `json:"violations,omitempty"`
}

// Веса измерений (сумма 1).
var qualityWeights = []struct {
	key, title string
	w          float64
}{
	{"k_arch", "Межсхемное покрытие", 0.25},
	{"t_prd", "Трассируемость PRD → WBS", 0.20},
	{"t_arch", "Связь задач и архитектуры", 0.15},
	{"c_graph", "Связность графа", 0.10},
	{"w_struct", "Целостность WBS", 0.10},
	{"n_norm", "Нормирование", 0.10},
	{"h", "Гигиена (проверки консистентности)", 0.10},
}

// qualityThresholds — жёсткие пороги компонент: "измерение.компонента" → минимум.
var qualityThresholds = map[string]float64{
	"k_arch.c2_deploy":        0.9,
	"k_arch.completeness":     1.0,
	"k_arch.c3_c2":            1.0,
	"k_arch.seq_api":          0.9,
	"t_prd.requirements":      0.9,
	"t_prd.stories_tasks":     1.0,
	"t_arch.arch_coverage":    0.85,
	"t_arch.task_precision":   0.9,
	"c_graph.arch_lcc":        0.95,
	"c_graph.arch_no_orphans": 0.98,
	"w_struct.tree":           1.0,
	"n_norm.hours_coverage":   0.6,
}

func ratio(num, den int) float64 {
	if den == 0 {
		return 0
	}
	return float64(num) / float64(den)
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

func capMisses(m []string) []string {
	if len(m) > qualityMaxMisses {
		return append(m[:qualityMaxMisses:qualityMaxMisses], fmt.Sprintf("… ещё %d", len(m)-qualityMaxMisses))
	}
	return m
}

func comp(key, title string, w float64, num, den int, misses []string) QualityComponent {
	return QualityComponent{Key: key, Title: title, Weight: w, Num: num, Den: den,
		Applicable: den > 0, Value: round3(ratio(num, den)), Misses: capMisses(misses)}
}

func compValue(key, title string, w, v float64) QualityComponent {
	return QualityComponent{Key: key, Title: title, Weight: w, Applicable: true, Value: round3(v)}
}

// weightedMean — среднее применимых компонент с перенормировкой весов.
func weightedMean(cs []QualityComponent) (float64, bool) {
	sum, wsum := 0.0, 0.0
	for _, c := range cs {
		if c.Applicable {
			sum += c.Weight * c.Value
			wsum += c.Weight
		}
	}
	if wsum == 0 {
		return 0, false
	}
	return sum / wsum, true
}

// ─── WBS-вход ────────────────────────────────────────────────────────────────

type qualityWBS struct {
	Phases  []WBSPhase
	Epics   []WBSEpic
	Stories []WBSStory
	Tasks   []WBSTask // основной трек (полная разработка; если её нет — AI)
	AIOnly  bool
}

func qualityWBSFrom(in CheckInput) qualityWBS {
	var w qualityWBS
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(in.WBS.Phases, &w.Phases)
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(in.WBS.Epics, &w.Epics)
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(in.WBS.Stories, &w.Stories)
	all := in.TaskDetails
	if len(all) == 0 {
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
		_ = json.Unmarshal(in.WBS.Tasks, &all)
	}
	var full, ai []WBSTask
	for _, t := range all {
		if taskTrack(t) == TrackAI {
			ai = append(ai, t)
		} else {
			full = append(full, t)
		}
	}
	w.Tasks = full
	if len(full) == 0 && len(ai) > 0 {
		w.Tasks, w.AIOnly = ai, true
	}
	return w
}

// ─── K_arch: межсхемное покрытие ──────────────────────────────────────────

var nonDBTechRe = regexp.MustCompile(`(?i)redis|memcache|kafka|rabbit|nats|queue|очеред|кэш|cache`)

// apiServiceSegRe — сегменты путей API, которые не ресурсы предметной области.
var apiServiceSegRe = regexp.MustCompile(`^(auth|login|logout|token|refresh|me|health|healthz|ready|readyz|live|metrics|docs|openapi|swagger|version|export|import|search|status|webhooks?|callback)$`)

// resourceStem — грубая основа слова ресурса: без мн. числа, первые 5 букв
// (approve ~ approvals, submit ~ submissions).
func resourceStem(w string) string {
	w = identStem(w)
	if len(w) > 5 {
		return w[:5]
	}
	return w
}

func qualityKArch(f archFacts) QualityDimension {
	d := QualityDimension{Key: "k_arch"}
	var cs []QualityComponent

	// 1. Внешние системы C1 → C2 ∪ Deploy.
	if ext := elemsOfKind(f.C1.Elems, kindExternal); len(ext) > 0 && (f.C2.Present || f.Deploy.Present) {
		n, dd, miss := coverElems(ext, elemsOfKind(append(append([]archElem{}, f.C2.Elems...), f.Deploy.Elems...), kindExternal, kindSystem))
		cs = append(cs, comp("c1_ext", "Внешние системы C1 есть в C2/Deploy", 0.15, n, dd, miss))
	}
	// 2. Контейнеры C2 → Deploy.
	if conts := elemsOfKind(f.C2.Elems, kindContainer); len(conts) > 0 && f.Deploy.Present {
		n, dd, miss := coverElems(conts, elemsOfKind(f.Deploy.Elems, kindContainer))
		cs = append(cs, comp("c2_deploy", "Контейнеры C2 развёрнуты в Deploy", 0.20, n, dd, miss))
	}
	// 3. Граница и внешние зависимости C3 → C2.
	if f.C3.Present && f.C2.Present {
		var src []archElem
		for _, e := range f.C3.Elems {
			if e.ContainerBoundary || (e.Parent == "" && (e.Kind == kindContainer || e.Kind == kindExternal || e.Kind == kindSystem)) {
				src = append(src, e)
			}
		}
		n, dd, miss := coverElems(src, f.C2.Elems)
		cs = append(cs, comp("c3_c2", "Граница и зависимости C3 есть в C2", 0.15, n, dd, miss))
	}
	// 4. Участники Sequence → C1 ∪ C2 ∪ C3.
	if len(f.Seq.Participants) > 0 && (f.C1.Present || f.C2.Present) {
		dst := append(append(append([]archElem{}, f.C1.Elems...), f.C2.Elems...), f.C3.Elems...)
		n, dd, miss := coverElems(f.Seq.Participants, dst)
		cs = append(cs, comp("seq_c4", "Участники Sequence есть на схемах C4", 0.15, n, dd, miss))
	}
	// 5. Эндпоинты Sequence → OpenAPI.
	if len(f.Seq.Endpoints) > 0 && f.API.Present {
		paths := map[string]bool{}
		for _, p := range f.API.Paths {
			paths[p] = true
		}
		n := 0
		var miss []string
		for _, ep := range f.Seq.Endpoints {
			if paths[ep] {
				n++
			} else {
				miss = append(miss, ep)
			}
		}
		cs = append(cs, comp("seq_api", "Эндпоинты Sequence есть в OpenAPI", 0.15, n, len(f.Seq.Endpoints), miss))
	}
	// 6. Ресурсы OpenAPI → таблицы ERD. Только в одну сторону: служебные
	// таблицы (чанки, уровни, связи многие-ко-многим) своего API не имеют.
	if f.API.Present && len(f.ER.Tables) > 0 {
		// Ресурс — каждый статический сегмент пути: /calls/{id}/scores → calls, scores;
		// сегменты входа и служебные (auth, login, health, export…) не ресурсы.
		res := map[string]bool{}
		for _, p := range f.API.Paths {
			for _, seg := range strings.Split(p, "/") {
				if c := canonID(seg); c != "" && seg != "{}" && !apiServiceSegRe.MatchString(c) {
					res[c] = true
				}
			}
		}
		// Слова имён таблиц: chat_sessions → chat, session; reference_solutions → reference, solution.
		tableWords := map[string]bool{}
		for _, t := range f.ER.Tables {
			for _, s := range []string{t.ID, t.Label} {
				for _, w := range strings.Split(canonID(s), "_") {
					if len(w) >= 3 {
						tableWords[resourceStem(w)] = true
					}
				}
			}
		}
		if len(res) > 0 {
			n := 0
			var miss []string
			for _, r := range sortedKeys(res) {
				hit := false
				for _, w := range strings.Split(r, "_") {
					if len(w) >= 3 && tableWords[resourceStem(w)] {
						hit = true
					}
				}
				if hit {
					n++
				} else {
					miss = append(miss, "api /"+r)
				}
			}
			cs = append(cs, comp("api_er", "Ресурсы API есть в ERD", 0.10, n, len(res), miss))
		}
	}
	// 7. БД в C2 → ERD не пуст.
	if f.C2.Present {
		hasDB := false
		for _, e := range elemsOfKind(f.C2.Elems, kindContainer) {
			if e.DB && !nonDBTechRe.MatchString(e.Tech+" "+e.Label) {
				hasDB = true
			}
		}
		if hasDB {
			n := 0
			var miss []string
			if len(f.ER.Tables) > 0 {
				n = 1
			} else {
				miss = []string{"в C2 есть БД, а таблиц ERD нет"}
			}
			cs = append(cs, comp("c2_db_er", "БД из C2 описана в ERD", 0.10, n, 1, miss))
		}
	}

	present := f.presentCount()
	completeness := ratio(present, 7)
	cs = append(cs, QualityComponent{Key: "completeness", Title: "Полнота набора схем (из 7)",
		Value: round3(completeness), Num: present, Den: 7, Applicable: present > 0})
	d.Components = cs
	if present == 0 {
		return d
	}
	mean, ok := weightedMean(cs[:len(cs)-1])
	if !ok {
		mean = 1
	}
	d.Applicable, d.Value = true, round3(completeness*mean)
	return d
}

// ─── C_graph: связность графа ─────────────────────────────────────────────

type unionFind map[string]string

func (u unionFind) find(x string) string {
	for u[x] != x {
		u[x] = u[u[x]]
		x = u[x]
	}
	return x
}

func (u unionFind) add(x string) {
	if _, ok := u[x]; !ok {
		u[x] = x
	}
}

func (u unionFind) union(a, b string) {
	ra, rb := u.find(a), u.find(b)
	if ra == rb {
		return
	}
	if ra < rb { // детерминированный корень
		u[rb] = ra
	} else {
		u[ra] = rb
	}
}

// graphStats — доля наибольшей компоненты связности и доля узлов без связей.
// Узлы одного элемента разных схем склеиваются по каноническому id/label.
func graphStats(nodes []archElem, edges [][2]string) (lcc, orphanFree float64, n int, orphans []string) {
	ident := unionFind{}
	labelOwner := map[string]string{}
	name := map[string]string{}
	for _, e := range nodes {
		k := canonID(e.ID)
		if k == "" {
			continue
		}
		ident.add(k)
		if _, ok := name[k]; !ok {
			name[k] = elemName(e)
		}
		if l := canonID(e.Label); l != "" {
			if o, ok := labelOwner[l]; ok {
				ident.union(o, k)
			} else {
				labelOwner[l] = k
			}
			// label одного элемента = id другого (Sequence ↔ C4)
			if _, ok := ident[l]; ok {
				ident.union(l, k)
			}
		}
	}
	for _, k := range sortedKeysStr(ident) {
		if o, ok := labelOwner[k]; ok {
			ident.union(o, k)
		}
	}
	conn := unionFind{}
	deg := map[string]int{}
	for _, k := range sortedKeysStr(ident) {
		conn.add(ident.find(k))
	}
	for _, e := range edges {
		a, b := canonID(e[0]), canonID(e[1])
		if _, ok := ident[a]; !ok {
			continue
		}
		if _, ok := ident[b]; !ok {
			continue
		}
		ra, rb := ident.find(a), ident.find(b)
		if ra == rb {
			continue
		}
		deg[ra]++
		deg[rb]++
		conn.union(ra, rb)
	}
	size := map[string]int{}
	for _, r := range sortedKeysStr(conn) {
		n++
		size[conn.find(r)]++
		if deg[r] == 0 {
			orphans = append(orphans, name[r])
		}
	}
	if n == 0 {
		return 0, 0, 0, nil
	}
	if n == 1 {
		return 1, 1, 1, nil
	}
	maxSize := 0
	for _, s := range size {
		if s > maxSize {
			maxSize = s
		}
	}
	sort.Strings(orphans)
	return float64(maxSize) / float64(n), 1 - float64(len(orphans))/float64(n), n, orphans
}

func sortedKeysStr(m unionFind) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func qualityCGraph(f archFacts) QualityDimension {
	d := QualityDimension{Key: "c_graph"}
	var nodes []archElem
	var edges [][2]string
	for _, dg := range []pumlDiagram{f.C1, f.C2, f.C3, f.Deploy} {
		for _, e := range dg.Elems {
			switch e.Kind {
			case kindActor, kindExternal, kindSystem, kindContainer, kindComponent:
				nodes = append(nodes, e)
			}
		}
		edges = append(edges, dg.Rels...)
	}
	// Компонент C3 принадлежит своему контейнеру (граница C3 = контейнер C2).
	for _, e := range f.C3.Elems {
		if e.Kind == kindComponent && e.Parent != "" {
			for _, b := range f.C3.Elems {
				if b.ID == e.Parent && b.ContainerBoundary {
					nodes = append(nodes, archElem{Kind: kindContainer, ID: b.ID, Label: b.Label})
					edges = append(edges, [2]string{e.ID, b.ID})
				}
			}
		}
	}
	nodes = append(nodes, f.Seq.Participants...)
	edges = append(edges, f.Seq.Msgs...)

	var vals []float64
	if len(nodes) > 0 {
		lcc, _, n, _ := graphStats(nodes, edges)
		c1 := compValue("arch_lcc", "Доля наибольшей компоненты (C4 + Sequence)", 0.5, lcc)
		c1.Den = n
		// Висячие элементы — на каждой схеме отдельно: связи элемента на
		// другой схеме не делают его связанным на этой.
		linked, total := 0, 0
		var orph []string
		for _, dg := range []struct {
			tab string
			d   pumlDiagram
		}{{"c1", f.C1}, {"c2", f.C2}, {"c3", f.C3}, {"deploy", f.Deploy}} {
			ends := map[string]bool{}
			for _, r := range dg.d.Rels {
				ends[r[0]], ends[r[1]] = true, true
			}
			for _, e := range dg.d.Elems {
				switch e.Kind {
				case kindActor, kindExternal, kindSystem, kindContainer, kindComponent:
					total++
					if ends[e.ID] {
						linked++
					} else {
						orph = append(orph, dg.tab+": "+elemName(e))
					}
				}
			}
		}
		of := 1.0
		if total > 0 {
			of = ratio(linked, total)
		}
		c2 := compValue("arch_no_orphans", "Доля элементов со связями на своей схеме", 0.5, of)
		c2.Num, c2.Den, c2.Misses = linked, total, capMisses(orph)
		d.Components = append(d.Components, c1, c2)
		vals = append(vals, lcc*of)
	}
	if len(f.ER.Tables) > 0 {
		var tnodes []archElem
		stemOwner := map[string]string{}
		for _, t := range f.ER.Tables {
			tnodes = append(tnodes, archElem{Kind: "table", ID: t.ID, Label: t.Label})
			for _, k := range erTableKeys(t) {
				if _, ok := stemOwner[k]; !ok {
					stemOwner[k] = t.ID
				}
			}
		}
		tedges := append([][2]string{}, f.ER.Rels...)
		for _, t := range f.ER.Tables {
			for _, fk := range t.FKs {
				st := strings.TrimSuffix(strings.TrimRight(strings.TrimSuffix(fk, "_id"), "0123456789"), "_")
				if o, ok := stemOwner[identStem(canonID(st))]; ok {
					tedges = append(tedges, [2]string{t.ID, o})
				}
			}
		}
		lcc, of, n, orph := graphStats(tnodes, tedges)
		c1 := compValue("er_lcc", "ERD: доля наибольшей компоненты", 0.5, lcc)
		c1.Den = n
		c2 := compValue("er_no_orphans", "ERD: доля таблиц со связями", 0.5, of)
		c2.Den, c2.Misses = n, capMisses(orph)
		d.Components = append(d.Components, c1, c2)
		vals = append(vals, lcc*of)
	}
	if len(vals) > 0 {
		s := 0.0
		for _, v := range vals {
			s += v
		}
		d.Applicable, d.Value = true, round3(s/float64(len(vals)))
	}
	return d
}

// ─── T_prd: трассируемость PRD → стори → задачи ──────────────────────────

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

// reqStop — служебные слова требований (основы calibStems), не несущие предмета.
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

func reqStems(s string) map[string]bool {
	st := calibStems(s)
	for k := range st {
		if reqStop[k] {
			delete(st, k)
		}
	}
	return st
}

// extractRequirements — атомарные требования PRD: пункты списков и
// предложения с модальными глаголами. Без LLM; порядок — как в тексте.
func extractRequirements(prd string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if len([]rune(s)) < 20 || len(reqStems(s)) < 2 {
			return
		}
		k := strings.Join(strings.Fields(lowerNoYo(s)), " ")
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

// prdKeyTerms — ключевые термины PRD: латинские названия (технологии, системы,
// аббревиатуры) и термины в кавычках.
func prdKeyTerms(prd string) (latin []string, quoted []string) {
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
		if len(calibStems(t)) > 0 {
			q[lowerNoYo(strings.TrimSpace(t))] = true
		}
	}
	return sortedKeys(l), sortedKeys(q)
}

func containment(req, text map[string]bool) float64 {
	if len(req) == 0 {
		return 0
	}
	n := 0
	for k := range req {
		if text[k] {
			n++
		}
	}
	return float64(n) / float64(len(req))
}

func storyText(s WBSStory) string {
	return s.Name + "\n" + s.Description + "\n" + s.AcceptanceCriteria
}

func taskText(t WBSTask) string {
	return t.Name + "\n" + t.Description + "\n" + t.AcceptanceCriteria
}

func qualityTPRD(prd string, w qualityWBS, artifactsText string) QualityDimension {
	d := QualityDimension{Key: "t_prd"}
	var cs []QualityComponent
	if len(w.Stories) == 0 && len(w.Epics)+len(w.Phases) > 0 {
		// Структура WBS есть, а стори нет: требования PRD не покрыты ничем.
		if reqs := extractRequirements(prd); len(reqs) > 0 {
			cs = append(cs, comp("requirements", "Требования PRD покрыты стори", 0.4, 0, len(reqs), []string{"в WBS нет стори"}))
		}
	}
	if len(w.Stories) > 0 {
		if reqs := extractRequirements(prd); len(reqs) > 0 {
			// Требование покрывает одна стори или эпик целиком (пункт скоупа
			// часто раскладывается на несколько стори одного эпика).
			stems := make([]map[string]bool, 0, len(w.Stories)+len(w.Epics))
			epicText := map[string]string{}
			for _, e := range w.Epics {
				epicText[e.ID] = e.Name + "\n" + e.Description
			}
			for _, s := range w.Stories {
				stems = append(stems, calibStems(storyText(s)))
				epicText[s.EpicID] += "\n" + storyText(s)
			}
			for _, t := range epicText { // порядок не важен: берётся максимум
				stems = append(stems, calibStems(t))
			}
			n := 0
			var miss []string
			for _, r := range reqs {
				rs := reqStems(r)
				best := 0.0
				for _, ss := range stems {
					if c := containment(rs, ss); c > best {
						best = c
					}
				}
				if best >= 0.5 {
					n++
				} else {
					miss = append(miss, truncate(r, 80))
				}
			}
			cs = append(cs, comp("requirements", "Требования PRD покрыты стори", 0.4, n, len(reqs), miss))
		}
		if len(w.Tasks) > 0 {
			kmin := 3
			if w.AIOnly {
				kmin = 1
			}
			cnt := map[string]int{}
			for _, t := range w.Tasks {
				cnt[t.StoryID]++
			}
			n := 0
			var miss []string
			for _, s := range w.Stories {
				if cnt[s.ID] >= kmin {
					n++
				} else {
					miss = append(miss, fmt.Sprintf("%s (%d задач)", s.ID, cnt[s.ID]))
				}
			}
			cs = append(cs, comp("stories_tasks", fmt.Sprintf("Стори с ≥%d задачами", kmin), 0.4, n, len(w.Stories), miss))
		}
	}
	if strings.TrimSpace(prd) != "" && artifactsText != "" {
		latin, quoted := prdKeyTerms(prd)
		low := lowerNoYo(artifactsText)
		artStems := calibStems(artifactsText)
		n := 0
		var miss []string
		for _, t := range latin {
			if strings.Contains(low, t) {
				n++
			} else {
				miss = append(miss, t)
			}
		}
		for _, t := range quoted {
			if containment(calibStems(t), artStems) == 1 {
				n++
			} else {
				miss = append(miss, "«"+t+"»")
			}
		}
		cs = append(cs, comp("key_terms", "Ключевые термины PRD есть в артефактах", 0.2, n, len(latin)+len(quoted), miss))
	}
	d.Components = cs
	if v, ok := weightedMean(cs); ok {
		d.Applicable, d.Value = true, round3(v)
	}
	return d
}

// ─── T_arch: задачи ↔ архитектура ───────────────────────────────────────

type implElem struct {
	name   string
	idText string          // canon id с пробелами вместо "_"
	stems  map[string]bool // основы label
	stem   string          // основа идентификатора (таблицы, ресурсы)
}

var infraRoleRe = regexp.MustCompile(`(?i)devops|qa|тест|аналитик|архитектор|продакт|тим ?лид|дизайнер|менеджер`)

func implElems(f archFacts) []implElem {
	var out []implElem
	seen := map[string]bool{}
	addElem := func(e archElem) {
		k := canonID(e.ID)
		if k == "" || seen["e:"+k] {
			return
		}
		seen["e:"+k] = true
		lab := e.Label
		if lab == "" {
			lab = e.ID
		}
		out = append(out, implElem{name: elemName(e), idText: strings.ReplaceAll(k, "_", " "), stems: calibStems(lab)})
	}
	for _, e := range elemsOfKind(f.C2.Elems, kindContainer) {
		addElem(e)
	}
	for _, e := range elemsOfKind(append(append([]archElem{}, f.C1.Elems...), f.C2.Elems...), kindExternal) {
		addElem(e)
	}
	for _, t := range f.ER.Tables {
		k := canonID(t.ID)
		if k == "" || seen["t:"+k] {
			continue
		}
		seen["t:"+k] = true
		lab := t.Label
		if lab == "" {
			lab = t.ID
		}
		out = append(out, implElem{name: "erd " + t.ID, idText: strings.ReplaceAll(k, "_", " "), stems: calibStems(lab), stem: identStem(k)})
	}
	for _, p := range f.API.Paths {
		r := apiResource(p)
		k := canonID(r)
		if k == "" || seen["r:"+k] {
			continue
		}
		seen["r:"+k] = true
		out = append(out, implElem{name: "api /" + r, idText: strings.ReplaceAll(k, "_", " "), stem: identStem(k)})
	}
	return out
}

// referencedByRefs — явная ссылка задачи (archRefs): id элемента или путь API.
func (a implElem) referencedByRefs(refs []string) bool {
	id := strings.ReplaceAll(a.idText, " ", "_")
	for _, r := range refs {
		if c := canonID(r); c != "" && (c == id || (a.stem != "" && identStem(c) == a.stem)) {
			return true
		}
		if a.stem != "" && strings.HasPrefix(strings.TrimSpace(r), "/") {
			for _, seg := range strings.Split(normEndpointPath(r), "/") {
				if seg != "" && seg != "{}" && identStem(canonID(seg)) == a.stem {
					return true
				}
			}
		}
	}
	return false
}

func (a implElem) referencedBy(low string, stems map[string]bool) bool {
	if len(a.idText) >= 3 && strings.Contains(low, a.idText) {
		return true
	}
	if len(a.stem) >= 3 && strings.Contains(low, a.stem) {
		return true
	}
	return len(a.stems) > 0 && containment(a.stems, stems) == 1
}

func qualityTArch(f archFacts, w qualityWBS) QualityDimension {
	d := QualityDimension{Key: "t_arch"}
	elems := implElems(f)
	if len(elems) == 0 || len(w.Tasks) == 0 {
		return d
	}
	storyIDs := map[string]bool{}
	for _, s := range w.Stories {
		storyIDs[s.ID] = true
	}
	covered := make([]bool, len(elems))
	precise := 0
	var phantom []string
	for _, t := range w.Tasks {
		low := lowerNoYo(taskText(t))
		stems := calibStems(taskText(t))
		refs := false
		for i, a := range elems {
			if a.referencedByRefs(t.ArchRefs) || a.referencedBy(low, stems) {
				covered[i] = true
				refs = true
			}
		}
		if storyIDs[t.StoryID] && (refs || infraRoleRe.MatchString(t.RoleName)) {
			precise++
		} else {
			phantom = append(phantom, t.ID+" «"+truncate(t.Name, 50)+"»")
		}
	}
	n := 0
	var miss []string
	for i, c := range covered {
		if c {
			n++
		} else {
			miss = append(miss, elems[i].name)
		}
	}
	sort.Strings(miss)
	sort.Strings(phantom)
	cov := comp("arch_coverage", "Элементы архитектуры покрыты задачами", 0.5, n, len(elems), miss)
	prec := comp("task_precision", "Задачи привязаны к стори и архитектуре", 0.5, precise, len(w.Tasks), phantom)
	d.Components = []QualityComponent{cov, prec}
	d.Applicable = true
	if cov.Value+prec.Value > 0 {
		d.Value = round3(2 * cov.Value * prec.Value / (cov.Value + prec.Value))
	}
	return d
}

// ─── W_struct: целостность WBS ────────────────────────────────────────────

func qualityWStruct(in CheckInput, w qualityWBS) QualityDimension {
	d := QualityDimension{Key: "w_struct"}
	phaseIDs, epicIDs, storyIDs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, p := range w.Phases {
		phaseIDs[p.ID] = true
	}
	for _, e := range w.Epics {
		epicIDs[e.ID] = true
	}
	for _, s := range w.Stories {
		storyIDs[s.ID] = true
	}
	valid, total := 0, 0
	var broken []string
	if len(w.Phases) > 0 {
		for _, e := range w.Epics {
			total++
			if phaseIDs[e.PhaseID] {
				valid++
			} else {
				broken = append(broken, "epic "+e.ID)
			}
		}
	}
	for _, s := range w.Stories {
		total++
		if epicIDs[s.EpicID] {
			valid++
		} else {
			broken = append(broken, "story "+s.ID)
		}
	}
	for _, t := range w.Tasks {
		total++
		if storyIDs[t.StoryID] {
			valid++
		} else {
			broken = append(broken, "task "+t.ID)
		}
	}
	cs := []QualityComponent{comp("tree", "Ссылки на родителя разрешаются", 0.4, valid, total, broken)}

	// Сходимость часов шапок (только там, где у родителя есть часы).
	items := map[string][]wbsItem{
		"phases":  parseWBSItems(in.WBS.Phases),
		"epics":   parseWBSItems(in.WBS.Epics, "phaseId", "phase_id"),
		"stories": parseWBSItems(in.WBS.Stories, "epicId", "epic_id"),
		"tasks":   parseWBSItems(in.WBS.Tasks, "storyId", "story_id"),
	}
	okRoll, totRoll := 0, 0
	var badRoll []string
	for _, pc := range [][2]string{{"stories", "tasks"}, {"epics", "stories"}, {"phases", "epics"}} {
		sum, has := map[string]float64{}, map[string]bool{}
		for _, c := range items[pc[1]] {
			if c.ParentID != "" {
				has[c.ParentID] = true
				if c.Hours >= 0 {
					sum[c.ParentID] += c.Hours
				}
			}
		}
		for _, p := range items[pc[0]] {
			if p.Hours < 0 || !has[p.ID] {
				continue
			}
			totRoll++
			if math.Abs(sum[p.ID]-p.Hours) <= 0.011 {
				okRoll++
			} else {
				badRoll = append(badRoll, p.ID)
			}
		}
	}
	cs = append(cs, comp("rollup", "Часы шапок сходятся с суммой детей", 0.2, okRoll, totRoll, badRoll))

	if len(w.Tasks) > 0 && len(w.Stories) > 0 {
		lo, hi := 3, 5
		if w.AIOnly {
			lo, hi = 1, 4
		}
		cnt := map[string]int{}
		for _, t := range w.Tasks {
			cnt[t.StoryID]++
		}
		n := 0
		var miss []string
		for _, s := range w.Stories {
			if c := cnt[s.ID]; c >= lo && c <= hi {
				n++
			} else {
				miss = append(miss, fmt.Sprintf("%s: %d", s.ID, c))
			}
		}
		cs = append(cs, comp("granularity", fmt.Sprintf("Стори с %d–%d задачами", lo, hi), 0.2, n, len(w.Stories), miss))
	}
	if len(w.Phases) > 0 {
		epicPhase := map[string]string{}
		hasEpic := map[string]bool{}
		for _, e := range w.Epics {
			epicPhase[e.ID] = e.PhaseID
			hasEpic[e.PhaseID] = true
		}
		storyPhase := map[string]string{}
		for _, s := range w.Stories {
			storyPhase[s.ID] = epicPhase[s.EpicID]
		}
		hours := map[string]float64{}
		for _, t := range w.Tasks {
			hours[storyPhase[t.StoryID]] += t.EstimatedHours
		}
		n := 0
		var miss []string
		for _, p := range w.Phases {
			if hasEpic[p.ID] && (len(w.Tasks) == 0 || hours[p.ID] > 0) {
				n++
			} else {
				miss = append(miss, p.ID)
			}
		}
		cs = append(cs, comp("phases", "Фазы с эпиками и часами", 0.2, n, len(w.Phases), miss))
	}
	d.Components = cs
	if v, ok := weightedMean(cs); ok {
		d.Applicable, d.Value = true, round3(v)
	}
	return d
}

// ─── N_norm: нормирование ────────────────────────────────────────────────

const normFitThreshold = 0.15

func qualityNNorm(w qualityWBS, norms normIndex) QualityDimension {
	d := QualityDimension{Key: "n_norm"}
	if len(w.Tasks) == 0 {
		return d
	}
	var hNorm, hAll float64
	legal, legalDen, fit, fitDen := 0, 0, 0, 0
	var illegal, unfit []string
	for _, t := range w.Tasks {
		h := math.Max(0, t.EstimatedHours)
		hAll += h
		if t.NormID == "" {
			continue
		}
		hNorm += h
		title := t.NormTitle
		if norms != nil {
			legalDen++
			norm, ok := norms[t.NormID]
			if ok && norm.BaseHours > 0 {
				if title == "" {
					title = norm.Title
				}
				base := norm.BaseHours
				if taskTrack(t) == TrackAI {
					base = normAIHours(norm.VibecodingHours, norm.BaseHours)
				}
				if math.Abs(snapNormScale(t.NormScale, norm)-t.NormScale) < 1e-9 &&
					math.Abs(t.EstimatedHours-roundHours(base*t.NormScale)) <= 0.051 {
					legal++
				} else {
					illegal = append(illegal, t.ID)
				}
			} else {
				illegal = append(illegal, t.ID+" (норматива нет в каталоге)")
			}
		}
		if title != "" {
			fitDen++
			if similarity(calibStems(t.Name), calibStems(title)) >= normFitThreshold {
				fit++
			} else {
				unfit = append(unfit, t.ID+" ≠ «"+truncate(title, 40)+"»")
			}
		}
	}
	cov := QualityComponent{Key: "hours_coverage", Title: "Доля часов по нормативам", Weight: 0.5,
		Applicable: hAll > 0}
	if hAll > 0 {
		cov.Value = round3(hNorm / hAll)
	}
	sort.Strings(illegal)
	sort.Strings(unfit)
	cs := []QualityComponent{cov,
		comp("legality", "Часы = база × допустимый коэффициент", 0.25, legal, legalDen, illegal),
		comp("fit", "Норматив по смыслу совпадает с задачей", 0.25, fit, fitDen, unfit),
	}
	d.Components = cs
	if v, ok := weightedMean(cs); ok {
		d.Applicable, d.Value = true, round3(v)
	}
	return d
}

// ─── Сборка Q ───────────────────────────────────────────────────────────────

// artifactsText — весь текст схем, спеки, стори и задач (для ключевых терминов).
func artifactsText(in CheckInput, w qualityWBS) string {
	var b strings.Builder
	for _, k := range []string{"c1", "c2", "c3", "deploy", "sequence", "er"} {
		b.WriteString(in.Diagrams[k])
		b.WriteString("\n")
	}
	b.WriteString(in.Spec)
	for _, s := range w.Stories {
		b.WriteString("\n" + storyText(s))
	}
	for _, t := range w.Tasks {
		b.WriteString("\n" + taskText(t))
	}
	return b.String()
}

// ComputeQuality считает меру Q. rep — уже посчитанный отчёт консистентности
// (его скор — измерение «гигиена», его blocker'ы — жёсткий гейт).
func ComputeQuality(in CheckInput, rep ConsistencyReport) QualityReport {
	f := extractArchFacts(in)
	w := qualityWBSFrom(in)

	h := QualityDimension{Key: "h", Applicable: true, Value: round3(float64(rep.Score) / 100),
		Components: []QualityComponent{compValue("score", "Скор консистентности / 100", 1, float64(rep.Score)/100)}}
	dims := map[string]QualityDimension{
		"k_arch":   qualityKArch(f),
		"t_prd":    qualityTPRD(in.PRD, w, artifactsText(in, w)),
		"t_arch":   qualityTArch(f, w),
		"c_graph":  qualityCGraph(f),
		"w_struct": qualityWStruct(in, w),
		"n_norm":   qualityNNorm(w, in.Norms),
		"h":        h,
	}

	out := QualityReport{Version: qualityMetricVersion}
	logSum, wsum := 0.0, 0.0
	minDim := 1.0
	substantive, severe := false, false
	for _, qw := range qualityWeights {
		dim := dims[qw.key]
		dim.Title, dim.Weight = qw.title, qw.w
		if dim.Components == nil {
			dim.Components = []QualityComponent{}
		}
		if dim.Applicable {
			logSum += qw.w * math.Log(math.Max(dim.Value, qualityFloor))
			wsum += qw.w
			if dim.Value < minDim {
				minDim = dim.Value
			}
			if qw.key != "h" {
				substantive = true
			}
		}
		for _, c := range dim.Components {
			if min, ok := qualityThresholds[qw.key+"."+c.Key]; ok && c.Applicable && c.Value < min {
				out.Violations = append(out.Violations, fmt.Sprintf("%s.%s = %.3f < %.2f", qw.key, c.Key, c.Value, min))
				if c.Value < min*qualitySevere {
					severe = true
				}
			}
		}
		out.Dimensions = append(out.Dimensions, dim)
	}

	blockers := 0
	for _, fd := range rep.Findings {
		if fd.Severity == string(SevBlocker) {
			blockers++
		}
	}
	switch {
	case !substantive:
		out.Verdict = "insufficient"
	case blockers > 0:
		out.Verdict = "blocked"
	default:
		out.Q = math.Round(1000*math.Exp(logSum/wsum)) / 10
		switch {
		case out.Q < qualityFail || minDim < qualityDimFail || severe:
			out.Verdict = "fail"
		case out.Q >= qualityPass && minDim >= qualityDimPass && len(out.Violations) == 0:
			out.Verdict = "pass"
		default:
			out.Verdict = "warn"
		}
	}
	return out
}
