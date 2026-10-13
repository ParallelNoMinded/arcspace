package rules

import (
	"context"
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/llmlog"
)

type fakeStats []llmlog.Stat

func (f fakeStats) Stats(context.Context, time.Time) ([]llmlog.Stat, error) { return f, nil }

type fakeJobs struct {
	failed map[string]int
	queued int
}

func (f fakeJobs) FailedSince(context.Context, time.Time) (map[string]int, error) {
	return f.failed, nil
}
func (f fakeJobs) QueuedBefore(context.Context, time.Time) (int, error) { return f.queued, nil }

func TestLLMRules(t *testing.T) {
	ctx := context.Background()
	stats := fakeStats{
		{Model: "glm-5", Purpose: "arch_model", Calls: 6, Errors: 3, P95Ms: 200000, CostUSD: 4},
		{Model: "glm-5", Purpose: "passport", Calls: 4, Errors: 2, P95Ms: 10000, CostUSD: 3},
		{Model: "qwen", Purpose: "wbs", Calls: 3, Errors: 3, CostUSD: 0.5}, // too few calls
	}
	res, _ := LLMErrorRate(stats, 15*time.Minute, 5, 0.3).Evaluate(ctx)
	if len(res.Signals) != 1 || res.Signals[0].Key != "llm_error_rate:glm-5" || !strings.Contains(res.Signals[0].Title, "50%") {
		t.Fatalf("error rate: %+v", res.Signals)
	}
	res, _ = LLMLatency(stats, 15*time.Minute, 5, 3*time.Minute).Evaluate(ctx)
	if len(res.Signals) != 1 || res.Signals[0].Key != "llm_latency:glm-5" {
		t.Fatalf("latency: %+v", res.Signals)
	}
	res, _ = LLMDailyBudget(stats, 5).Evaluate(ctx)
	if len(res.Signals) != 1 || !strings.Contains(res.Signals[0].Title, "$7.50") {
		t.Fatalf("budget: %+v", res.Signals)
	}
	res, _ = LLMDailyBudget(stats, 0).Evaluate(ctx)
	if len(res.Signals) != 0 {
		t.Fatal("budget 0 disables the rule")
	}
}

func TestJobRules(t *testing.T) {
	ctx := context.Background()
	src := fakeJobs{failed: map[string]int{"diagram_all": 4, "wbs": 1}, queued: 2}
	res, _ := JobFailures(src, 30*time.Minute, 3).Evaluate(ctx)
	if len(res.Signals) != 1 || res.Signals[0].Key != "job_failures:diagram_all" {
		t.Fatalf("failures: %+v", res.Signals)
	}
	res, _ = JobsStuck(src, 10*time.Minute).Evaluate(ctx)
	if len(res.Signals) != 1 {
		t.Fatalf("stuck: %+v", res.Signals)
	}
	res, _ = JobsStuck(fakeJobs{}, 10*time.Minute).Evaluate(ctx)
	if len(res.Signals) != 0 {
		t.Fatal("no stuck jobs")
	}
}
