package estguide

import (
	"strings"
	"testing"
)

func TestSeedGuide(t *testing.T) {
	g := SeedGuide()
	if len(g.Rules) == 0 {
		t.Fatal("seed guide must have rules")
	}
	if g.NextID != len(g.Rules)+1 {
		t.Errorf("NextID = %d, want %d", g.NextID, len(g.Rules)+1)
	}
	for _, r := range g.Rules {
		if r.ID == "" || r.Text == "" {
			t.Errorf("rule without id/text: %+v", r)
		}
		if r.Section != GuideSectionBenchmarks {
			t.Errorf("seed rule section = %q, want benchmarks", r.Section)
		}
		if r.Confirmations != 1 || r.Confidence != "low" {
			t.Errorf("seed rule defaults unexpected: %+v", r)
		}
	}
}

func TestNewID(t *testing.T) {
	g := EstimationGuide{}
	if id := g.NewID(); id != "R1" {
		t.Errorf("NewID = %q, want R1", id)
	}
	if id := g.NewID(); id != "R2" {
		t.Errorf("NewID = %q, want R2", id)
	}
	// NextID < 1 сбрасывается в 1.
	g2 := EstimationGuide{NextID: -5}
	if id := g2.NewID(); id != "R1" {
		t.Errorf("NewID(negative) = %q, want R1", id)
	}
}

func TestRule(t *testing.T) {
	g := SeedGuide()
	i, r := g.Rule("R1")
	if r == nil || i != 0 {
		t.Fatalf("Rule(R1) = %d, %v", i, r)
	}
	// Регистр не важен.
	if _, r := g.Rule("r1"); r == nil {
		t.Error("Rule(r1) must find R1")
	}
	if _, r := g.Rule("нет"); r != nil {
		t.Error("Rule(нет) must return nil")
	}
}

func TestNormConfidence(t *testing.T) {
	cases := map[string]string{
		"high":   "high",
		"MEDIUM": "medium",
		" low ":  "low",
		"":       "low",
		"что-то": "low",
	}
	for in, want := range cases {
		if got := NormConfidence(in); got != want {
			t.Errorf("NormConfidence(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidSection(t *testing.T) {
	if !ValidSection(GuideSectionBenchmarks) || !ValidSection(GuideSectionLessons) {
		t.Error("known sections must be valid")
	}
	if ValidSection("другое") {
		t.Error("unknown section must be invalid")
	}
}

func TestValidateProposals(t *testing.T) {
	g := SeedGuide()

	// Корректное предложение add.
	errs := ValidateProposals(g, []GuideProposalArg{
		{Action: ProposalAdd, Section: GuideSectionLessons, Text: "Новое правило", Evidence: "цифры прогона"},
	})
	if len(errs) != 0 {
		t.Errorf("valid proposal errors: %v", errs)
	}

	// Пустое evidence.
	errs = ValidateProposals(g, []GuideProposalArg{
		{Action: ProposalAdd, Section: GuideSectionLessons, Text: "Правило"},
	})
	if len(errs) == 0 {
		t.Error("empty evidence must be an error")
	}

	// Неизвестная секция.
	errs = ValidateProposals(g, []GuideProposalArg{
		{Action: ProposalAdd, Section: "другое", Text: "Правило", Evidence: "e"},
	})
	if len(errs) == 0 {
		t.Error("unknown section must be an error")
	}

	// Пустой текст для add.
	errs = ValidateProposals(g, []GuideProposalArg{
		{Action: ProposalAdd, Section: GuideSectionLessons, Evidence: "e"},
	})
	if len(errs) == 0 {
		t.Error("empty text for add must be an error")
	}

	// update несуществующего правила.
	errs = ValidateProposals(g, []GuideProposalArg{
		{Action: ProposalUpdate, RuleID: "R999", Text: "Новый текст", Evidence: "e"},
	})
	if len(errs) == 0 {
		t.Error("unknown rule_id must be an error")
	}

	// Два предложения на одно правило.
	errs = ValidateProposals(g, []GuideProposalArg{
		{Action: ProposalUpdate, RuleID: "R1", Text: "Текст 1", Evidence: "e"},
		{Action: ProposalRemove, RuleID: "R1", Evidence: "e"},
	})
	if len(errs) == 0 {
		t.Error("duplicate rule_id must be an error")
	}

	// Неизвестное действие.
	errs = ValidateProposals(g, []GuideProposalArg{
		{Action: "что-то", Evidence: "e"},
	})
	if len(errs) == 0 {
		t.Error("unknown action must be an error")
	}

	// Слишком много предложений.
	many := make([]GuideProposalArg, MaxGuideProposals+1)
	for i := range many {
		many[i] = GuideProposalArg{Action: ProposalAdd, Section: GuideSectionLessons, Text: "x", Evidence: "e"}
	}
	if errs := ValidateProposals(g, many); len(errs) == 0 {
		t.Error("too many proposals must be an error")
	}
}

func TestApplyProposalAdd(t *testing.T) {
	g := SeedGuide()
	before := len(g.Rules)
	out, err := ApplyProposal(g, CalibrationProposal{Action: ProposalAdd, Section: GuideSectionLessons, Confidence: "high"}, "Новое правило")
	if err != nil {
		t.Fatalf("ApplyProposal: %v", err)
	}
	if len(out.Rules) != before+1 {
		t.Errorf("rules = %d, want %d", len(out.Rules), before+1)
	}
	last := out.Rules[len(out.Rules)-1]
	if last.Text != "Новое правило" || last.Confidence != "high" || last.Section != GuideSectionLessons {
		t.Errorf("new rule unexpected: %+v", last)
	}
	// Исходное руководство не изменилось.
	if len(g.Rules) != before {
		t.Error("ApplyProposal must not mutate input")
	}
}

func TestApplyProposalUpdate(t *testing.T) {
	g := SeedGuide()
	out, err := ApplyProposal(g, CalibrationProposal{Action: ProposalUpdate, RuleID: "R1", Confidence: "medium"}, "Обновлённый текст")
	if err != nil {
		t.Fatalf("ApplyProposal: %v", err)
	}
	_, r := out.Rule("R1")
	if r == nil || r.Text != "Обновлённый текст" {
		t.Errorf("updated rule unexpected: %+v", r)
	}
	if r.Confirmations != 2 {
		t.Errorf("confirmations = %d, want 2", r.Confirmations)
	}
}

func TestApplyProposalRemove(t *testing.T) {
	g := SeedGuide()
	before := len(g.Rules)
	out, err := ApplyProposal(g, CalibrationProposal{Action: ProposalRemove, RuleID: "R1"}, "")
	if err != nil {
		t.Fatalf("ApplyProposal: %v", err)
	}
	if len(out.Rules) != before-1 {
		t.Errorf("rules = %d, want %d", len(out.Rules), before-1)
	}
	if _, r := out.Rule("R1"); r != nil {
		t.Error("R1 must be removed")
	}
}

func TestApplyProposalErrors(t *testing.T) {
	g := SeedGuide()
	// Пустой текст для add.
	if _, err := ApplyProposal(g, CalibrationProposal{Action: ProposalAdd}, "  "); err == nil {
		t.Error("empty text for add must fail")
	}
	// Несуществующее правило для update.
	if _, err := ApplyProposal(g, CalibrationProposal{Action: ProposalUpdate, RuleID: "R999"}, "текст"); err == nil {
		t.Error("unknown rule for update must fail")
	}
	// Несуществующее правило для remove.
	if _, err := ApplyProposal(g, CalibrationProposal{Action: ProposalRemove, RuleID: "R999"}, ""); err == nil {
		t.Error("unknown rule for remove must fail")
	}
	// Неизвестное действие.
	if _, err := ApplyProposal(g, CalibrationProposal{Action: "что-то"}, "текст"); err == nil {
		t.Error("unknown action must fail")
	}
}

func TestPluralProjects(t *testing.T) {
	cases := map[int]string{
		1:  "проект",
		2:  "проекта",
		5:  "проектов",
		11: "проектов",
		21: "проект",
		22: "проекта",
	}
	for n, want := range cases {
		if got := PluralProjects(n); got != want {
			t.Errorf("PluralProjects(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestRenderGuideMarkdown(t *testing.T) {
	g := SeedGuide()
	md := RenderGuideMarkdown(3, g)
	for _, want := range []string{"# Руководство по оценке ArcSpace (версия 3)", "## Ориентиры экспертов", "## Уроки", "[R1]", "_(пока нет)_"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	// Пустое руководство — обе секции с «пока нет».
	empty := RenderGuideMarkdown(1, EstimationGuide{})
	if strings.Count(empty, "_(пока нет)_") != 2 {
		t.Errorf("empty guide must show both sections empty:\n%s", empty)
	}
}
