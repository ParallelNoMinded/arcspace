package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/vault"
)

// POST /api/vault/share - share own entry. Body: {"provider":"...","model":"..."}.
func VaultShareHandler(v *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := auth.ContextEmail(r.Context())
		if !vault.Allow(email) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
		var body struct {
			Provider string `json:"provider"`
			Model    string `json:"model"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil ||
			strings.TrimSpace(body.Provider) == "" || strings.TrimSpace(body.Model) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider and model required"})
			return
		}
		prov := strings.TrimSpace(body.Provider)
		mdl := strings.TrimSpace(body.Model)
		if err := v.Share(r.Context(), email, email, prov, mdl); err != nil {
			vaultErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "shared", "provider": prov, "model": mdl})
	}
}

// DELETE /api/vault/share - unshare own entry. Body: {"provider":"...","model":"..."}.
func VaultUnshareHandler(v *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := auth.ContextEmail(r.Context())
		if !vault.Allow(email) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
		var body struct {
			Provider string `json:"provider"`
			Model    string `json:"model"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil ||
			strings.TrimSpace(body.Provider) == "" || strings.TrimSpace(body.Model) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider and model required"})
			return
		}
		prov := strings.TrimSpace(body.Provider)
		mdl := strings.TrimSpace(body.Model)
		if err := v.Unshare(r.Context(), email, email, prov, mdl); err != nil {
			vaultErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "unshared", "provider": prov, "model": mdl})
	}
}

// GET /api/vault/shared - list entries shared by all owners.
func VaultSharedListHandler(v *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		writeJSON(w, http.StatusOK, v.ListShared(r.Context()))
	}
}

// GET/PUT /api/vault/default - user default model. GET returns effective
// (user first, then system). PUT body: {"model":"..."}.
func VaultUserDefaultHandler(v *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := auth.ContextEmail(r.Context())
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]string{"model": v.ResolveDefaultModel(r.Context(), email)})
		case http.MethodPut, http.MethodPost:
			var body struct {
				Model string `json:"model"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil ||
				strings.TrimSpace(body.Model) == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model required"})
				return
			}
			mdl := strings.TrimSpace(body.Model)
			if err := v.SetUserDefaultModel(r.Context(), email, email, mdl); err != nil {
				vaultErr(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "saved", "model": mdl})
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

// GET/PUT /api/admin/vault/default - system default model (admin only).
// GET returns system default. PUT body: {"model":"..."}.
func AdminVaultSystemDefaultHandler(v *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := auth.ContextEmail(r.Context())
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]string{"model": v.GetSystemDefaultModel(r.Context())})
		case http.MethodPut, http.MethodPost:
			var body struct {
				Model string `json:"model"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil ||
				strings.TrimSpace(body.Model) == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model required"})
				return
			}
			mdl := strings.TrimSpace(body.Model)
			if err := v.SetSystemDefaultModel(r.Context(), email, mdl); err != nil {
				vaultErr(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "saved", "model": mdl})
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

var _ = errors.New
