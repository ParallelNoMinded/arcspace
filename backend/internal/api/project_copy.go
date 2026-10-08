package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"arcspace/backend/internal/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// integrationResultKeys — связи проекта с внешними системами. В копию не
// переносятся: иначе «В Долю» / «В GitLab» из копии обновляли бы проект
// оригинала в Доле и его репозиторий.
var integrationResultKeys = []string{"estimatorProjectId", "estimatorMapping", "gitlabProjectId", "gitlabProjectUrl"}

const maxProjectTitleRunes = 120

// copyTitle — название копии: «Копия — <название>», в пределах лимита.
func copyTitle(original string) string {
	base := strings.TrimSpace(original)
	if base == "" {
		base = "без названия"
	}
	title := "Копия — " + base
	if utf8.RuneCountInString(title) > maxProjectTitleRunes {
		title = string([]rune(title)[:maxProjectTitleRunes-1]) + "…"
	}
	return title
}

type copyProjectReq struct {
	Title string `json:"title,omitempty"`
}

type copyProjectResp struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// CopyProjectHandler — POST /api/projects/{id}/copy: независимая копия проекта
// (требования, анализ, схемы, WBS) одним запросом в БД. Автор копии — текущий
// пользователь, связи с Долей и GitLab не копируются.
func CopyProjectHandler(pool *pgxpool.Pool) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, r *http.Request, id string) {
		var req copyProjectReq
		if r.ContentLength > 0 {
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
				JSONError(w, "invalid request body", http.StatusBadRequest)
				return
			}
		}

		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		var srcTitle string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(title, '') FROM saved_projects WHERE id=$1`, id).Scan(&srcTitle); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				JSONError(w, "project not found", http.StatusNotFound)
				return
			}
			slog.Error("copy project: read", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = copyTitle(srcTitle)
		} else if utf8.RuneCountInString(title) > maxProjectTitleRunes {
			title = string([]rune(title)[:maxProjectTitleRunes])
		}

		var resp copyProjectResp
		err := pool.QueryRow(ctx,
			`INSERT INTO saved_projects (author, title, requirements, result)
			 SELECT COALESCE(NULLIF($2, ''), author), $3, requirements,
			        COALESCE(result, '{}'::jsonb) - $4::text[]
			 FROM saved_projects WHERE id = $1
			 RETURNING id, title`,
			id, auth.ContextEmail(r.Context()), title, integrationResultKeys,
		).Scan(&resp.ID, &resp.Title)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				JSONError(w, "project not found", http.StatusNotFound)
				return
			}
			slog.Error("copy project", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		slog.Info("project copied", "from", id, "to", resp.ID)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(resp)
	}
}
