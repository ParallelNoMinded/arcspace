package pgstore

import (
	"context"
	"os"
	"testing"
	"time"

	"arcspace/backend/internal/llmlog"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreRoundTrip(t *testing.T) {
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
	if _, err := pool.Exec(ctx, Schema+AttributionSchema+`TRUNCATE llm_calls;`); err != nil {
		t.Fatal(err)
	}
	s := New(pool)
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { s.Run(rctx); close(done) }()
	now := time.Now()
	for i := 0; i < 10; i++ {
		c := llmlog.Call{At: now.Add(-time.Duration(i) * time.Second), Provider: "p", Model: "glm-5", Purpose: "arch_model",
			PromptVersion: "core-v2", Outcome: "ok", DurationMs: int64(1000 * (i + 1)), PromptTokens: 100, CompletionTokens: 50, CostUSD: 0.01}
		if i < 3 {
			c.Outcome, c.Error = "error", "upstream 500"
		}
		if i%2 == 0 {
			c.ProjectID, c.User, c.JobID = "proj-a", "a@raft.ru", "job-1"
		}
		s.Record(c)
	}
	cancel()
	<-done // drains and flushes

	calls, err := s.List(ctx, llmlog.Filter{Since: now.Add(-time.Hour), Outcome: "error"})
	if err != nil || len(calls) != 3 || calls[0].PromptVersion != "core-v2" {
		t.Fatalf("list: %+v %v", calls, err)
	}
	stats, err := s.Stats(ctx, now.Add(-time.Hour))
	if err != nil || len(stats) != 1 || stats[0].Calls != 10 || stats[0].Errors != 3 || stats[0].Tokens != 1500 || stats[0].P95Ms < 9000 {
		t.Fatalf("stats: %+v %v", stats, err)
	}
	byJob, err := s.List(ctx, llmlog.Filter{Since: now.Add(-time.Hour), JobID: "job-1"})
	if err != nil || len(byJob) != 5 || byJob[0].ProjectID != "proj-a" || byJob[0].User != "a@raft.ru" {
		t.Fatalf("list by job: %+v %v", byJob, err)
	}
	spend, err := s.Spend(ctx, now.Add(-time.Hour), llmlog.SpendByProject)
	if err != nil || len(spend) != 2 {
		t.Fatalf("spend: %+v %v", spend, err)
	}
	for _, sp := range spend {
		if sp.Key == "proj-a" && sp.Calls != 5 {
			t.Fatalf("spend proj-a: %+v", sp)
		}
	}
}
