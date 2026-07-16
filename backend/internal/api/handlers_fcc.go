package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"arcspace/backend/internal/mcp"
)

func SkillsHandler(store *mcp.SkillStore, host *mcp.MCPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			type skillOut struct {
				Name    string     `json:"name"`
				Enabled bool       `json:"enabled"`
				Tools   []mcp.Tool `json:"tools"`
			}
			out := make([]skillOut, 0)
			for _, s := range store.Skills {
				out = append(out, skillOut{Name: s.Name, Enabled: s.Enabled, Tools: s.Tools})
			}
			json.NewEncoder(w).Encode(out)
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func ProvidersHandler(ps *mcp.ProviderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			json.NewEncoder(w).Encode(ps.ListSafe())
		case http.MethodPost:
			var input mcp.ProviderInput
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				JSONError(w, "invalid provider", http.StatusBadRequest)
				return
			}
			p := mcp.AIProvider{
				Name:    input.Name,
				BaseURL: input.BaseURL,
				Model:   input.Model,
				APIKey:  input.APIKey,
				Enabled: input.Enabled,
			}
			if err := ps.Add(p); err != nil {
				JSONError(w, err.Error(), http.StatusConflict)
				return
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(mcp.ToSafe(p))
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func ProvidersItemHandler(ps *mcp.ProviderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		name := strings.TrimPrefix(r.URL.Path, "/api/fcc/providers/")
		if name == "" {
			JSONError(w, "provider name required", http.StatusBadRequest)
			return
		}
		switch r.Method {
		case http.MethodPatch:
			var update struct {
				Enabled *bool `json:"enabled"`
			}
			if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
				JSONError(w, "invalid body", http.StatusBadRequest)
				return
			}
			existing := ps.Get(name)
			if existing == nil {
				JSONError(w, "provider not found", http.StatusNotFound)
				return
			}
			if update.Enabled != nil {
				existing.Enabled = *update.Enabled
			}
			if err := ps.Update(name, *existing); err != nil {
				JSONError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			json.NewEncoder(w).Encode(mcp.ToSafe(*existing))
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}
