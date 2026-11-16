package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/mldelivery"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ProjectItem struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	// Architect — имя архитектора с формы запуска анализа (author — email).
	Architect    string            `json:"architect,omitempty"`
	Title        string            `json:"title"`
	Requirements string            `json:"requirements"`
	Result       *AnalysisResponse `json:"result,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
	Archived     bool              `json:"archived"`
	Favorite     bool              `json:"favorite"`
	Summary      ProjectSummary    `json:"summary"`
}

// ProjectSummary — компактная, подтверждаемая сервером сводка для карточки
// списка: клиенту не нужно загружать полный проект, чтобы понять, что готово
// и есть ли незавершённая фоновая работа.
type ProjectSummary struct {
	PRDReady       bool   `json:"prdReady"`
	DiagramsReady  int    `json:"diagramsReady"`
	DiagramsTotal  int    `json:"diagramsTotal"`
	WBSReady       bool   `json:"wbsReady"`
	OpenRisks      int    `json:"openRisks"`
	BackgroundJob  string `json:"backgroundJob,omitempty"`
	BackgroundType string `json:"backgroundType,omitempty"`
	// MLDelivery — "" (в проекте нет DS-части), "unchecked" (документы не утверждены DS),
	// "stale" (перенесено из прошлой версии PRD, нужна повторная проверка), "estimate" (оценка DS-части не проверена),
	// "approved".
	MLDelivery string `json:"mlDelivery,omitempty"`
}

func mlDeliveryBadge(resultJSON []byte) string {
	var r struct {
		ML *mldelivery.State `json:"mlDelivery"`
	}
	if json.Unmarshal(resultJSON, &r) != nil || r.ML == nil || !r.ML.HasDS {
		return ""
	}
	switch {
	case r.ML.Stale:
		return "stale"
	case r.ML.DocsStatus == mldelivery.StatusApproved && r.ML.DSTasks != nil && r.ML.DSTasks.AppliedAt != nil && r.ML.EstimateReview == nil:
		return "estimate" // документы утверждены, но оценка DS-части не проверена
	case r.ML.DocsStatus == mldelivery.StatusApproved:
		return "approved"
	}
	return "unchecked"
}

func projectSummary(requirements string, resultJSON []byte, jobStatus, jobType string) ProjectSummary {
	s := ProjectSummary{PRDReady: strings.TrimSpace(requirements) != "", DiagramsTotal: 7, BackgroundJob: jobStatus, BackgroundType: jobType}
	s.MLDelivery = mlDeliveryBadge(resultJSON)
	var result AnalysisResponse
	if err := json.Unmarshal(resultJSON, &result); err != nil {
		return s
	}
	for _, diagram := range []*C4Diagram{result.C1Context, result.C2Containers, result.C3, result.Deploy, result.Sequence, result.ER, result.API} {
		if diagram != nil {
			s.DiagramsReady++
		}
	}
	s.WBSReady = len(result.WBSTasks) > 0 || len(result.WBSPhases) > 0
	for _, risk := range result.Risks {
		if risk.Status != "resolved" && risk.Status != "closed" {
			s.OpenRisks++
		}
	}
	for _, task := range result.WBSTasks {
		if task.NormRisk == NormRiskPending {
			s.OpenRisks++
		}
	}
	return s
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
// (code_drift.go); состояние ML Delivery (ml_delivery_flow.go).
var serverOwnedResultKeys = []string{"passport", "wbsReference", "codeModel", "modelProposal", "mlDelivery"}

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

		email := strings.ToLower(strings.TrimSpace(auth.ContextEmail(r.Context())))
		scope := r.URL.Query().Get("scope")
		where := "p.archived_at IS NULL"
		switch scope {
		case "", "all":
		case "mine":
			where += " AND p.author = $1"
		case "favorites":
			where += " AND f.project_id IS NOT NULL"
		case "archived":
			where = "p.archived_at IS NOT NULL"
		default:
			JSONError(w, "invalid project scope", http.StatusBadRequest)
			return
		}
		rows, err := pool.Query(ctx,
			`SELECT p.id, p.author, p.architect,
		        COALESCE(NULLIF(title, ''), LEFT(requirements, 60)) AS title,
		        LEFT(p.requirements, 100) AS requirements, p.created_at, p.updated_at,
		        p.archived_at IS NOT NULL, f.project_id IS NOT NULL, p.result,
		        COALESCE(active_job.status, ''), COALESCE(active_job.type, '')
			 FROM saved_projects p LEFT JOIN project_favorites f ON f.project_id=p.id AND f.email=$1
			 LEFT JOIN LATERAL (
				 SELECT status::text, type::text FROM analysis_jobs j
				 WHERE j.status IN ('queued', 'running')
				   AND (j.project_id = p.id OR j.payload->>'projectId' = p.id::text)
				 ORDER BY j.created_at DESC LIMIT 1
			 ) active_job ON true
			 WHERE `+where+` ORDER BY p.updated_at DESC`, email)
		if err != nil {
			slog.Error("list projects query", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		projects := make([]ProjectItem, 0)
		for rows.Next() {
			var p ProjectItem
			var resultJSON []byte
			var jobStatus, jobType string
			if err := rows.Scan(&p.ID, &p.Author, &p.Architect, &p.Title, &p.Requirements, &p.CreatedAt, &p.UpdatedAt, &p.Archived, &p.Favorite, &resultJSON, &jobStatus, &jobType); err != nil {
				slog.Error("scan project row", "error", err)
				continue
			}
			p.Summary = projectSummary(p.Requirements, resultJSON, jobStatus, jobType)
			projects = append(projects, p)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(projects)
	}
}

// SetProjectListFlagHandler меняет личное избранное или архив проекта.
func SetProjectListFlagHandler(pool *pgxpool.Pool, projectID, action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Value bool `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			JSONError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		switch action {
		case "favorite":
			email := strings.ToLower(strings.TrimSpace(auth.ContextEmail(r.Context())))
			if email == "" {
				JSONError(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if body.Value {
				_, err := pool.Exec(ctx, `INSERT INTO project_favorites (project_id,email) VALUES ($1,$2) ON CONFLICT DO NOTHING`, projectID, email)
				if err != nil {
					slog.Error("add project favorite", "error", err, "project_id", projectID)
					JSONError(w, "failed to update favorite", http.StatusInternalServerError)
					return
				}
			} else {
				_, err := pool.Exec(ctx, `DELETE FROM project_favorites WHERE project_id=$1 AND email=$2`, projectID, email)
				if err != nil {
					slog.Error("remove project favorite", "error", err, "project_id", projectID)
					JSONError(w, "failed to update favorite", http.StatusInternalServerError)
					return
				}
			}
		case "archive":
			email := strings.ToLower(strings.TrimSpace(auth.ContextEmail(r.Context())))
			if email == "" {
				JSONError(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			archivedAt := any(nil)
			if body.Value {
				archivedAt = time.Now().UTC()
			}
			// Архив влияет на видимость проекта для всей рабочей области, поэтому
			// менять его вправе только автор; администратор может восстановить
			// ошибочно архивированный проект. Условие в UPDATE не оставляет окна
			// между проверкой владельца и записью.
			result, err := pool.Exec(ctx,
				`UPDATE saved_projects SET archived_at=$1 WHERE id=$2 AND (author=$3 OR $4)`,
				archivedAt, projectID, email, auth.ContextRole(r.Context()) == auth.RoleAdmin)
			if err != nil {
				slog.Error("archive project", "error", err, "project_id", projectID)
				JSONError(w, "failed to update archive", http.StatusInternalServerError)
				return
			}
			if result.RowsAffected() == 0 {
				// Не раскрываем по ответу, существует ли чужой проект.
				JSONError(w, "project not found", http.StatusNotFound)
				return
			}
		default:
			JSONError(w, "not found", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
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
		// Авторство — серверная идентичность, а не поле из браузера. Старый
		// режим без аутентификации остаётся совместимым с существующими тестами.
		if email := strings.ToLower(strings.TrimSpace(auth.ContextEmail(r.Context()))); email != "" {
			req.Author = email
		}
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
				// Deploy-срезы являются проекциями ArchModel. Старые проекты были
				// сохранены до появления DeployViews, поэтому достраиваем их при
				// чтении, не подменяя сохранённую Runtime-схему или ручные правки.
				if result.Deploy != nil && result.ArchModel != nil {
					if fresh := renderModelTab(result.ArchModel, "deploy"); fresh != nil {
						result.Deploy.DeployViews = fresh.DeployViews
					}
				}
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

		// Автор проекта неизменяем: клиентское поле author нельзя использовать
		// для захвата права на архивирование чужого проекта.
		_, err = pool.Exec(ctx,
			`UPDATE saved_projects SET title=COALESCE(NULLIF($1, ''), title), requirements=$2, result=$3,
			        architect=COALESCE(NULLIF($5, ''), architect), updated_at=NOW() WHERE id=$4`,
			req.Title, req.Requirements, string(resultJSON), id, strings.TrimSpace(req.Architect))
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
