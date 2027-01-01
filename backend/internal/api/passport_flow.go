package api

// Архитектурный паспорт PRD (internal/passport) в ArcSpace: фоновая задача
// извлечения, HTTP API решений архитектора и ограничения для промптов.
// Сам паспорт хранится в saved_projects.result.passport.
//
//   GET  /api/projects/{id}/passport                    — паспорт (404 — ещё не построен)
//   POST /api/projects/{id}/passport/extract            — построить заново {provider, model} → 202 jobId
//   PUT  /api/projects/{id}/passport/facts/{factId}     — {status: locked|rejected|proposed, value}
//   POST /api/projects/{id}/passport/gaps/{gapId}/decide — {alternative, rationale}
//   POST /api/projects/{id}/passport/gaps/{gapId}/reopen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/passport"

	"github.com/jackc/pgx/v5/pgxpool"
)

// passportRuns — прогонов модели для консенсуса альтернатив.
func passportRuns() int {
	if n, err := strconv.Atoi(os.Getenv("PASSPORT_RUNS")); err == nil && n > 0 && n <= 5 {
		return n
	}
	return 3
}

// passportLLM — адаптер роутера моделей ArcSpace к интерфейсу passport.LLM.
type passportLLM struct {
	queue  *ai.RequestQueue
	router *ai.Router
}

func (l passportLLM) Complete(ctx context.Context, purpose, prompt string, fresh bool) (string, error) {
	if fresh {
		ctx = WithFreshGeneration(ctx)
	}
	return callArchModelAI(ctx, l.queue, l.router, prompt, purpose)
}

func loadPassport(ctx context.Context, pool mlDB, projectID string) (*passport.Passport, string, error) {
	var prd string
	var raw []byte
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(requirements, ''), COALESCE(result->'passport', 'null'::jsonb) FROM saved_projects WHERE id=$1`, projectID).
		Scan(&prd, &raw); err != nil {
		return nil, "", err
	}
	if string(raw) == "null" {
		return nil, prd, nil
	}
	var p passport.Passport
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, prd, fmt.Errorf("passport decode: %w", err)
	}
	return &p, prd, nil
}

func savePassport(ctx context.Context, pool mlDB, projectID string, p *passport.Passport) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	tag, err := pool.Exec(ctx, `UPDATE saved_projects SET result=COALESCE(result,'{}'::jsonb)||jsonb_build_object('passport',$2::jsonb),updated_at=NOW() WHERE id=$1`, projectID, string(b))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("project %s not found", projectID)
	}
	return nil
}

// projectConstraints — зафиксированные факты и решения паспорта для промптов
// генерации; пусто — паспорта нет или в нём ничего не зафиксировано.
func projectConstraints(ctx context.Context, pool *pgxpool.Pool, projectID string) string {
	if pool == nil || projectID == "" {
		return ""
	}
	p, _, err := loadPassport(ctx, pool, projectID)
	if err != nil || p == nil {
		return ""
	}
	return p.Constraints()
}

// withPassportConstraints — ограничения паспорта перед требованиями промпта.
func withPassportConstraints(ctx context.Context, pool *pgxpool.Pool, projectID, requirements string) string {
	if c := projectConstraints(ctx, pool, projectID); c != "" {
		return c + "\n" + requirements
	}
	return requirements
}

type passportJobReq struct {
	ProjectID string `json:"projectId"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
}

func (s *JobProcessorSet) passportProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	ctx = ai.WithSessionID(ctx, job.ID)
	var req passportJobReq
	if err := json.Unmarshal(job.Payload, &req); err != nil {
		return nil, "", err
	}
	old, prd, err := loadPassport(ctx, s.Pool, req.ProjectID)
	if err != nil {
		return nil, "", fmt.Errorf("project: %w", err)
	}
	if strings.TrimSpace(withoutFeedback(prd)) == "" {
		return nil, "", fmt.Errorf("у проекта нет PRD")
	}
	runs := passportRuns()
	emit("progress", map[string]any{"status": "extracting", "runs": runs})
	router := s.jobRouterWithModel(ctx, job.Author, req.Provider, req.Model)
	p, err := passport.Extract(ctx, passportLLM{queue: s.Queue, router: router}, withoutFeedback(prd), runs)
	if err != nil {
		return nil, "", err
	}
	if old != nil {
		p = passport.Carry(*old, p)
	}
	if err := savePassport(ctx, s.Pool, req.ProjectID, &p); err != nil {
		return nil, "", err
	}
	snapshotProjectGraph(ctx, s.Pool, req.ProjectID, job.Author, "passport")
	emit("done", map[string]any{"facts": len(p.Facts), "gaps": len(p.Gaps)})
	out, err := json.Marshal(p)
	return out, req.ProjectID, err
}

func (h *ProjectHandler) handlePassport(w http.ResponseWriter, r *http.Request, projectID string, parts []string) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	rest := []string{}
	if len(parts) >= 3 {
		rest = strings.Split(strings.Trim(parts[2], "/"), "/")
	}
	user := auth.ContextEmail(r.Context())

	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		p, _, err := loadPassport(ctx, h.Pool, projectID)
		if err != nil {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		if p == nil {
			JSONError(w, "паспорт ещё не построен", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, p)

	case len(rest) == 1 && rest[0] == "extract" && r.Method == http.MethodPost:
		var body passportJobReq
		// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body)
		body.ProjectID = projectID
		payload, _ := json.Marshal(body)
		job, err := h.JobManager.Enqueue(r.Context(), jobs.JobPassport, user, "", payload)
		if err != nil {
			slog.Error("enqueue passport", "project", projectID, "error", err)
			JSONError(w, "failed to create job", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"jobId": job.ID, "position": job.Position, "status": job.Status})

	case len(rest) == 2 && rest[0] == "facts" && r.Method == http.MethodPut:
		var body struct {
			Status string `json:"status"`
			Value  string `json:"value"`
		}
		// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
		h.mutatePassport(ctx, w, projectID, func(p *passport.Passport) error { return p.SetFact(rest[1], body.Status, body.Value) })

	case len(rest) == 3 && rest[0] == "gaps" && rest[2] == "decide" && r.Method == http.MethodPost:
		var body struct {
			Alternative string `json:"alternative"`
			Rationale   string `json:"rationale"`
		}
		// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body)
		h.mutatePassport(ctx, w, projectID, func(p *passport.Passport) error {
			_, err := p.Decide(rest[1], body.Alternative, body.Rationale, user, time.Now())
			return err
		})

	case len(rest) == 3 && rest[0] == "gaps" && rest[2] == "reopen" && r.Method == http.MethodPost:
		h.mutatePassport(ctx, w, projectID, func(p *passport.Passport) error { return p.Reopen(rest[1]) })

	// Решение из находки дрейфа: принять элемент, закрыть меру, снять находку.
	// Паспорта может ещё не быть — решение архитектора от этого не зависит.
	case len(rest) == 1 && rest[0] == "decisions" && r.Method == http.MethodPost:
		var body struct {
			Title     string   `json:"title"`
			Choice    string   `json:"choice"`
			Dim       string   `json:"dim"`
			Rationale string   `json:"rationale"`
			Nodes     []string `json:"nodes"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&body); err != nil {
			JSONError(w, "invalid json", http.StatusBadRequest)
			return
		}
		h.mutatePassportOrNew(ctx, w, projectID, func(p *passport.Passport) error {
			_, err := p.Record(passport.Decision{Title: body.Title, Choice: body.Choice, Dim: body.Dim,
				Rationale: body.Rationale, Nodes: body.Nodes}, user, time.Now())
			return err
		})

	case len(rest) == 3 && rest[0] == "decisions" && rest[2] == "revoke" && r.Method == http.MethodPost:
		h.mutatePassport(ctx, w, projectID, func(p *passport.Passport) error { return p.Revoke(rest[1]) })

	default:
		JSONError(w, "not found", http.StatusNotFound)
	}
}

// mutatePassport — прочитать, изменить, сохранить, снять ревизию графа.
func (h *ProjectHandler) mutatePassport(ctx context.Context, w http.ResponseWriter, projectID string, fn func(*passport.Passport) error) {
	h.mutatePassportWith(ctx, w, projectID, false, fn)
}

// mutatePassportOrNew — то же, но без паспорта начинает пустой.
func (h *ProjectHandler) mutatePassportOrNew(ctx context.Context, w http.ResponseWriter, projectID string, fn func(*passport.Passport) error) {
	h.mutatePassportWith(ctx, w, projectID, true, fn)
}

func (h *ProjectHandler) mutatePassportWith(ctx context.Context, w http.ResponseWriter, projectID string, orNew bool, fn func(*passport.Passport) error) {
	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(ctx)
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM saved_projects WHERE id=$1 FOR UPDATE`, projectID).Scan(&locked); err != nil {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	p, _, err := loadPassport(ctx, tx, projectID)
	if err != nil {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	if p == nil && orNew {
		p = &passport.Passport{Version: 1, Facts: []passport.Fact{}, Gaps: []passport.Gap{}, CreatedAt: time.Now().UTC()}
	}
	if p == nil {
		JSONError(w, "паспорт ещё не построен", http.StatusNotFound)
		return
	}
	if err := fn(p); err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, passport.ErrUnknownGap) || errors.Is(err, passport.ErrUnknownFact) || errors.Is(err, passport.ErrUnknownDecision) {
			code = http.StatusNotFound
		}
		JSONError(w, err.Error(), code)
		return
	}
	if err := savePassport(ctx, tx, projectID, p); err != nil {
		slog.Error("save passport", "project", projectID, "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	snapshotProjectGraph(ctx, h.Pool, projectID, "", "passport decision")
	writeJSON(w, http.StatusOK, p)
}
