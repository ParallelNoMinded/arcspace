package api

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"

	"arcspace/backend/internal/jobs"
)

// MonitoringStatusHandler — GET /api/monitoring/status: какие observability-
// сервисы сконфигурированы (env-переменные). UI вкладки «Мониторинг» прячет
// iframe-дашборды, если стек не развёрнут (graceful degradation в проде).
func MonitoringStatusHandler() http.HandlerFunc {
	type status struct {
		Grafana bool              `json:"grafana"`
		Phoenix bool              `json:"phoenix"`
		Tempo   bool              `json:"tempo"`
		URLs    map[string]string `json:"urls"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		grafana := os.Getenv("GRAFANA_URL")
		phoenix := os.Getenv("PHOENIX_URL")
		tempo := os.Getenv("TEMPO_URL")
		s := status{
			Grafana: grafana != "",
			Phoenix: phoenix != "",
			Tempo:   tempo != "",
			URLs: map[string]string{
				"grafana": grafana,
				"phoenix": phoenix,
				"tempo":   tempo,
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s)
	}
}

// RecentJobsHandler — GET /api/admin/jobs/recent?limit=N: последние AI-job
// из БД (тип/статус/автор/ошибка/trace_id). Работает на любом окружении —
// зависит только от собственной БД приложения, не от observability-стека.
func RecentJobsHandler(m *jobs.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 50
		if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 500 {
			limit = v
		}
		list, err := m.Store().ListRecent(r.Context(), limit)
		if err != nil {
			JSONError(w, "failed to list jobs", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(list)
	}
}