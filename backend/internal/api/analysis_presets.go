package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/mcp"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Пресеты моделей для запуска анализа (ADR-046):
//
//	GET /api/analysis-presets      — все настроенные слоты (developer+)
//	PUT /api/analysis-presets/{slot} — назначить провайдер (+ модель, пусто — модель карточки) (admin)
//	DELETE /api/analysis-presets/{slot} — снять назначение со слота (admin)
//
// Слоты фиксированы: rnd (RnD/POC), mvp (MVP), prod (Production).
// Четвёртая плашка «Выбери свою модель» ведёт на старый /provider-select
// и в БД не хранится.

// AnalysisPreset — назначение модели на слот запуска анализа.
type AnalysisPreset struct {
	Slot      string `json:"slot"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	UpdatedBy string `json:"updatedBy,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// AnalysisPresetSlots — допустимые слоты (порядок для интерфейса).
var AnalysisPresetSlots = []string{"rnd", "mvp", "prod"}

func validPresetSlot(slot string) bool {
	for _, s := range AnalysisPresetSlots {
		if s == slot {
			return true
		}
	}
	return false
}

// AnalysisPresetsHandler — GET списка и PUT назначения (гейты ролей — в routes.go:
// чтение developer+, запись admin).
func AnalysisPresetsHandler(pool *pgxpool.Pool, ps *mcp.ProviderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slot := strings.TrimPrefix(r.URL.Path, "/api/analysis-presets")
		slot = strings.Trim(slot, "/")
		switch r.Method {
		case http.MethodGet:
			if slot != "" {
				JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			listPresets(w, r, pool)
		case http.MethodPut:
			if !validPresetSlot(slot) {
				JSONError(w, "unknown preset slot (rnd|mvp|prod)", http.StatusBadRequest)
				return
			}
			putPreset(w, r, pool, ps, slot)
		case http.MethodDelete:
			if !validPresetSlot(slot) {
				JSONError(w, "unknown preset slot (rnd|mvp|prod)", http.StatusBadRequest)
				return
			}
			if _, err := pool.Exec(r.Context(), `DELETE FROM analysis_presets WHERE slot = $1`, slot); err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

// knownProvider — провайдер есть в сторе (имена сверяем регистронезависимо:
// в vault и записях написание может различаться).
func knownProvider(ps *mcp.ProviderStore, name string) bool {
	if ps.Get(name) != nil {
		return true
	}
	for _, p := range ps.List() {
		if strings.EqualFold(p.Name, name) {
			return true
		}
	}
	return false
}

func listPresets(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	rows, err := pool.Query(r.Context(),
		`SELECT slot, provider, model, updated_by, updated_at::text FROM analysis_presets ORDER BY slot`)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	out := []AnalysisPreset{}
	for rows.Next() {
		var p AnalysisPreset
		if err := rows.Scan(&p.Slot, &p.Provider, &p.Model, &p.UpdatedBy, &p.UpdatedAt); err != nil {
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		out = append(out, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"presets": out})
}

func putPreset(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, ps *mcp.ProviderStore, slot string) {
	var body struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		JSONError(w, "invalid request", http.StatusBadRequest)
		return
	}
	body.Provider = strings.TrimSpace(body.Provider)
	body.Model = strings.TrimSpace(body.Model)
	// Модель необязательна: пусто — модель карточки провайдера на момент
	// запуска (плашка синхронна с «Моими моделями»).
	if body.Provider == "" {
		JSONError(w, "provider required", http.StatusBadRequest)
		return
	}
	if ps != nil && !knownProvider(ps, body.Provider) {
		JSONError(w, "unknown provider", http.StatusBadRequest)
		return
	}
	author := auth.ContextEmail(r.Context())
	var updatedAt string
	err := pool.QueryRow(r.Context(), `
		INSERT INTO analysis_presets (slot, provider, model, updated_by, updated_at)
		VALUES ($1, $2, $3, $4, NOW())
		ON CONFLICT (slot) DO UPDATE SET provider = EXCLUDED.provider, model = EXCLUDED.model,
			updated_by = EXCLUDED.updated_by, updated_at = NOW()
		RETURNING updated_at::text`, slot, body.Provider, body.Model, author).Scan(&updatedAt)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, AnalysisPreset{
		Slot: slot, Provider: body.Provider, Model: body.Model, UpdatedBy: author, UpdatedAt: updatedAt,
	})
}
