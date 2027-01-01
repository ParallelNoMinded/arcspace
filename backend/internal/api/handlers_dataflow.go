package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"arcspace/backend/internal/archmodel"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DataflowResp — потоки данных проекта через границы доверия и трассировки
// сценариев. Обе части детерминированы: считаются из модели, не от LLM.
type DataflowResp struct {
	ProjectID string                   `json:"projectId"`
	Puml      string                   `json:"puml"`
	Mermaid   string                   `json:"mermaid"`
	AltText   string                   `json:"altText"`
	Zones     []archmodel.DataflowZone `json:"zones"`
	Flows     []archmodel.DataflowFlow `json:"flows"`
	Traces    []archmodel.Trace        `json:"traces"`
	// HasModel — false, если модель ещё не построена: тогда пусто, а не ошибка.
	HasModel bool `json:"hasModel"`
}

// handleExportHTML — GET /api/projects/{id}/export.html: standalone HTML-вьюер
// схем проекта (одна страница, без внешних ресурсов).
func (h *ProjectHandler) handleExportHTML(w http.ResponseWriter, r *http.Request, projectID string) {
	if r.Method != http.MethodGet {
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	m, err := loadProjectArchModel(r.Context(), h.Pool, projectID)
	if err != nil {
		if errors.Is(err, errProjectNotFound) {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		slog.Warn("export html: load model", "project", projectID, "error", err)
		JSONError(w, "failed to load project", http.StatusInternalServerError)
		return
	}
	if m == nil {
		JSONError(w, "модель архитектуры не построена", http.StatusNotFound)
		return
	}
	page := archmodel.BuildHTMLExport(m).RenderHTML()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="architecture-`+projectID+`.html"`)
	// осознанно игнорируем: запись ответа клиенту — ошибку вернуть некуда.
	_, _ = w.Write([]byte(page))
}

// handleDataflow — GET /api/projects/{id}/dataflow: dataflow и трассировки
// сценариев, посчитанные из модели архитектуры проекта.
func (h *ProjectHandler) handleDataflow(w http.ResponseWriter, r *http.Request, projectID string) {
	if r.Method != http.MethodGet {
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	m, err := loadProjectArchModel(r.Context(), h.Pool, projectID)
	if err != nil {
		if errors.Is(err, errProjectNotFound) {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		slog.Warn("dataflow: load model", "project", projectID, "error", err)
		JSONError(w, "failed to load project", http.StatusInternalServerError)
		return
	}
	resp := DataflowResp{ProjectID: projectID}
	if m != nil {
		df := m.BuildDataflow()
		resp.HasModel = true
		resp.Puml = m.RenderDataflow()
		resp.Mermaid = m.RenderDataflowMermaid()
		resp.AltText = m.DataflowAltText()
		resp.Zones, resp.Flows = df.Zones, df.Flows
		resp.Traces = m.TraceAll()
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// loadProjectArchModel — модель архитектуры проекта из result.archModel.
// nil без ошибки — модель ещё не построена.
func loadProjectArchModel(ctx context.Context, pool *pgxpool.Pool, projectID string) (*archmodel.Model, error) {
	var resultJSON []byte
	err := pool.QueryRow(ctx, `SELECT result FROM saved_projects WHERE id=$1`, projectID).Scan(&resultJSON)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errProjectNotFound
	}
	if err != nil {
		return nil, err
	}
	var res struct {
		ArchModel *archmodel.Model `json:"archModel"`
	}
	if err := json.Unmarshal(resultJSON, &res); err != nil {
		return nil, nil // битый result — модели нет, не 500
	}
	return res.ArchModel, nil
}
