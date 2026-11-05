// Package rules holds the built-in alert rules of ArcSpace. Each rule reads
// its source through a narrow interface, so a source can move (LLM history to
// another store, jobs to another queue) without touching the rules.
package rules

import (
	"context"
	"fmt"
	"sort"
	"time"

	"arcspace/backend/internal/alerting"
	"arcspace/backend/internal/llmlog"
)

// LLMStats is the part of the LLM call history the rules need.
type LLMStats interface {
	Stats(ctx context.Context, since time.Time) ([]llmlog.Stat, error)
}

type modelAgg struct {
	calls, errors int
	p95           int64
	cost          float64
}

func byModel(stats []llmlog.Stat) (map[string]*modelAgg, []string) {
	out := map[string]*modelAgg{}
	for _, s := range stats {
		a := out[s.Model]
		if a == nil {
			a = &modelAgg{}
			out[s.Model] = a
		}
		a.calls += s.Calls
		a.errors += s.Errors
		a.cost += s.CostUSD
		if s.P95Ms > a.p95 {
			a.p95 = s.P95Ms
		}
	}
	names := make([]string, 0, len(out))
	for m := range out {
		names = append(names, m)
	}
	sort.Strings(names)
	return out, names
}

// LLMErrorRate fires per model when at least minCalls calls in the window
// failed in share ≥ threshold.
func LLMErrorRate(src LLMStats, window time.Duration, minCalls int, threshold float64) alerting.Rule {
	return alerting.Rule{ID: "llm_error_rate", Evaluate: func(ctx context.Context) (alerting.Result, error) {
		stats, err := src.Stats(ctx, time.Now().Add(-window))
		if err != nil {
			return alerting.Result{}, err
		}
		agg, names := byModel(stats)
		var out []alerting.Signal
		for _, m := range names {
			a := agg[m]
			if a.calls < minCalls {
				continue
			}
			share := float64(a.errors) / float64(a.calls)
			if share < threshold {
				continue
			}
			sev := alerting.SevHigh
			if share >= 0.8 {
				sev = alerting.SevCritical
			}
			out = append(out, alerting.Signal{Key: "llm_error_rate:" + m, Severity: sev,
				Title:  fmt.Sprintf("Модель %s: %.0f%% вызовов с ошибкой", m, share*100),
				Detail: fmt.Sprintf("%d из %d вызовов за %s завершились ошибкой", a.errors, a.calls, window), Link: "monitoring:llm"})
		}
		return alerting.Result{Signals: out}, nil
	}}
}

// LLMLatency fires per model when p95 latency in the window exceeds limit.
func LLMLatency(src LLMStats, window time.Duration, minCalls int, limit time.Duration) alerting.Rule {
	return alerting.Rule{ID: "llm_latency", Evaluate: func(ctx context.Context) (alerting.Result, error) {
		stats, err := src.Stats(ctx, time.Now().Add(-window))
		if err != nil {
			return alerting.Result{}, err
		}
		agg, names := byModel(stats)
		var out []alerting.Signal
		for _, m := range names {
			a := agg[m]
			if a.calls < minCalls || time.Duration(a.p95)*time.Millisecond <= limit {
				continue
			}
			out = append(out, alerting.Signal{Key: "llm_latency:" + m, Severity: alerting.SevMedium,
				Title:  fmt.Sprintf("Модель %s отвечает медленно: p95 %s", m, (time.Duration(a.p95) * time.Millisecond).Round(time.Second)),
				Detail: fmt.Sprintf("Порог %s, вызовов за %s: %d", limit, window, a.calls), Link: "monitoring:llm"})
		}
		return alerting.Result{Signals: out}, nil
	}}
}

// budgetWarnShare — share of the daily budget at which an early warning fires.
const budgetWarnShare = 0.8

// LLMDailyBudget warns when today's (UTC) LLM spend reaches 80% of the budget
// and fires high once it exceeds it; budget ≤ 0 disables the rule.
func LLMDailyBudget(src LLMStats, budgetUSD float64) alerting.Rule {
	return alerting.Rule{ID: "llm_budget", Evaluate: func(ctx context.Context) (alerting.Result, error) {
		if budgetUSD <= 0 {
			return alerting.Result{}, nil
		}
		day := time.Now().UTC().Truncate(24 * time.Hour)
		stats, err := src.Stats(ctx, day)
		if err != nil {
			return alerting.Result{}, err
		}
		total := 0.0
		for _, s := range stats {
			total += s.CostUSD
		}
		date := day.Format("2006-01-02")
		switch {
		case total > budgetUSD:
			return alerting.Result{Signals: []alerting.Signal{{Key: "llm_budget:" + date, Severity: alerting.SevHigh,
				Title:  fmt.Sprintf("Расход на LLM за сегодня $%.2f — выше бюджета $%.2f", total, budgetUSD),
				Detail: "Бюджет задаётся переменной LLM_DAILY_BUDGET_USD", Link: "monitoring:llm"}}}, nil
		case total >= budgetWarnShare*budgetUSD:
			return alerting.Result{Signals: []alerting.Signal{{Key: "llm_budget_warn:" + date, Severity: alerting.SevMedium,
				Title:  fmt.Sprintf("Расход на LLM за сегодня $%.2f — %.0f%% бюджета $%.2f", total, total/budgetUSD*100, budgetUSD),
				Detail: "Бюджет задаётся переменной LLM_DAILY_BUDGET_USD", Link: "monitoring:llm"}}}, nil
		}
		return alerting.Result{}, nil
	}}
}

// LLMSpend is the part of the LLM call history the spend rules need.
type LLMSpend interface {
	Spend(ctx context.Context, since time.Time, by llmlog.SpendBy) ([]llmlog.Spend, error)
}

// LLMRunCost fires per generation run (job) that spent more than limitUSD in
// the window: a run looping on retries or an oversized PRD shows up before
// the daily budget does. limit ≤ 0 disables the rule.
func LLMRunCost(src LLMSpend, window time.Duration, limitUSD float64) alerting.Rule {
	return alerting.Rule{ID: "llm_run_cost", Evaluate: func(ctx context.Context) (alerting.Result, error) {
		if limitUSD <= 0 {
			return alerting.Result{}, nil
		}
		runs, err := src.Spend(ctx, time.Now().Add(-window), llmlog.SpendByJob)
		if err != nil {
			return alerting.Result{}, err
		}
		var out []alerting.Signal
		for _, r := range runs {
			if r.Key == "" || r.CostUSD <= limitUSD {
				continue
			}
			out = append(out, alerting.Signal{Key: "llm_run_cost:" + r.Key, Severity: alerting.SevHigh,
				Title:  fmt.Sprintf("Прогон %s потратил $%.2f на LLM — выше лимита $%.2f", r.Key, r.CostUSD, limitUSD),
				Detail: fmt.Sprintf("%d вызовов, %d токенов. Лимит задаётся переменной LLM_RUN_BUDGET_USD", r.Calls, r.Tokens), Link: "monitoring:llm"})
		}
		return alerting.Result{Signals: out}, nil
	}}
}

// LLMUnpriced fires per model that spent tokens today (UTC) without a known
// price: its calls are recorded at $0, so spend and the budget are understated.
func LLMUnpriced(src LLMStats, isPriced func(model string) bool) alerting.Rule {
	return alerting.Rule{ID: "llm_unpriced", Evaluate: func(ctx context.Context) (alerting.Result, error) {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		stats, err := src.Stats(ctx, day)
		if err != nil {
			return alerting.Result{}, err
		}
		tokens := map[string]int64{}
		for _, s := range stats {
			if s.Tokens > 0 && !isPriced(s.Model) {
				tokens[s.Model] += s.Tokens
			}
		}
		names := make([]string, 0, len(tokens))
		for m := range tokens {
			names = append(names, m)
		}
		sort.Strings(names)
		var out []alerting.Signal
		for _, m := range names {
			out = append(out, alerting.Signal{Key: "llm_unpriced:" + m, Severity: alerting.SevMedium,
				Title:  fmt.Sprintf("Нет цены модели %s: %d токенов за сегодня учтены как $0", m, tokens[m]),
				Detail: "Задайте цену в «Мониторинг → LLM → Цены моделей» (или в AI_PRICING_JSON)", Link: "monitoring:llm"})
		}
		return alerting.Result{Signals: out}, nil
	}}
}

// JobCounts is the part of the job queue the rules need.
type JobCounts interface {
	// FailedSince — failed jobs by type since the time.
	FailedSince(ctx context.Context, since time.Time) (map[string]int, error)
	// QueuedBefore — jobs still queued that were created before the time.
	QueuedBefore(ctx context.Context, before time.Time) (int, error)
}

// JobFailures fires per job type with at least minFailed failures in the window.
func JobFailures(src JobCounts, window time.Duration, minFailed int) alerting.Rule {
	return alerting.Rule{ID: "job_failures", Evaluate: func(ctx context.Context) (alerting.Result, error) {
		byType, err := src.FailedSince(ctx, time.Now().Add(-window))
		if err != nil {
			return alerting.Result{}, err
		}
		types := make([]string, 0, len(byType))
		for t := range byType {
			types = append(types, t)
		}
		sort.Strings(types)
		var out []alerting.Signal
		for _, t := range types {
			if n := byType[t]; n >= minFailed {
				out = append(out, alerting.Signal{Key: "job_failures:" + t, Severity: alerting.SevHigh,
					Title:  fmt.Sprintf("Задачи «%s» падают: %d за %s", t, n, window),
					Detail: "Подробности — во вкладке Jobs мониторинга", Link: "monitoring:jobs"})
			}
		}
		return alerting.Result{Signals: out}, nil
	}}
}

// JobsStuck fires when jobs wait in the queue longer than wait.
func JobsStuck(src JobCounts, wait time.Duration) alerting.Rule {
	return alerting.Rule{ID: "jobs_stuck", Evaluate: func(ctx context.Context) (alerting.Result, error) {
		n, err := src.QueuedBefore(ctx, time.Now().Add(-wait))
		if err != nil || n == 0 {
			return alerting.Result{}, err
		}
		return alerting.Result{Signals: []alerting.Signal{{Key: "jobs_stuck", Severity: alerting.SevHigh,
			Title:  fmt.Sprintf("В очереди %d задач ждут дольше %s", n, wait),
			Detail: "Воркеры заняты или остановлены", Link: "monitoring:jobs"}}}, nil
	}}
}

// DiskSpace reports usage of the filesystem the service runs on.
type DiskSpace interface {
	Usage() (used, total uint64, err error)
}

// DiskUsage fires when the disk is fuller than warnPct (medium) or critPct
// (critical). An unsupported platform or unreadable disk stays silent.
func DiskUsage(src DiskSpace, warnPct, critPct float64) alerting.Rule {
	return alerting.Rule{ID: "disk_usage", Evaluate: func(context.Context) (alerting.Result, error) {
		used, total, err := src.Usage()
		if err != nil || total == 0 {
			return alerting.Result{}, nil
		}
		pct := float64(used) * 100 / float64(total)
		key, sev := "disk_usage_warn", alerting.SevMedium
		switch {
		case pct >= critPct:
			key, sev = "disk_usage", alerting.SevCritical
		case pct < warnPct:
			return alerting.Result{}, nil
		}
		const gb = 1 << 30
		return alerting.Result{Signals: []alerting.Signal{{Key: key, Severity: sev,
			Title:  fmt.Sprintf("Диск сервера заполнен на %.0f%%", pct),
			Detail: fmt.Sprintf("Свободно %.0f ГБ из %.0f ГБ. Проверьте тома Docker и SeaweedFS (deploy/observability/storage-cleanup.sh)", float64(total-used)/gb, float64(total)/gb),
			Link:   "monitoring:overview"}}}, nil
	}}
}
