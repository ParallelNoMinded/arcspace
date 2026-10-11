package api

import (
	"errors"
	"strings"
	"testing"
)

func TestSeedGuide(t *testing.T) {
	g := seedGuide()
	if len(g.Rules) != 5 || g.Rules[0].ID != "R1" || g.Rules[4].ID != "R5" || g.NextID != 6 {
		t.Fatalf("seed: %+v", g)
	}
	for _, r := range g.Rules {
		if r.Section != GuideSectionBenchmarks || r.Confirmations != 1 || r.Confidence != "low" {
			t.Errorf("seed rule: %+v", r)
		}
	}
}

func TestValidateProposals(t *testing.T) {
	g := seedGuide()
	ok := []GuideProposalArg{
		{Action: "add", Section: "lessons", Text: "Виджет — отдельные задачи", Evidence: "эксперты добавили 3 задачи"},
		{Action: "update", RuleID: "r2", Text: "2–4 задачи на историю", Evidence: "медиана 3"},
		{Action: "remove", RuleID: "R5", Evidence: "DevOps не нужен"},
	}
	if errs := validateProposals(g, ok); len(errs) != 0 {
		t.Fatalf("valid proposals rejected: %v", errs)
	}
	bad := []GuideProposalArg{
		{Action: "add", Section: "misc", Text: "", Evidence: "x"},
		{Action: "update", RuleID: "R99", Text: "x", Evidence: "x"},
		{Action: "update", RuleID: "R1", Text: "", Evidence: ""},
		{Action: "remove", RuleID: "R1", Evidence: "x"},
		{Action: "rewrite", Evidence: "x"},
	}
	errs := strings.Join(validateProposals(g, bad), "\n")
	for _, want := range []string{
		"proposals[0].section", "proposals[0].text", "proposals[1].rule_id", "proposals[2].evidence",
		"proposals[2].text", "proposals[3].rule_id: правило R1 уже затронуто", "proposals[4].action",
	} {
		if !strings.Contains(errs, want) {
			t.Errorf("missing error %q in:\n%s", want, errs)
		}
	}
}

func TestApplyProposal(t *testing.T) {
	g := seedGuide()

	added, err := applyProposal(g, CalibrationProposal{Action: "add", Section: "lessons", Confidence: "Medium"}, "  Новое правило  ")
	if err != nil {
		t.Fatal(err)
	}
	last := added.Rules[len(added.Rules)-1]
	if len(added.Rules) != 6 || last.ID != "R6" || last.Text != "Новое правило" || last.Confidence != "medium" || last.Confirmations != 1 || added.NextID != 7 {
		t.Errorf("add: %+v", added)
	}
	if len(g.Rules) != 5 {
		t.Error("add mutated the source guide")
	}

	upd, err := applyProposal(g, CalibrationProposal{Action: "update", RuleID: "R2", Confidence: "high"}, "Уточнённое правило")
	if err != nil {
		t.Fatal(err)
	}
	if r := upd.Rules[1]; r.Text != "Уточнённое правило" || r.Confirmations != 2 || r.Confidence != "high" {
		t.Errorf("update: %+v", r)
	}
	if g.Rules[1].Confirmations != 1 {
		t.Error("update mutated the source guide")
	}

	rm, err := applyProposal(g, CalibrationProposal{Action: "remove", RuleID: "R3"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rm.Rules) != 4 || rm.Rules[2].ID != "R4" || g.Rules[2].ID != "R3" {
		t.Errorf("remove: %+v / source %+v", rm.Rules, g.Rules)
	}
	// Удалённое правило нельзя изменить; новые id не переиспользуются.
	if _, err := applyProposal(rm, CalibrationProposal{Action: "update", RuleID: "R3"}, "x"); !errors.Is(err, errRuleGone) {
		t.Errorf("update of removed rule: %v", err)
	}
	again, _ := applyProposal(rm, CalibrationProposal{Action: "add", Section: "lessons"}, "y")
	if again.Rules[len(again.Rules)-1].ID != "R6" {
		t.Errorf("id reused: %+v", again.Rules)
	}
	if _, err := applyProposal(g, CalibrationProposal{Action: "add", Section: "lessons"}, " "); err == nil {
		t.Error("empty text accepted")
	}
}

func TestRenderGuideMarkdown(t *testing.T) {
	g := seedGuide()
	g.Rules[0].Confirmations = 3
	md := renderGuideMarkdown(4, g)
	for _, want := range []string{
		"(версия 4)", "## Ориентиры экспертов", "- [R1] Эксперты дробят мельче", "подтверждено: 3 проекта",
		"подтверждено: 1 проект;", "## Уроки\n\n_(пока нет)_",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
}
