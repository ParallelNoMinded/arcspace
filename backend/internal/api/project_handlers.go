package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ProjectItem struct {
	ID           string            `json:"id"`
	Author       string            `json:"author"`
	// Architect — имя архитектора с формы запуска анализа (author — email).
	Architect    string            `json:"architect,omitempty"`
	Title        string            `json:"title"`
	Requirements string            `json:"requirements"`
	Result       *AnalysisResponse `json:"result,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

type SaveProjectReq struct {
	Author       string          `json:"author"`
	Architect    string          `json:"architect,omitempty"`
	Title        string          `json:"title"`
	Requirements string          `json:"requirements"`
	Result       json.RawMessage `json:"result,omitempty"`
}

// mergeResultJSON overlays incoming result fields on top of existing stored
// result JSON (top-level merge), so partial saves never wipe untouched parts
// (WBS, C4 diagrams, etc.).
func mergeResultJSON(existing []byte, incoming json.RawMessage) ([]byte, error) {
	if len(incoming) == 0 || string(incoming) == "null" {
		return existing, nil
	}
	base := make(map[string]json.RawMessage)
	if len(existing) > 0 && string(existing) != "null" {
		if err := json.Unmarshal(existing, &base); err != nil {
			return nil, err
		}
	}
	var patch map[string]json.RawMessage
	if err := json.Unmarshal(incoming, &patch); err != nil {
		return nil, err
	}
	for k, v := range patch {
		base[k] = v
	}
	return json.Marshal(base)
}

// wbsResultKeys — части result, которыми владеет редактор WBS (PUT wbs-flat,
// generate-tasks). Общий PUT проекта их не перезаписывает: клиент шлёт сюда
// снимок WBS из состояния анализа, который устаревает после правок/генерации
// задач в редакторе (или пуст после перегенерации архитектуры), и затирал бы
// сгенерированную WBS.
var wbsResultKeys = []string{"wbsPhases", "wbsEpics", "wbsStories", "wbsTasks", "wbsRisks"}

// serverOwnedResultKeys — ключи result, которые меняет только своё API:
// паспорт PRD (passport_flow.go) — копия из браузера могла устареть и
// затёрла бы решения архитектора; эталонный WBS (wbs_plan.go); модель кода
// (code_drift.go).
var serverOwnedResultKeys = []string{"passport", "wbsReference", "codeModel", "modelProposal"}

// withoutWBSKeys убирает из входящего патча result ключи WBS.
func withoutWBSKeys(incoming json.RawMessage) (json.RawMessage, error) {
	if len(incoming) == 0 || string(incoming) == "null" {
		return incoming, nil
	}
	var patch map[string]json.RawMessage
	if err := json.Unmarshal(incoming, &patch); err != nil {
		return nil, err
	}
	for _, k := range append(append([]string{}, wbsResultKeys...), serverOwnedResultKeys...) {
		delete(patch, k)
	}
	return json.Marshal(patch)
}

func ListProjectsHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		rows, err := pool.Query(ctx,
			`SELECT id, author, architect,
			        COALESCE(NULLIF(title, ''), LEFT(requirements, 60)) AS title,
			        LEFT(requirements, 100) AS requirements, created_at, updated_at
			 FROM saved_projects ORDER BY updated_at DESC`)
		if err != nil {
			slog.Error("list projects query", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		projects := make([]ProjectItem, 0)
		for rows.Next() {
			var p ProjectItem
			if err := rows.Scan(&p.ID, &p.Author, &p.Architect, &p.Title, &p.Requirements, &p.CreatedAt, &p.UpdatedAt); err != nil {
				slog.Error("scan project row", "error", err)
				continue
			}
			projects = append(projects, p)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(projects)
	}
}

func SaveProjectHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req SaveProjectReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			JSONError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		req.Author = strings.TrimSpace(req.Author)
		req.Architect = strings.TrimSpace(req.Architect)
		req.Title = strings.TrimSpace(req.Title)
		req.Requirements = strings.TrimSpace(req.Requirements)
		if req.Requirements == "" {
			JSONError(w, "requirements required", http.StatusBadRequest)
			return
		}

		resultJSON, err := json.Marshal(req.Result)
		if err != nil {
			JSONError(w, "failed to serialize result", http.StatusInternalServerError)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		var id string
		err = pool.QueryRow(ctx,
			`INSERT INTO saved_projects (author, architect, title, requirements, result) VALUES ($1, $2, $3, $4, $5)
			 RETURNING id`, req.Author, req.Architect, req.Title, req.Requirements, string(resultJSON)).Scan(&id)
		if err != nil {
			slog.Error("save project", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"id": id})
	}
}

func GetProjectHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		id := strings.TrimPrefix(r.URL.Path, "/api/projects/")
		if id == "" || strings.Contains(id, "/") {
			JSONError(w, "invalid project id", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		var p ProjectItem
		var resultJSON []byte
		err := pool.QueryRow(ctx,
			`SELECT id, author, architect, COALESCE(NULLIF(title, ''), LEFT(requirements, 60)) AS title, requirements, result, created_at, updated_at
			 FROM saved_projects WHERE id=$1`, id).Scan(&p.ID, &p.Author, &p.Architect, &p.Title, &p.Requirements, &resultJSON, &p.CreatedAt, &p.UpdatedAt)
		if err == pgx.ErrNoRows {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		if err != nil {
			slog.Error("get project", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}

		if len(resultJSON) > 0 {
			var result AnalysisResponse
			if err := json.Unmarshal(resultJSON, &result); err == nil {
				p.Result = &result
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(p)
	}
}

func UpdateProjectHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		id := strings.TrimPrefix(r.URL.Path, "/api/projects/")
		if id == "" || strings.Contains(id, "/") {
			JSONError(w, "invalid project id", http.StatusBadRequest)
			return
		}

		var req SaveProjectReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			JSONError(w, "invalid request body", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		var existingResultJSON []byte
		err := pool.QueryRow(ctx,
			`SELECT result FROM saved_projects WHERE id=$1`, id).Scan(&existingResultJSON)
		if err == pgx.ErrNoRows {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		if err != nil {
			slog.Error("get project result", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}

		patch, err := withoutWBSKeys(req.Result)
		if err != nil {
			JSONError(w, "invalid result", http.StatusBadRequest)
			return
		}
		resultJSON, err := mergeResultJSON(existingResultJSON, patch)
		if err != nil {
			slog.Error("merge result", "error", err)
			JSONError(w, "failed to serialize result", http.StatusInternalServerError)
			return
		}

		_, err = pool.Exec(ctx,
			`UPDATE saved_projects SET author=COALESCE(NULLIF($1, ''), author), title=COALESCE(NULLIF($2, ''), title), requirements=$3, result=$4,
			        architect=COALESCE(NULLIF($6, ''), architect), updated_at=NOW() WHERE id=$5`,
			req.Author, req.Title, req.Requirements, string(resultJSON), id, strings.TrimSpace(req.Architect))
		if err != nil {
			slog.Error("update project", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}
}

func DeleteProjectHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		id := strings.TrimPrefix(r.URL.Path, "/api/projects/")
		if id == "" || strings.Contains(id, "/") {
			JSONError(w, "invalid project id", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		_, err := pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id)
		if err != nil {
			slog.Error("delete project", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		// История генераций (снимки артефактов) удаляется вместе с проектом (ADR-042).
		if _, err := pool.Exec(ctx, `DELETE FROM generation_runs WHERE project_id=$1`, id); err != nil {
			slog.Warn("delete project generation runs", "project", id, "error", err)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}
}
