package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func driftInput(t *testing.T, mutate func(ph []WBSPhase, ep []WBSEpic, st []WBSStory, tk []WBSTask) ([]WBSPhase, []WBSEpic, []WBSStory, []WBSTask)) CheckInput {
	t.Helper()
	in := fewShotInput()
	ph, ep, st, tk := wbsFixture()
	if mutate != nil {
		ph, ep, st, tk = mutate(ph, ep, st, tk)
	}
	in.WBS.Phases, in.WBS.Epics, in.WBS.Stories, in.WBS.Tasks = rawJSON(t, ph), rawJSON(t, ep), rawJSON(t, st), rawJSON(t, tk)
	in.PRD = "- Менеджер должен создавать кампанию обзвона\n"
	return in
}

func TestDriftIdentical(t *testing.T) {
	a := driftInput(t, nil)
	r := ComputeDrift(a, driftInput(t, nil))
	if r.Drift != 0 || r.Verdict != "excellent" || r.SameInputs == nil || !*r.SameInputs {
		t.Fatalf("drift=%v verdict=%s same=%v", r.Drift, r.Verdict, r.SameInputs)
	}
}

// Позиционные id и порядок не влияют: сопоставление по содержимому.
func TestDriftIgnoresIDsAndOrder(t *testing.T) {
	b := driftInput(t, func(ph []WBSPhase, ep []WBSEpic, st []WBSStory, tk []WBSTask) ([]WBSPhase, []WBSEpic, []WBSStory, []WBSTask) {
		ph[0].ID, ep[0].ID, ep[0].PhaseID = "PHASE-009", "EPIC-007", "PHASE-009"
		st[0].ID, st[0].EpicID = "US-042", "EPIC-007"
		for i := range tk {
			tk[i].ID, tk[i].StoryID = "X-"+tk[i].ID, "US-042"
		}
		tk[0], tk[2] = tk[2], tk[0]
		return ph, ep, st, tk
	})
	b.Diagrams["c2"] = strings.ReplaceAll(b.Diagrams["c2"], "api_gw", "gateway") // label «API Gateway» тот же
	r := ComputeDrift(driftInput(t, nil), b)
	if r.WBS.Drift != 0 {
		t.Errorf("wbs drift = %v, want 0: %+v", r.WBS.Drift, r.WBS.Components)
	}
	if r.Arch.Drift != 0 {
		t.Errorf("arch drift = %v, want 0", r.Arch.Drift)
	}
}

func TestDriftSmallChange(t *testing.T) {
	b := driftInput(t, func(ph []WBSPhase, ep []WBSEpic, st []WBSStory, tk []WBSTask) ([]WBSPhase, []WBSEpic, []WBSStory, []WBSTask) {
		tk[1].EstimatedHours = 6
		return ph, ep, st, tk
	})
	b.Diagrams["c2"] = strings.ReplaceAll(b.Diagrams["c2"], `"Python / LLM"`, `"Go"`)
	r := ComputeDrift(driftInput(t, nil), b)
	if r.Drift <= 0 || r.Drift > driftOK {
		t.Fatalf("drift = %v, want (0, %v]", r.Drift, driftOK)
	}
	if r.HoursDeltaPct != 11.1 {
		t.Errorf("hours delta = %v, want 11.1 (16 → 18 ч)", r.HoursDeltaPct)
	}
}

func TestDriftCompletelyDifferent(t *testing.T) {
	b := CheckInput{Diagrams: map[string]string{
		"c2": "@startuml\nSystem_Boundary(s, \"Shop\") {\n Container(cart, \"Корзина\", \"Java\", \"\")\n}\n@enduml",
	}}
	other := []WBSStory{{ID: "US-001", EpicID: "EPIC-001", Name: "Оплата заказа картой"}}
	b.WBS.Stories, _ = json.Marshal(other)
	b.WBS.Tasks, _ = json.Marshal([]WBSTask{{ID: "T-1", StoryID: "US-001", Name: "Интеграция с эквайрингом банка", EstimatedHours: 10}})
	r := ComputeDrift(driftInput(t, nil), b)
	if r.Verdict != "alarm" || r.Drift < 0.9 {
		t.Fatalf("drift=%v verdict=%s", r.Drift, r.Verdict)
	}
}

func TestDriftDeterministic(t *testing.T) {
	b := driftInput(t, func(ph []WBSPhase, ep []WBSEpic, st []WBSStory, tk []WBSTask) ([]WBSPhase, []WBSEpic, []WBSStory, []WBSTask) {
		tk[0].Name = "REST API для кампаний"
		return ph, ep, st, tk
	})
	first, _ := json.Marshal(ComputeDrift(driftInput(t, nil), b))
	for i := 0; i < 20; i++ {
		got, _ := json.Marshal(ComputeDrift(driftInput(t, nil), b))
		if string(got) != string(first) {
			t.Fatalf("run %d differs", i)
		}
	}
}

// Ревью: контейнер, который есть только в Deploy, не должен давать дрейф проекта с самим собой.
func TestDriftSelfWithDeployOnlyContainer(t *testing.T) {
	in := driftInput(t, nil)
	in.Diagrams["deploy"] += "\nContainer(replica, \"Replica\", \"PostgreSQL 16\")\nRel(pg, replica, \"replication\", \"TCP\")\n"
	if r := ComputeDrift(in, in); r.Drift != 0 {
		t.Fatalf("self drift = %v: %+v", r.Drift, r.Arch.Components)
	}
}
