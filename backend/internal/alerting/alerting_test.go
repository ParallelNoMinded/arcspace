package alerting

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestEngineFireRefreshResolve(t *testing.T) {
	ctx := context.Background()
	store := NewMemStore()
	firing := true
	rule := Rule{ID: "r", Evaluate: func(context.Context) (Result, error) {
		if !firing {
			return Result{}, nil
		}
		return Result{Signals: []Signal{{Key: "r:x", Severity: SevHigh, Title: "x"}}}, nil
	}}
	broken := Rule{ID: "b", Evaluate: func(context.Context) (Result, error) { return Result{}, errors.New("source down") }}
	e := NewEngine(store, rule, broken)
	_ = store.Fire(ctx, Signal{Key: "b:old", RuleID: "b", Severity: SevMedium}, time.Now())

	for i := 0; i < 2; i++ {
		if err := e.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	open, _ := store.List(ctx, 0, false)
	if len(open) != 2 {
		t.Fatalf("one alert per key, broken rule keeps its alert: %+v", open)
	}
	firing = false
	_ = e.Tick(ctx)
	open, _ = store.List(ctx, 0, false)
	if len(open) != 1 || open[0].Key != "b:old" {
		t.Fatalf("r:x must resolve, b:old stays: %+v", open)
	}
	all, _ := store.List(ctx, 0, true)
	if len(all) != 2 || all[1].Status != StatusResolved || all[1].ResolvedAt == nil {
		t.Fatalf("history: %+v", all)
	}
	if err := store.Ack(ctx, all[0].ID, "lead@x", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := store.Ack(ctx, 999, "lead@x", time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ack unknown: %v", err)
	}
}

func TestStateRuleCoversOnlyKnownScopes(t *testing.T) {
	ctx := context.Background()
	store := NewMemStore()
	sr := NewStateRule("drift")
	// Alerts of two projects survived a restart; only p1 is known after it.
	_ = store.Fire(ctx, Signal{Key: ScopeKey("drift", "p1", "critical"), RuleID: "drift"}, time.Now())
	_ = store.Fire(ctx, Signal{Key: ScopeKey("drift", "p2", "critical"), RuleID: "drift"}, time.Now())
	e := NewEngine(store, sr.Rule())
	sr.Set("p1", nil)
	_ = e.Tick(ctx)
	open, _ := store.List(ctx, 0, false)
	if len(open) != 1 || open[0].Key != "drift:p2:critical" {
		t.Fatalf("p1 healthy → resolved, p2 unknown → kept: %+v", open)
	}
	sr.Set("p3", []Signal{{Key: ScopeKey("drift", "p3", "abnormal"), Severity: SevHigh}})
	_ = e.Tick(ctx)
	open, _ = store.List(ctx, 0, false)
	if len(open) != 2 {
		t.Fatalf("p3 fires: %+v", open)
	}
	if ScopeOfKey("drift", "drift:p3:abnormal") != "p3" || ScopeOfKey("drift", "other:p3") != "" {
		t.Fatal("ScopeOfKey")
	}
}
