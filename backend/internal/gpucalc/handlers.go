package gpucalc

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	repo *Repo
}

func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{repo: NewRepo(pool)}
}

func RegisterRoutes(mux *http.ServeMux, cors func(string, http.HandlerFunc) http.HandlerFunc, origin string, h *Handler) {
	mux.HandleFunc("/api/gpu-calc/models", cors(origin, h.handleModels))
	mux.HandleFunc("/api/gpu-calc/models/", cors(origin, h.handleModelsByID))
	mux.HandleFunc("/api/gpu-calc/gpus", cors(origin, h.handleGPUs))
	mux.HandleFunc("/api/gpu-calc/gpus/", cors(origin, h.handleGPUsByID))
	mux.HandleFunc("/api/gpu-calc/calculate", cors(origin, h.handleCalculate))
	mux.HandleFunc("/api/gpu-calc/hf-import", cors(origin, h.handleHFImport))
}

func (h *Handler) handleModels(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		models, err := h.repo.ListModels(r.Context())
		if err != nil {
			writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, models)
	case http.MethodPost:
		var input ModelInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		m, err := h.repo.CreateModel(r.Context(), input)
		if err != nil {
			writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, m)
	default:
		writeError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) handleModelsByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/gpu-calc/models/")
	if id == "" {
		writeError(w, "id required", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodPut:
		var input ModelInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		m, err := h.repo.UpdateModel(r.Context(), id, input)
		if err != nil {
			writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, m)
	case http.MethodDelete:
		if err := h.repo.DeleteModel(r.Context(), id); err != nil {
			writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) handleGPUs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		gpus, err := h.repo.ListGPUs(r.Context())
		if err != nil {
			writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, gpus)
	case http.MethodPost:
		var input GpuInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		g, err := h.repo.CreateGPU(r.Context(), input)
		if err != nil {
			writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, g)
	default:
		writeError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) handleGPUsByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/gpu-calc/gpus/")
	if id == "" {
		writeError(w, "id required", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodPut:
		var input GpuInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		g, err := h.repo.UpdateGPU(r.Context(), id, input)
		if err != nil {
			writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, g)
	case http.MethodDelete:
		if err := h.repo.DeleteGPU(r.Context(), id); err != nil {
			writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) handleCalculate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req CalculateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	allModels, err := h.repo.ListModels(r.Context())
	if err != nil {
		writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	allGPUs, err := h.repo.ListGPUs(r.Context())
	if err != nil {
		writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var selectedModels []LLMModel
	if len(req.ModelIDs) > 0 {
		idSet := make(map[string]bool, len(req.ModelIDs))
		for _, id := range req.ModelIDs {
			idSet[id] = true
		}
		for _, m := range allModels {
			if idSet[m.ID] {
				selectedModels = append(selectedModels, m)
			}
		}
	} else {
		selectedModels = allModels
	}

	results := CalculateSizing(req, selectedModels, allGPUs)
	writeJSON(w, results)
}

func (h *Handler) handleHFImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	url := r.URL.Query().Get("url")
	if url == "" {
		writeError(w, "url parameter required", http.StatusBadRequest)
		return
	}

	result, err := ImportFromHF(url)
	if err != nil {
		writeError(w, err.Error(), http.StatusBadRequest)
		return
	}

	writeJSON(w, result)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
