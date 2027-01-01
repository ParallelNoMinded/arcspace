package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errProjectNotFound = errors.New("project not found")

// qualityNorms — каталог нормативов для меры Q; nil, если каталог недоступен
// (тогда законность оценок не проверяется, а не считается нарушенной).
func qualityNorms(ctx context.Context) normIndex {
	tasks := loadNormCatalogForGeneration(ctx, nil)
	if len(tasks) == 0 {
		return nil
	}
	return newNormIndex(tasks)
}

// loadQualityInput — артефакты проекта, его PRD и каталог нормативов.
func loadQualityInput(ctx context.Context, pool *pgxpool.Pool, projectID string, norms normIndex) (CheckInput, error) {
	var resultJSON []byte
	var prd string
	err := pool.QueryRow(ctx,
		`SELECT result, COALESCE(requirements, '') FROM saved_projects WHERE id=$1`, projectID).Scan(&resultJSON, &prd)
	if errors.Is(err, pgx.ErrNoRows) {
		return CheckInput{}, errProjectNotFound
	}
	if err != nil {
		return CheckInput{}, err
	}
	in := consistencyInputFromResult(resultJSON)
	in.PRD = prd
	in.Norms = norms
	return in, nil
}

type DriftReq struct {
	ProjectA string `json:"projectA,omitempty"`
	ProjectB string `json:"projectB,omitempty"`
	// RunA, RunB — прогоны из истории генераций (generation_runs) вместо проектов.
	RunA string `json:"runA,omitempty"`
	RunB string `json:"runB,omitempty"`
}

// DriftHandler — POST /api/drift {projectA, projectB}: дрейф между двумя
// генерациями (например, проект и его копия, перегенерированная на тех же
// вводных) и мера качества Q каждой.
func DriftHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req DriftReq
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
			JSONError(w, "invalid request", http.StatusBadRequest)
			return
		}
		if req.RunA != "" || req.RunB != "" {
			driftBetweenRuns(w, r, pool, strings.TrimSpace(req.RunA), strings.TrimSpace(req.RunB))
			return
		}
		req.ProjectA, req.ProjectB = strings.TrimSpace(req.ProjectA), strings.TrimSpace(req.ProjectB)
		if !isUUID(req.ProjectA) || !isUUID(req.ProjectB) {
			JSONError(w, "projectA and projectB must be project ids (UUID)", http.StatusBadRequest)
			return
		}
		if pool == nil {
			JSONError(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		norms := qualityNorms(r.Context())
		inputs := make([]CheckInput, 2)
		for i, id := range []string{req.ProjectA, req.ProjectB} {
			in, err := loadQualityInput(r.Context(), pool, id, norms)
			if errors.Is(err, errProjectNotFound) {
				JSONError(w, "project not found: "+id, http.StatusNotFound)
				return
			}
			if err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			inputs[i] = in
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"drift":    ComputeDrift(inputs[0], inputs[1]),
			"qualityA": CheckConsistency(inputs[0]).Quality,
			"qualityB": CheckConsistency(inputs[1]).Quality,
		})
	}
}

type generationRun struct {
	ID          string                `json:"id"`
	Kind        string                `json:"kind"`
	Fresh       bool                  `json:"fresh"`
	Fingerprint GenerationFingerprint `json:"fingerprint"`
	Quality     *QualityReport        `json:"quality,omitempty"`
	DriftPrev   *RunDriftSummary      `json:"driftPrev,omitempty"`
	CreatedAt   string                `json:"createdAt"`
	artifacts   []byte
}

const generationRunCols = `id, kind, fresh, fingerprint, COALESCE(quality, 'null'::jsonb), COALESCE(drift_prev, 'null'::jsonb), created_at::text`

func (run *generationRun) decode(fp, q, d []byte) {
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(fp, &run.Fingerprint)
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(q, &run.Quality)
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(d, &run.DriftPrev)
}

// driftBetweenRuns — дрейф между двумя прогонами истории и различия их вводных.
func driftBetweenRuns(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, a, b string) {
	if !isUUID(a) || !isUUID(b) {
		JSONError(w, "runA and runB must be run ids (UUID)", http.StatusBadRequest)
		return
	}
	if pool == nil {
		JSONError(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	runs := make([]generationRun, 2)
	for i, id := range []string{a, b} {
		var fp, q, d []byte
		run := &runs[i]
		err := pool.QueryRow(r.Context(), `SELECT `+generationRunCols+`, artifacts FROM generation_runs WHERE id=$1`, id).
			Scan(&run.ID, &run.Kind, &run.Fresh, &fp, &q, &d, &run.CreatedAt, &run.artifacts)
		if errors.Is(err, pgx.ErrNoRows) {
			JSONError(w, "run not found: "+id, http.StatusNotFound)
			return
		}
		if err != nil {
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		run.decode(fp, q, d)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"drift":         ComputeDrift(consistencyInputFromResult(runs[0].artifacts), consistencyInputFromResult(runs[1].artifacts)),
		"qualityA":      runs[0].Quality,
		"qualityB":      runs[1].Quality,
		"inputsChanged": runs[0].Fingerprint.diff(runs[1].Fingerprint),
	})
}

// GenerationRunsHandler — GET /api/generation-runs?projectId=…: история
// генераций проекта (новые сверху, до 100), без снимков артефактов.
func GenerationRunsHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		projectID := r.URL.Query().Get("projectId")
		if !isUUID(projectID) {
			JSONError(w, "projectId required", http.StatusBadRequest)
			return
		}
		runs := []generationRun{}
		if pool != nil {
			rows, err := pool.Query(r.Context(),
				`SELECT `+generationRunCols+` FROM generation_runs WHERE project_id=$1 ORDER BY created_at DESC LIMIT 100`, projectID)
			if err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			defer rows.Close()
			for rows.Next() {
				var run generationRun
				var fp, q, d []byte
				if rows.Scan(&run.ID, &run.Kind, &run.Fresh, &fp, &q, &d, &run.CreatedAt) != nil {
					continue
				}
				run.decode(fp, q, d)
				runs = append(runs, run)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"runs": runs})
	}
}
