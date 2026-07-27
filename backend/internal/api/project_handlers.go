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
	ID           string    `json:"id"`
	Author       string    `json:"author"`
	Requirements string    `json:"requirements"`
	Result       *AnalysisResponse `json:"result,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type SaveProjectReq struct {
	Author       string            `json:"author"`
	Requirements string            `json:"requirements"`
	Result       *AnalysisResponse `json:"result,omitempty"`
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
			`SELECT id, author, LEFT(requirements, 100) AS requirements, created_at, updated_at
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
			if err := rows.Scan(&p.ID, &p.Author, &p.Requirements, &p.CreatedAt, &p.UpdatedAt); err != nil {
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
			`INSERT INTO saved_projects (author, requirements, result) VALUES ($1, $2, $3)
			 RETURNING id`, req.Author, req.Requirements, string(resultJSON)).Scan(&id)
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
			`SELECT id, author, requirements, result, created_at, updated_at
			 FROM saved_projects WHERE id=$1`, id).Scan(&p.ID, &p.Author, &p.Requirements, &resultJSON, &p.CreatedAt, &p.UpdatedAt)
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

		resultJSON, err := json.Marshal(req.Result)
		if err != nil {
			JSONError(w, "failed to serialize result", http.StatusInternalServerError)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		_, err = pool.Exec(ctx,
			`UPDATE saved_projects SET author=$1, requirements=$2, result=$3, updated_at=NOW() WHERE id=$4`,
			req.Author, req.Requirements, string(resultJSON), id)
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

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}
}

func autoSaveProject(ctx context.Context, pool *pgxpool.Pool, projectID, author, requirements string, result *AnalysisResponse) {
	if pool == nil || result == nil || requirements == "" {
		return
	}

	resultJSON, err := json.Marshal(result)
	if err != nil {
		slog.Error("auto-save marshal", "error", err)
		return
	}

	if projectID != "" {
		_, err = pool.Exec(ctx,
			`UPDATE saved_projects SET result=$1, updated_at=NOW() WHERE id=$2`,
			string(resultJSON), projectID)
		if err != nil {
			slog.Error("auto-save update", "error", err)
		}
	} else {
		var id string
		err = pool.QueryRow(ctx,
			`INSERT INTO saved_projects (author, requirements, result) VALUES ($1, $2, $3) RETURNING id`,
			author, requirements, string(resultJSON)).Scan(&id)
		if err != nil {
			slog.Error("auto-save insert", "error", err)
		}
	}
}
