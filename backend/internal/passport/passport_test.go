package passport

import (
	"context"
	"strings"
	"testing"
	"time"
)

type fakeLLM struct {
	answers []string
	calls   []string
}

func (f *fakeLLM) Complete(_ context.Context, purpose, _ string, _ bool) (string, error) {
	f.calls = append(f.calls, purpose)
	if purpose == "passport.alternatives" {
		return `{"alternatives":[{"name":"Свой индекс на pgvector","hoursDelta":14,"risk":"low"},{"name":"Qdrant в кластере","prdConflict":"Лишнее хранилище сверх guardrails","hoursDelta":22}]}`, nil
	}
	a := f.answers[0]
	if len(f.answers) > 1 {
		f.answers = f.answers[1:]
	}
	return a, nil
}

const runA = "```json\n" + `{"facts":[
 {"dim":"stack","key":"Язык автопроверки","value":"Python","section":"§9","quote":"Python одной версии, фиксированный список библиотек"},
 {"dim":"stack","key":"Фреймворк","value":"FastAPI 0.110","section":"§5","quote":"используем FastAPI 0.110"}],
 "gaps":[{"dim":"stores","title":"Поиск по базе знаний","why":"PRD оставляет выбор архитектору","section":"§6.5","escalate":true,
   "alternatives":[{"name":"Managed RAG Cloud.ru","hoursDelta":-18,"risk":"medium","recommended":true}]},
  {"dim":"platform","title":"Облачный провайдер","alternatives":[{"name":"Cloud.ru"},{"name":"Yandex Cloud"},{"name":"VK Cloud"}]}]}` + "\n```"

const runB = `{"facts":[],"gaps":[{"dim":"stores","title":"Поиск по базе знаний курса","alternatives":[
 {"name":"Managed RAG (Cloud.ru)","hoursDelta":-16},{"name":"PostgreSQL + pgvector","hoursDelta":14}]}]}`

func TestExtractVerifiesQuotesAndMergesRuns(t *testing.T) {
	prd := pilotPRD + "\n## 9. Среда запуска\n* Python одной версии, фиксированный список библиотек и одна СУБД для SQL.\n"
	llm := &fakeLLM{answers: []string{runA, runB, runB}}
	p, err := Extract(context.Background(), llm, prd, 3)
	if err != nil {
		t.Fatal(err)
	}
	if p.Runs != 3 {
		t.Errorf("runs = %d", p.Runs)
	}
	var stack []Fact
	for _, f := range p.Facts {
		if f.Dim == "stack" {
			stack = append(stack, f)
		}
		if f.ID == "" || f.Status != "proposed" {
			t.Errorf("fact not initialised: %+v", f)
		}
	}
	if len(stack) != 1 || stack[0].Value != "Python" || stack[0].Citation.Section != "§9" {
		t.Fatalf("stack facts = %+v (invented FastAPI version must be dropped)", stack)
	}
	if p.Facts[0].Origin != "rules" || p.Facts[0].Value != "Cloud.ru" {
		t.Errorf("rule facts first: %+v", p.Facts[0])
	}
	// Платформа уже задана фактом — пробел «Облачный провайдер» отброшен.
	if len(p.Gaps) != 1 {
		t.Fatalf("gaps = %+v", p.Gaps)
	}
	g := p.Gaps[0]
	if g.ID != "G1" || !g.Escalate || g.Status != "open" {
		t.Errorf("gap = %+v", g)
	}
	if len(g.Alternatives) < MinAlternatives {
		t.Fatalf("only %d alternatives", len(g.Alternatives))
	}
	// runA and both runB name Managed RAG: three votes.
	if g.Alternatives[0].Name != "Managed RAG Cloud.ru" || g.Alternatives[0].Votes != 3 || !g.Alternatives[0].Recommended {
		t.Errorf("consensus leader = %+v", g.Alternatives[0])
	}
	last := g.Alternatives[len(g.Alternatives)-1]
	if last.PRDConflict == "" || last.Recommended {
		t.Errorf("PRD-conflicting alternative must go last: %+v", last)
	}
	if strings.Count(strings.Join(llm.calls, ","), "passport.alternatives") != 1 {
		t.Errorf("calls = %v", llm.calls)
	}
}

func TestDecideAndConstraints(t *testing.T) {
	llm := &fakeLLM{answers: []string{runB}}
	p, err := Extract(context.Background(), llm, pilotPRD, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetFact(p.Facts[0].ID, "locked", ""); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
	d, err := p.Decide("G1", "b", "один индекс на всё", "head@raft", now)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "ADR-P1" || p.Gaps[0].Status != "decided" || p.Gaps[0].DecisionID != "ADR-P1" {
		t.Errorf("decision = %+v gap = %+v", d, p.Gaps[0])
	}
	d2, _ := p.Decide("G1", "a", "", "head@raft", now)
	if len(p.ActiveDecisions()) != 1 || p.ActiveDecisions()[0].ID != d2.ID {
		t.Errorf("re-decision must supersede: %+v", p.Decisions)
	}
	c := p.Constraints()
	if !strings.Contains(c, "Cloud.ru (PRD") || !strings.Contains(c, "(решение "+d2.ID+")") {
		t.Errorf("constraints:\n%s", c)
	}
	if err := p.Reopen("G1"); err != nil || len(p.ActiveDecisions()) != 0 || p.Gaps[0].Status != "open" {
		t.Errorf("reopen: %v %+v", err, p.Gaps[0])
	}
	if _, err := p.Decide("G9", "a", "", "", now); err != ErrUnknownGap {
		t.Errorf("unknown gap: %v", err)
	}
}
