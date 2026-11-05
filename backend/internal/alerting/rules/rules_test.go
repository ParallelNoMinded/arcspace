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
	// $7.50 of $9: 83% — early warning, not yet over.
	res, _ = LLMDailyBudget(stats, 9).Evaluate(ctx)
	if len(res.Signals) != 1 || !strings.HasPrefix(res.Signals[0].Key, "llm_budget_warn:") || res.Signals[0].Severity != "medium" ||
		!strings.Contains(res.Signals[0].Title, "83%") {
		t.Fatalf("budget warning: %+v", res.Signals)
	}
	res, _ = LLMDailyBudget(stats, 10).Evaluate(ctx)
	if len(res.Signals) != 0 {
		t.Fatalf("below 80%%: %+v", res.Signals)
	}
}

type fakeSpend []llmlog.Spend

func (f fakeSpend) Spend(context.Context, time.Time, llmlog.SpendBy) ([]llmlog.Spend, error) {
	return f, nil
}

func TestLLMRunCost(t *testing.T) {
	ctx := context.Background()
	runs := fakeSpend{
		{Key: "job-1", Calls: 40, Tokens: 900000, CostUSD: 6.2},
		{Key: "job-2", Calls: 5, Tokens: 20000, CostUSD: 0.4},
		{Key: "", Calls: 100, CostUSD: 50}, // unattributed: not a run
	}
	res, _ := LLMRunCost(runs, 24*time.Hour, 5).Evaluate(ctx)
	if len(res.Signals) != 1 || res.Signals[0].Key != "llm_run_cost:job-1" || !strings.Contains(res.Signals[0].Title, "$6.20") {
		t.Fatalf("run cost: %+v", res.Signals)
	}
	res, _ = LLMRunCost(runs, 24*time.Hour, 0).Evaluate(ctx)
	if len(res.Signals) != 0 {
		t.Fatal("limit 0 disables the rule")
	}
}

func TestLLMUnpriced(t *testing.T) {
	ctx := context.Background()
	stats := fakeStats{
		{Model: "glm-5", Purpose: "arch_model", Tokens: 1000},
		{Model: "glm-5", Purpose: "passport", Tokens: 500},
		{Model: "gpt-4o", Purpose: "wbs", Tokens: 700, CostUSD: 0.01},
		{Model: "idle", Purpose: "wbs", Calls: 2}, // no tokens spent
	}
	priced := func(m string) bool { return m == "gpt-4o" }
	res, _ := LLMUnpriced(stats, priced).Evaluate(ctx)
	if len(res.Signals) != 1 || res.Signals[0].Key != "llm_unpriced:glm-5" || !strings.Contains(res.Signals[0].Title, "1500") {
		t.Fatalf("unpriced: %+v", res.Signals)
	}
	res, _ = LLMUnpriced(stats, func(string) bool { return true }).Evaluate(ctx)
	if len(res.Signals) != 0 {
		t.Fatal("all priced: no signals")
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

type fakeDisk struct {
	used, total uint64
	err         error
}

func (f fakeDisk) Usage() (uint64, uint64, error) { return f.used, f.total, f.err }

func TestDiskUsage(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		disk fakeDisk
		key  string
	}{
		{fakeDisk{used: 50, total: 100}, ""},
		{fakeDisk{used: 85, total: 100}, "disk_usage_warn"},
		{fakeDisk{used: 95, total: 100}, "disk_usage"},
		{fakeDisk{err: context.Canceled}, ""},
		{fakeDisk{}, ""},
	}
	for _, c := range cases {
		res, err := DiskUsage(c.disk, 80, 90).Evaluate(ctx)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if len(res.Signals) == 1 {
			got = res.Signals[0].Key
		}
		if len(res.Signals) > 1 || got != c.key {
			t.Fatalf("%+v: got %+v, want %q", c.disk, res.Signals, c.key)
		}
	}
}
