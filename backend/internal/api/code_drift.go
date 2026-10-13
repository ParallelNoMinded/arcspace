package api

// Дрейф «дизайн ↔ код» (internal/codegraph). Модель кода приходит из внешних
// инструментов артефактами: C4 в Structurizr DSL (repowise export --format
// structurizr или любой другой экспортёр) и OpenAPI реализации. Адаптер —
// единственное место, где api знает о codegraph.
//
//   PUT /api/projects/{id}/code-model  — {structurizr?, openapi?, source?, commit?}
//   GET /api/projects/{id}/code-drift  — сверка с графом проекта

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"arcspace/backend/internal/archgraph"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/codegraph"

	"github.com/jackc/pgx/v5/pgxpool"
)

// storedCodeModel — result.codeModel проекта.
type storedCodeModel struct {
	Structurizr string    `json:"structurizr,omitempty"`
	OpenAPI     string    `json:"openapi,omitempty"`
	Source      string    `json:"source,omitempty"` // repowise | other tool
	Commit      string    `json:"commit,omitempty"`
	UploadedAt  time.Time `json:"uploadedAt"`
	UploadedBy  string    `json:"uploadedBy,omitempty"`
}

func (s storedCodeModel) code() (codegraph.Code, error) {
	var c codegraph.Code
	if strings.TrimSpace(s.Structurizr) != "" {
		m, err := codegraph.ParseStructurizr(s.Structurizr)
		if err != nil {
			return c, err
		}
		c.Model = m
	}
	if strings.TrimSpace(s.OpenAPI) != "" {
		ops, err := codegraph.Operations(s.OpenAPI)
		if err != nil {
			return c, err
		}
		c.Operations = ops
	}
	return c, nil
}

func loadCodeModel(ctx context.Context, pool *pgxpool.Pool, projectID string) (*storedCodeModel, error) {
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT result->'codeModel' FROM saved_projects WHERE id=$1`, projectID).Scan(&raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var s storedCodeModel
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// codeDriftFindings — находки «дизайн ↔ код»; нет модели кода — пусто.
func codeDriftFindings(ctx context.Context, pool *pgxpool.Pool, projectID string, g archgraph.Graph) []archgraph.Finding {
	s, err := loadCodeModel(ctx, pool, projectID)
	if err != nil || s == nil {
		return nil
	}
	code, err := s.code()
	if err != nil {
		return nil
	}
	return codegraph.Compare(g, code).Findings
}

type codeDriftResponse struct {
	codegraph.Report
	Source     string    `json:"source,omitempty"`
	Commit     string    `json:"commit,omitempty"`
	UploadedAt time.Time `json:"uploadedAt"`
	UploadedBy string    `json:"uploadedBy,omitempty"`
}

func (h *ProjectHandler) handleCodeModel(w http.ResponseWriter, r *http.Request, projectID string) {
	if r.Method != http.MethodPut {
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	var body storedCodeModel
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&body); err != nil {
		JSONError(w, "invalid json", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(body.Structurizr) == "" && strings.TrimSpace(body.OpenAPI) == "" {
		JSONError(w, "нужна модель кода (structurizr) или OpenAPI реализации", http.StatusBadRequest)
		return
	}
	if _, err := body.code(); err != nil {
		JSONError(w, err.Error(), http.StatusBadRequest)
		return
	}
	body.UploadedAt, body.UploadedBy = time.Now().UTC(), auth.ContextEmail(r.Context())
	if err := saveProjectResultKeys(ctx, h.Pool, projectID, map[string]any{"codeModel": body}); err != nil {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	snapshotProjectGraph(ctx, h.Pool, projectID, body.UploadedBy, "code model")
	h.writeCodeDrift(ctx, w, projectID)
}

func (h *ProjectHandler) handleCodeDrift(w http.ResponseWriter, r *http.Request, projectID string) {
	if r.Method != http.MethodGet {
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	h.writeCodeDrift(ctx, w, projectID)
}

func (h *ProjectHandler) writeCodeDrift(ctx context.Context, w http.ResponseWriter, projectID string) {
	s, err := loadCodeModel(ctx, h.Pool, projectID)
	if err != nil {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	if s == nil {
		JSONError(w, "модель кода ещё не загружена", http.StatusNotFound)
		return
	}
	g, err := loadProjectGraph(ctx, h.Pool, projectID)
	if err != nil {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	code, err := s.code()
	if err != nil {
		JSONError(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusOK, codeDriftResponse{Report: codegraph.Compare(g, code), Source: s.Source, Commit: s.Commit,
		UploadedAt: s.UploadedAt, UploadedBy: s.UploadedBy})
}
