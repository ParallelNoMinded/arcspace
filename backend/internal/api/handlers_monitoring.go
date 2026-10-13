package api

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"

	"arcspace/backend/internal/jobs"
)

// MonitoringStatusHandler — GET /api/monitoring/status: состояние каждого
// компонента наблюдаемости — не только «задана ли переменная», но и отвечает
// ли сервис, что без него не работает и как это исправить. builtin — есть БД
// приложения (журнал LLM, алерты работают без внешнего стека).
func MonitoringStatusHandler(builtin bool) http.HandlerFunc {
	type status struct {
		Grafana    bool              `json:"grafana"`
		Phoenix    bool              `json:"phoenix"`
		Tempo      bool              `json:"tempo"`
		URLs       map[string]string `json:"urls"`
		Components []ComponentStatus `json:"components"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		grafana := os.Getenv("GRAFANA_URL")
		phoenix := os.Getenv("PHOENIX_URL")
		tempo := os.Getenv("TEMPO_URL")
		comps := checkObservability(r.Context(), builtin)
		up := map[string]bool{}
		for _, c := range comps {
			up[c.ID] = c.State == stateOK
		}
		s := status{
			// Вкладки показывают iframe, только если сервис действительно отвечает.
			Grafana: up["grafana"], Phoenix: up["phoenix"], Tempo: up["tempo"],
			URLs:       map[string]string{"grafana": grafana, "phoenix": phoenix, "tempo": tempo},
			Components: comps,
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