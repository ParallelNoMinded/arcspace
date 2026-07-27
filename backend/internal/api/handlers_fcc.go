package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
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
			if out == nil {
				out = make([]skillOut, 0)
			}
			json.NewEncoder(w).Encode(out)
		case http.MethodPost:
			var input struct {
				Name string `json:"name"`
				Body string `json:"body"`
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				JSONError(w, "invalid body", http.StatusBadRequest)
				return
			}
			if input.Name == "" || input.Body == "" {
				JSONError(w, "name and body required", http.StatusBadRequest)
				return
			}
			skillsDir := store.SkillsDir
			if skillsDir == "" {
				skillsDir = "skills"
			}
			skillPath := filepath.Join(skillsDir, input.Name)
			if err := os.MkdirAll(skillPath, 0755); err != nil {
				JSONError(w, "mkdir error: "+err.Error(), http.StatusInternalServerError)
				return
			}
			if err := os.WriteFile(filepath.Join(skillPath, "SKILL.md"), []byte(input.Body), 0644); err != nil {
				JSONError(w, "write error: "+err.Error(), http.StatusInternalServerError)
				return
			}
			skill, err := mcp.LoadSkill(skillPath)
			if err != nil {
				JSONError(w, "skill parse error: "+err.Error(), http.StatusBadRequest)
				return
			}
			store.Skills = append(store.Skills, skill)
			json.NewEncoder(w).Encode(map[string]string{"status": "created", "name": skill.Name})
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func SkillsItemHandler(store *mcp.SkillStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		name := strings.TrimPrefix(r.URL.Path, "/api/fcc/skills/")
		if name == "" {
			JSONError(w, "skill name required", http.StatusBadRequest)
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
			skill := store.Get(name)
			if skill == nil {
				JSONError(w, "skill not found", http.StatusNotFound)
				return
			}
			if update.Enabled != nil {
				skill.Enabled = *update.Enabled
			}
			json.NewEncoder(w).Encode(map[string]interface{}{"name": skill.Name, "enabled": skill.Enabled})
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

// MCP server handlers
type MCPServerEntry struct {
	Name   string `json:"name"`
	URL    string `json:"url,omitempty"`
	Config *struct {
		Command string            `json:"command"`
		Args    []string          `json:"args"`
		Env     map[string]string `json:"env"`
	} `json:"config,omitempty"`
}

// In-memory store for user-defined MCP servers
var userMCPServers = make([]MCPServerEntry, 0)

func MCPHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			json.NewEncoder(w).Encode(userMCPServers)
		case http.MethodPost:
			var entry MCPServerEntry
			if err := json.NewDecoder(r.Body).Decode(&entry); err != nil {
				JSONError(w, "invalid body", http.StatusBadRequest)
				return
			}
			if entry.Name == "" || (entry.URL == "" && entry.Config == nil) {
				JSONError(w, "name and url or config required", http.StatusBadRequest)
				return
			}
			userMCPServers = append(userMCPServers, entry)
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(entry)
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func MCPItemHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		name := strings.TrimPrefix(r.URL.Path, "/api/fcc/mcp/")
		if name == "" {
			JSONError(w, "mcp name required", http.StatusBadRequest)
			return
		}
		switch r.Method {
		case http.MethodDelete:
			idx := -1
			for i, s := range userMCPServers {
				if s.Name == name {
					idx = i
					break
				}
			}
			if idx < 0 {
				JSONError(w, "mcp server not found", http.StatusNotFound)
				return
			}
			userMCPServers = append(userMCPServers[:idx], userMCPServers[idx+1:]...)
			json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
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
