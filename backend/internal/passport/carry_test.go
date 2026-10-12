package passport

import (
	"context"
	"testing"
	"time"
)

func TestCarryKeepsArchitectWork(t *testing.T) {
	old, _ := Extract(context.Background(), &fakeLLM{answers: []string{runB}}, pilotPRD, 1)
	_ = old.SetFact(old.Facts[0].ID, "locked", "")
	pick := ""
	for _, a := range old.Gaps[0].Alternatives {
		if a.Name == "PostgreSQL + pgvector" {
			pick = a.ID
		}
	}
	if _, err := old.Decide("G1", pick, "", "head", time.Now()); err != nil {
		t.Fatal(err)
	}
	next, _ := Extract(context.Background(), &fakeLLM{answers: []string{runB}}, pilotPRD, 1)
	got := Carry(old, next)
	if got.Facts[0].Status != "locked" {
		t.Errorf("locked fact lost: %+v", got.Facts[0])
	}
	if len(got.Gaps) != 1 || got.Gaps[0].Status != "decided" || got.Gaps[0].DecisionID != "ADR-P1" {
		t.Fatalf("decided gap lost: %+v", got.Gaps)
	}
	chosen := ""
	for _, a := range got.Gaps[0].Alternatives {
		if a.ID == got.Gaps[0].Chosen {
			chosen = a.Name
		}
	}
	if chosen != "PostgreSQL + pgvector" {
		t.Errorf("chosen = %q", chosen)
	}
	if len(got.ActiveDecisions()) != 1 {
		t.Errorf("decisions = %+v", got.Decisions)
	}
}
