// Package estguide — руководство по оценке ArcSpace (ADR-032): правила,
// версии и предложения калибровки. Вынесено из internal/api (ADR-068, B1 MR-7).
package estguide

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	GuideSectionBenchmarks = "benchmarks"
	GuideSectionLessons    = "lessons"

	ProposalAdd    = "add"
	ProposalUpdate = "update"
	ProposalRemove = "remove"

	ProposalPending  = "pending"
	ProposalAccepted = "accepted"
	ProposalRejected = "rejected"

	MaxGuideProposals = 20
	MaxGuideRuleRunes = 1500
	// GuideLockKey — advisory-блокировка записи версий руководства.
	GuideLockKey = 32032
)

// GuideRule — правило руководства.
type GuideRule struct {
	ID            string `json:"id"`
	Section       string `json:"section"`
	Text          string `json:"text"`
	Confirmations int    `json:"confirmations" jsonschema:"на скольких проектах подтверждено"`
	Confidence    string `json:"confidence"`
}

// EstimationGuide — содержимое версии руководства.
type EstimationGuide struct {
	Rules  []GuideRule `json:"rules"`
	NextID int         `json:"nextId"`
}

// GuideVersion — версия руководства.
type GuideVersion struct {
	Version   int         `json:"version"`
	Rules     []GuideRule `json:"rules"`
	Author    string      `json:"author"`
	Comment   string      `json:"comment"`
	RunID     string      `json:"runId,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
	Guide     EstimationGuide
}

// GuideProposalArg — предложение Hermes к руководству (MCP).
type GuideProposalArg struct {
	Action     string `json:"action" jsonschema:"add — новое правило, update — изменить правило rule_id (подтверждение на ещё одном проекте увеличивает счётчик), remove — удалить правило rule_id"`
	RuleID     string `json:"rule_id,omitempty" jsonschema:"id правила руководства для update/remove, например R3"`
	Section    string `json:"section,omitempty" jsonschema:"для add: benchmarks — ориентиры экспертов (числа, дробность, роли), lessons — уроки (правила декомпозиции и оценки)"`
	Text       string `json:"text,omitempty" jsonschema:"для add/update: полный новый текст правила — обобщённо, без названий клиента"`
	Evidence   string `json:"evidence" jsonschema:"на чём основано: какие расхождения и цифры этого прогона"`
	Confidence string `json:"confidence,omitempty" jsonschema:"high | medium | low"`
}

// CalibrationProposal — предложение калибровки и решение по нему.
type CalibrationProposal struct {
	ID             string     `json:"id"`
	RunID          string     `json:"runId"`
	Action         string     `json:"action"`
	RuleID         string     `json:"ruleId,omitempty"`
	Section        string     `json:"section"`
	Text           string     `json:"text"`
	Evidence       string     `json:"evidence"`
	Confidence     string     `json:"confidence"`
	BaseText       string     `json:"baseText,omitempty"`
	BaseVersion    int        `json:"baseVersion"`
	Status         string     `json:"status"`
	DecidedBy      string     `json:"decidedBy,omitempty"`
	DecidedAt      *time.Time `json:"decidedAt,omitempty"`
	DecisionNote   string     `json:"decisionNote,omitempty"`
	AppliedVersion int        `json:"appliedVersion,omitempty"`
	AppliedText    string     `json:"appliedText,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// seedGuide — версия 1: ориентиры первой сверки с «Долей» (раньше были в навыке).
func SeedGuide() EstimationGuide {
	texts := []string{
		"Эксперты дробят мельче: типичная задача 1–4 ч, медиана 2 ч; задачи крупнее 8 ч — редкость.",
		"Около 2–3 задач полной разработки на историю.",
		"QA — отдельные задачи проверки в историях с логикой.",
		"ML Engineer — для задач, связанных с ИИ-функциями продукта (интенты, ответы, модели).",
		"DevOps — несколько задач на весь проект, а не в каждой истории.",
	}
	g := EstimationGuide{NextID: 1}
	for _, t := range texts {
		g.Rules = append(g.Rules, GuideRule{ID: g.NewID(), Section: GuideSectionBenchmarks, Text: t, Confirmations: 1, Confidence: "low"})
	}
	return g
}

func (g *EstimationGuide) NewID() string {
	if g.NextID < 1 {
		g.NextID = 1
	}
	id := "R" + strconv.Itoa(g.NextID)
	g.NextID++
	return id
}

func (g EstimationGuide) Rule(id string) (int, *GuideRule) {
	for i := range g.Rules {
		if strings.EqualFold(g.Rules[i].ID, strings.TrimSpace(id)) {
			return i, &g.Rules[i]
		}
	}
	return -1, nil
}

func NormConfidence(c string) string {
	switch c = strings.ToLower(strings.TrimSpace(c)); c {
	case "high", "medium", "low":
		return c
	}
	return "low"
}

func ValidSection(s string) bool { return s == GuideSectionBenchmarks || s == GuideSectionLessons }

// validateProposals — ошибки предложений Hermes относительно текущего руководства.
func ValidateProposals(g EstimationGuide, props []GuideProposalArg) []string {
	var errs []string
	if len(props) > MaxGuideProposals {
		errs = append(errs, fmt.Sprintf("предложений %d — не больше %d, оставь самые важные", len(props), MaxGuideProposals))
	}
	touched := map[string]bool{}
	for i, p := range props {
		at := fmt.Sprintf("proposals[%d]", i)
		text := strings.TrimSpace(p.Text)
		if strings.TrimSpace(p.Evidence) == "" {
			errs = append(errs, at+".evidence: нужно обоснование с цифрами прогона")
		}
		if len([]rune(text)) > MaxGuideRuleRunes {
			errs = append(errs, fmt.Sprintf("%s.text: длиннее %d символов — сформулируй короче", at, MaxGuideRuleRunes))
		}
		switch strings.TrimSpace(p.Action) {
		case ProposalAdd:
			if !ValidSection(strings.TrimSpace(p.Section)) {
				errs = append(errs, at+".section: benchmarks или lessons")
			}
			if text == "" {
				errs = append(errs, at+".text: пустой текст правила")
			}
		case ProposalUpdate, ProposalRemove:
			_, r := g.Rule(p.RuleID)
			if r == nil {
				errs = append(errs, fmt.Sprintf("%s.rule_id: правила %q нет в текущем руководстве", at, p.RuleID))
				continue
			}
			if touched[r.ID] {
				errs = append(errs, fmt.Sprintf("%s.rule_id: правило %s уже затронуто другим предложением — объедини их", at, r.ID))
			}
			touched[r.ID] = true
			if p.Action == ProposalUpdate && text == "" {
				errs = append(errs, at+".text: для update нужен полный новый текст правила")
			}
		default:
			errs = append(errs, at+".action: add, update или remove")
		}
	}
	return errs
}

var ErrRuleGone = errors.New("правила уже нет в руководстве — его изменили или удалили после предложения")

// applyProposal — руководство после принятия предложения; text — итоговая
// формулировка (может быть исправлена человеком перед принятием).
func ApplyProposal(g EstimationGuide, p CalibrationProposal, text string) (EstimationGuide, error) {
	out := EstimationGuide{NextID: g.NextID, Rules: append([]GuideRule(nil), g.Rules...)}
	text = strings.TrimSpace(text)
	switch p.Action {
	case ProposalAdd:
		if text == "" {
			return g, fmt.Errorf("пустой текст правила")
		}
		section := p.Section
		if !ValidSection(section) {
			section = GuideSectionLessons
		}
		out.Rules = append(out.Rules, GuideRule{ID: out.NewID(), Section: section, Text: text, Confirmations: 1, Confidence: NormConfidence(p.Confidence)})
	case ProposalUpdate:
		i, r := out.Rule(p.RuleID)
		if r == nil {
			return g, ErrRuleGone
		}
		if text == "" {
			return g, fmt.Errorf("пустой текст правила")
		}
		upd := *r
		upd.Text, upd.Confidence = text, NormConfidence(p.Confidence)
		upd.Confirmations++
		out.Rules[i] = upd
	case ProposalRemove:
		i, r := out.Rule(p.RuleID)
		if r == nil {
			return g, ErrRuleGone
		}
		out.Rules = append(out.Rules[:i:i], out.Rules[i+1:]...)
	default:
		return g, fmt.Errorf("неизвестное действие %q", p.Action)
	}
	return out, nil
}

func PluralProjects(n int) string {
	switch {
	case n%10 == 1 && n%100 != 11:
		return "проект"
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 10 || n%100 >= 20):
		return "проекта"
	}
	return "проектов"
}

// renderGuideMarkdown — руководство для Hermes.
func RenderGuideMarkdown(version int, g EstimationGuide) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Руководство по оценке ArcSpace (версия %d)\n\n", version)
	b.WriteString("Правила утверждены людьми по итогам сверки с экспертными оценками «Доли». " +
		"При противоречии с общими правилами навыка следуй руководству. " +
		"Правила с низкой уверенностью — ориентир, а не жёсткое требование.\n")
	for _, sec := range []struct{ key, title string }{
		{GuideSectionBenchmarks, "Ориентиры экспертов"},
		{GuideSectionLessons, "Уроки"},
	} {
		fmt.Fprintf(&b, "\n## %s\n\n", sec.title)
		n := 0
		for _, r := range g.Rules {
			if r.Section != sec.key {
				continue
			}
			n++
			fmt.Fprintf(&b, "- [%s] %s _(подтверждено: %d %s; уверенность: %s)_\n", r.ID, r.Text, r.Confirmations, PluralProjects(r.Confirmations), r.Confidence)
		}
		if n == 0 {
			b.WriteString("_(пока нет)_\n")
		}
	}
	return b.String()
}


