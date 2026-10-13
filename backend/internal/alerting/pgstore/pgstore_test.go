package pgstore

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"arcspace/backend/internal/alerting"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreLifecycle(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, Schema+`TRUNCATE alerts;`); err != nil {
		t.Fatal(err)
	}
	s := New(pool)
	sig := alerting.Signal{Key: "llm_error_rate:glm-5", RuleID: "llm_error_rate", Severity: alerting.SevHigh, Title: "a"}
	t0 := time.Now()
	if err := s.Fire(ctx, sig, t0); err != nil {
		t.Fatal(err)
	}
	sig.Title = "b"
	if err := s.Fire(ctx, sig, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	open, _ := s.List(ctx, 0, false)
	if len(open) != 1 || open[0].Title != "b" || !open[0].LastSeenAt.After(open[0].FiredAt) {
		t.Fatalf("refresh: %+v", open)
	}
	if err := s.Resolve(ctx, sig.Key, t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Fires again after resolve: a new alert, history keeps the old one.
	if err := s.Fire(ctx, sig, t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	all, _ := s.List(ctx, 0, true)
	if len(all) != 2 || all[0].Status != alerting.StatusFiring || all[1].Status != alerting.StatusResolved {
		t.Fatalf("history: %+v", all)
	}
	if err := s.Ack(ctx, all[0].ID, "lead@x", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.Ack(ctx, -1, "lead@x", time.Now()); !errors.Is(err, alerting.ErrNotFound) {
		t.Fatalf("ack unknown: %v", err)
	}
}
