package api

import (
	"net/http"
	"regexp"
	"strings"

	"arcspace/backend/internal/ai"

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
	case "generate-tasks":
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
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
