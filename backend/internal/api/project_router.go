package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/jobs"

	"github.com/jackc/pgx/v5/pgxpool"
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isUUID(s string) bool {
	return uuidRe.MatchString(s)
}

type ProjectHandler struct {
	Pool             *pgxpool.Pool
	Router           *ai.Router
	Queue            *ai.RequestQueue
	JobManager       *jobs.Manager
	EstimatorBaseURL string
	EstimatorAPIKey  string
	GitLabURL        string
	GitLabToken      string
}

func (h *ProjectHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	original := r.URL.Path

	// /api/projects (exact) — list or save
	if original == "/api/projects" || original == "/api/projects/" {
		if r.Method == http.MethodPost {
			SaveProjectHandler(h.Pool)(w, r)
			return
		}
		if r.Method == http.MethodGet {
			ListProjectsHandler(h.Pool)(w, r)
			return
		}
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := strings.TrimPrefix(original, "/api/projects/")

	parts := strings.SplitN(path, "/", 3)
	if len(parts) < 1 || parts[0] == "" {
		JSONError(w, "invalid path", http.StatusBadRequest)
		return
	}
	projectID := parts[0]
	if !isUUID(projectID) {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}

	if len(parts) >= 2 && parts[1] == "wbs-flat" {
		h.handleWBSFlat(w, r, projectID, parts)
		return
	}

	if len(parts) >= 2 && parts[1] == "passport" {
		h.handlePassport(w, r, projectID, parts)
		return
	}

	if len(parts) >= 2 && parts[1] == "ml-delivery" {
		h.handleMLDelivery(w, r, projectID, parts)
		return
	}

	if len(parts) >= 2 && parts[1] == "views" {
		h.handleViews(w, r, projectID, parts)
		return
	}

	if len(parts) >= 2 && parts[1] == "model-proposal" {
		h.handleModelProposal(w, r, projectID, parts)
		return
	}
	if len(parts) == 2 && parts[1] == "staleness" {
		h.handleStaleness(w, r, projectID)
		return
	}
	if len(parts) == 2 && parts[1] == "dataflow" {
		h.handleDataflow(w, r, projectID)
		return
	}
	if len(parts) == 2 && parts[1] == "export.html" {
		h.handleExportHTML(w, r, projectID)
		return
	}
	if len(parts) == 2 && parts[1] == "spec.md" {
		h.handleSpec(w, r, projectID)
		return
	}
	if len(parts) == 2 && parts[1] == "agent-guides" {
		h.handleAgentGuides(w, r, projectID)
		return
	}
	if len(parts) == 3 && parts[1] == "lld" {
		h.handleLLD(w, r, projectID, parts[2])
		return
	}
	if len(parts) == 3 && parts[1] == "mermaid" {
		h.handleTabMermaid(w, r, projectID, parts[2])
		return
	}
	if len(parts) == 3 && parts[1] == "alttext" {
		h.handleTabAltText(w, r, projectID, parts[2])
		return
	}
	if len(parts) == 2 && parts[1] == "code-model" {
		h.handleCodeModel(w, r, projectID)
		return
	}
	if len(parts) == 2 && parts[1] == "code-drift" {
		h.handleCodeDrift(w, r, projectID)
		return
	}
	if len(parts) >= 2 && parts[1] == "wbs-plan" {
		h.handleWBSPlan(w, r, projectID, parts)
		return
	}
	if len(parts) >= 2 && parts[1] == "graph" {
		h.handleGraph(w, r, projectID, parts)
		return
	}
	if len(parts) >= 2 && parts[1] == "docs-integration" {
		action := ""
		if len(parts) >= 3 {
			action = parts[2]
		}
		h.handleDocsIntegration(w, r, projectID, action)
		return
	}

	if len(parts) == 2 && parts[1] == "copy" {
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		CopyProjectHandler(h.Pool)(w, r, projectID)
		return
	}
	if len(parts) == 2 && (parts[1] == "favorite" || parts[1] == "archive") {
		SetProjectListFlagHandler(h.Pool, projectID, parts[1])(w, r)
		return
	}

	if len(parts) > 1 {
		JSONError(w, "invalid path", http.StatusBadRequest)
		return
	}

	h.handleProjectCRUD(w, r, projectID)
}

func (h *ProjectHandler) handleWBSFlat(w http.ResponseWriter, r *http.Request, projectID string, parts []string) {
	action := ""
	if len(parts) >= 3 {
		action = parts[2]
	}

	switch action {
	case "", "default":
		switch r.Method {
		case http.MethodGet:
			GetWBSFlat(w, r, h.Pool, projectID)
		case http.MethodPut:
			if WBSReadOnlyFromEnv() {
				JSONError(w, "WBS только для просмотра: правки вносятся в Доле", http.StatusForbidden)
				return
			}
			PutWBSFlat(w, r, h.Pool, projectID)
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	case "sync-from-analysis":
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		SyncWBSFromAnalysis(w, r, h.Pool, projectID)
	case "push-to-estimator":
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		PushWBSToEstimator(w, r, h.Pool, projectID, h.EstimatorBaseURL, h.EstimatorAPIKey)
	case "export-to-gitlab":
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		ExportToGitLab(w, r, h.Pool, projectID, h.GitLabURL, h.GitLabToken)
	case "hermes-job":
		// Идущая генерация WBS Hermes — чтобы вкладка WBS подключилась к ней.
		if r.Method != http.MethodGet {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"jobId": activeHermesWBSJob(r.Context(), h.Pool, projectID)})
	case "generate-hermes":
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h.enqueueHermesWBS(w, r, projectID)
	case "generate-tasks":
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if h.JobManager != nil {
			// Постановка в очередь AI-заданий.
			h.enqueueGenerateTasks(w, r, projectID)
			return
		}
		GenerateTasks(w, r, h.Pool, projectID, h.Queue, h.Router)
	default:
		JSONError(w, "invalid wbs-flat path", http.StatusBadRequest)
	}
}

func (h *ProjectHandler) handleProjectCRUD(w http.ResponseWriter, r *http.Request, projectID string) {
	switch r.Method {
	case http.MethodGet:
		GetProjectHandler(h.Pool)(w, r)
	case http.MethodPut:
		UpdateProjectHandler(h.Pool)(w, r)
	case http.MethodDelete:
		DeleteProjectHandler(h.Pool)(w, r)
	default:
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// enqueueGenerateTasks ставит генерацию задач WBS в очередь и возвращает 202.
func (h *ProjectHandler) enqueueGenerateTasks(w http.ResponseWriter, r *http.Request, projectID string) {
	var body struct {
		Track string `json:"track"`
		Fresh bool   `json:"fresh,omitempty"`
		// Scope — точечная перегенерация: только выбранные эпики, истории, задачи.
		Scope TaskScope `json:"scope"`
		// Provider/Model — модель из окна выбора (пусто — модель по умолчанию).
		Provider string `json:"provider,omitempty"`
		Model    string `json:"model,omitempty"`
	}
	// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body)
	payload, _ := json.Marshal(map[string]any{"projectId": projectID, "track": normalizeTrack(body.Track), "fresh": body.Fresh, "scope": body.Scope,
		"provider": strings.TrimSpace(body.Provider), "model": strings.TrimSpace(body.Model)})
	author := auth.ContextEmail(r.Context())
	job, err := h.JobManager.Enqueue(r.Context(), jobs.JobWBSTasks, author, "", payload)
	if err != nil {
		slog.Error("enqueue generate-tasks", "project", projectID, "error", err)
		JSONError(w, "failed to create job", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"jobId":    job.ID,
		"position": job.Position,
		"status":   job.Status,
	})
}

// enqueueHermesWBS ставит генерацию WBS агентом Hermes в очередь (ADR-030).
func (h *ProjectHandler) enqueueHermesWBS(w http.ResponseWriter, r *http.Request, projectID string) {
	if h.JobManager == nil {
		JSONError(w, "очередь задач недоступна", http.StatusServiceUnavailable)
		return
	}
	if !HermesConfigFromEnv().Enabled() {
		JSONError(w, "Hermes не настроен на сервере", http.StatusServiceUnavailable)
		return
	}
	// Только личный рантайм пользователя (ADR-045).
	if _, _, err := runtimeTarget(r.Context(), h.Pool, auth.ContextEmail(r.Context())); err != nil {
		writeRuntimeRequired(w, err)
		return
	}
	job, _, err := enqueueHermesWBSJob(r.Context(), h.JobManager, h.Pool, projectID, auth.ContextEmail(r.Context()), "")
	if err != nil {
		slog.Error("enqueue hermes wbs", "project", projectID, "error", err)
		JSONError(w, "failed to create job", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]interface{}{"jobId": job.ID, "position": job.Position, "status": job.Status})
}

// WBSConfigHandler — GET /api/wbs/config: режим WBS для интерфейса.
func WBSConfigHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"generator":        "builtin",
			"readOnly":         WBSReadOnlyFromEnv(),
			"hermesConfigured": HermesConfigFromEnv().Enabled(),
		})
	}
}
