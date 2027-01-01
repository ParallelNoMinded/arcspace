package api

// Мониторинг и алерты (internal/alerting, internal/llmlog): правила, дрейф
// архитектуры проектов, журнал LLM-вызовов. Адаптер — единственное место, где
// api знает об этих модулях.
//
//   GET  /api/monitoring/alerts?history=1     — открытые алерты (и история)
//   POST /api/monitoring/alerts/{id}/ack      — подтвердить алерт
//   GET  /api/monitoring/llm/calls?hours=&model=&purpose=&outcome=
//   GET  /api/monitoring/llm/stats?hours=

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/alerting"
	"arcspace/backend/internal/alerting/rules"
	"arcspace/backend/internal/archgraph"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/llmlog"
	"arcspace/backend/internal/observability"

	"github.com/jackc/pgx/v5/pgxpool"
)

// driftRule — алерты дрейфа: состояние проекта приходит со снимком графа.
var driftRule = alerting.NewStateRule("drift")

// driftByProject — находки последних снимков по проектам для метрики
// arcspace_drift_findings (сумма по проектам: лейбл проекта не нужен Prometheus).
var driftByProject = struct {
	sync.Mutex
	m map[string]map[[2]string]int
}{m: map[string]map[[2]string]int{}}

// observeProjectDrift — метрика и алерты дрейфа по свежему графу проекта.
func observeProjectDrift(ctx context.Context, pool *pgxpool.Pool, projectID string, g archgraph.Graph) {
	findings := projectFindings(ctx, pool, projectID, g)
	counts := map[[2]string]int{}
	critical, abnormal := 0, 0
	for _, f := range findings {
		counts[[2]string{f.Class, f.Dim}]++
		if f.Severity == "critical" {
			critical++
		}
		if (f.Class == archgraph.ClassHallucination || f.Class == archgraph.ClassPRD || f.Class == archgraph.ClassImplementation) && (f.Severity == "critical" || f.Severity == "high") {
			abnormal++
		}
	}
	updateDriftMetric(projectID, counts)

	title := projectID
	// осознанно игнорируем: название — только для текста алерта;
	// при ошибке останется id проекта.
	// осознанно игнорируем: ошибка не влияет на результат операции.
	_ = pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(title, ''), id::text) FROM saved_projects WHERE id=$1`, projectID).Scan(&title)
	link := "project:" + projectID + ":control"
	var sigs []alerting.Signal
	if critical > 0 {
		sigs = append(sigs, alerting.Signal{Key: alerting.ScopeKey("drift", projectID, "critical"), Severity: alerting.SevCritical,
			Title:  fmt.Sprintf("«%s»: %d критичных расхождений PRD, схем и WBS", title, critical),
			Detail: "Пакет Prod заблокирован до исправления или решения", Link: link})
	}
	if abnormal > 0 {
		sigs = append(sigs, alerting.Signal{Key: alerting.ScopeKey("drift", projectID, "abnormal"), Severity: alerting.SevHigh,
			Title:  fmt.Sprintf("«%s»: %d ненормальных дрейфов (галлюцинации, нарушения PRD, расхождения с кодом)", title, abnormal),
			Detail: "Элементы без источника в PRD или решении, противоречащие PRD или реализованные в коде без схемы", Link: link})
	}
	driftRule.Set(projectID, sigs)
}

func updateDriftMetric(projectID string, counts map[[2]string]int) {
	driftByProject.Lock()
	defer driftByProject.Unlock()
	driftByProject.m[projectID] = counts
	rt := observability.Global()
	if rt == nil || rt.Metrics == nil {
		return
	}
	total := map[[2]string]int{}
	for _, pc := range driftByProject.m {
		for k, n := range pc {
			total[k] += n
		}
	}
	rt.Metrics.DriftFindings.Reset()
	for k, n := range total {
		rt.Metrics.DriftFindings.WithLabelValues(k[0], k[1]).Set(float64(n))
	}
}

// pgJobCounts — счётчики очереди задач для правил алертов.
type pgJobCounts struct{ pool *pgxpool.Pool }

func (p pgJobCounts) FailedSince(ctx context.Context, since time.Time) (map[string]int, error) {
	rows, err := p.pool.Query(ctx, `SELECT type, COUNT(*) FROM analysis_jobs WHERE status = 'failed' AND updated_at >= $1 GROUP BY type`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var t string
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, rows.Err()
}

func (p pgJobCounts) QueuedBefore(ctx context.Context, before time.Time) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT COUNT(*) FROM analysis_jobs WHERE status = 'queued' AND created_at < $1`, before).Scan(&n)
	return n, err
}

func envFloat(key string, def float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(key), 64); err == nil {
		return v
	}
	return def
}

func envString(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// LLMHistory — журнал LLM-вызовов, который читают правила.
type LLMHistory interface {
	rules.LLMStats
	rules.LLMSpend
}

// AlertRules — встроенные правила. Пороги — в коде, бюджеты LLM — env
// (0 — правило выключено): LLM_DAILY_BUDGET_USD на сутки, LLM_RUN_BUDGET_USD
// на один прогон генерации за 24 ч.
// Диск: DISK_ALERT_PATH (по умолчанию /), пороги DISK_WARN_PERCENT (80) и
// DISK_CRIT_PERCENT (90).
func AlertRules(pool *pgxpool.Pool, llm LLMHistory) []alerting.Rule {
	jobs := pgJobCounts{pool: pool}
	return []alerting.Rule{
		rules.LLMErrorRate(llm, 15*time.Minute, 5, 0.3),
		rules.LLMLatency(llm, 15*time.Minute, 5, time.Duration(envFloat("LLM_P95_LIMIT_SECONDS", 180))*time.Second),
		rules.LLMDailyBudget(llm, envFloat("LLM_DAILY_BUDGET_USD", 0)),
		rules.LLMRunCost(llm, 24*time.Hour, envFloat("LLM_RUN_BUDGET_USD", 0)),
		rules.LLMUnpriced(llm, ai.IsPriced),
		rules.JobFailures(jobs, 30*time.Minute, 3),
		rules.JobsStuck(jobs, 10*time.Minute),
		rules.DiskUsage(statfsDisk{path: envString("DISK_ALERT_PATH", "/")}, envFloat("DISK_WARN_PERCENT", 80), envFloat("DISK_CRIT_PERCENT", 90)),
		driftRule.Rule(),
	}
}

// RunAlerting — цикл правил; после каждого прохода — метрика открытых алертов.
func RunAlerting(ctx context.Context, engine *alerting.Engine, store alerting.Store, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := engine.Tick(ctx); err != nil {
			slog.Warn("alerting: tick failed", "error", err)
		}
		if open, err := store.List(ctx, 0, false); err == nil {
			if rt := observability.Global(); rt != nil && rt.Metrics != nil {
				rt.Metrics.AlertsFiring.Reset()
				for _, sev := range []string{alerting.SevCritical, alerting.SevHigh, alerting.SevMedium} {
					rt.Metrics.AlertsFiring.WithLabelValues(sev).Set(0)
				}
				for _, a := range open {
					rt.Metrics.AlertsFiring.WithLabelValues(a.Severity).Inc()
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// AlertsHandler — список и подтверждение алертов (admin).
func AlertsHandler(store alerting.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/monitoring/alerts"), "/")
		switch {
		case rest == "" && r.Method == http.MethodGet:
			limit := 100
			list, err := store.List(r.Context(), limit, r.URL.Query().Get("history") == "1")
			if err != nil {
				slog.Error("alerts list", "error", err)
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, list)
		case strings.HasSuffix(rest, "/ack") && r.Method == http.MethodPost:
			id, err := strconv.ParseInt(strings.TrimSuffix(rest, "/ack"), 10, 64)
			if err != nil {
				JSONError(w, "invalid id", http.StatusBadRequest)
				return
			}
			if err := store.Ack(r.Context(), id, auth.ContextEmail(r.Context()), time.Now()); err != nil {
				if errors.Is(err, alerting.ErrNotFound) {
					JSONError(w, "alert not found", http.StatusNotFound)
					return
				}
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		default:
			JSONError(w, "not found", http.StatusNotFound)
		}
	}
}

// LLMCallsHandler — журнал и сводка LLM-вызовов (admin).
func LLMCallsHandler(store llmlog.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		q := r.URL.Query()
		hours, err := strconv.Atoi(q.Get("hours"))
		if err != nil || hours <= 0 || hours > 24*30 {
			hours = 24
		}
		since := time.Now().Add(-time.Duration(hours) * time.Hour)
		switch strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/monitoring/llm"), "/") {
		case "calls":
			limit, _ := strconv.Atoi(q.Get("limit"))
			list, err := store.List(r.Context(), llmlog.Filter{Since: since, Model: q.Get("model"), Purpose: q.Get("purpose"), Outcome: q.Get("outcome"),
				ProjectID: q.Get("project"), JobID: q.Get("job"), User: q.Get("user"), Limit: limit})
			if err != nil {
				slog.Error("llm calls", "error", err)
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, list)
		case "stats":
			stats, err := store.Stats(r.Context(), since)
			if err != nil {
				slog.Error("llm stats", "error", err)
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, stats)
		case "spend":
			spend, err := store.Spend(r.Context(), since, llmlog.SpendBy(q.Get("by")))
			if err != nil {
				slog.Error("llm spend", "error", err)
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, spend)
		default:
			JSONError(w, "not found", http.StatusNotFound)
		}
	}
}
