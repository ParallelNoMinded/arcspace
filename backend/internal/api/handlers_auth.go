package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"arcspace/backend/internal/auth"
)

// MeHandler возвращает email и роль текущего пользователя.
func MeHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"email": auth.ContextEmail(r.Context()),
			"role":  string(auth.ContextRole(r.Context())),
		})
	}
}

// AdminUsersHandler: GET /api/admin/users — список пользователей,
// PATCH /api/admin/users/{email} — смена роли.
func AdminUsersHandler(store *auth.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			users, err := store.List(r.Context())
			if err != nil {
				JSONError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(users)
		case http.MethodPatch:
			email := strings.TrimPrefix(r.URL.Path, "/api/admin/users/")
			if email == "" {
				JSONError(w, "email is required", http.StatusBadRequest)
				return
			}
			var body struct {
				Role string `json:"role"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				JSONError(w, "invalid body", http.StatusBadRequest)
				return
			}
			role, err := auth.ParseRole(body.Role)
			if err != nil {
				JSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := store.SetRole(r.Context(), email, role); err != nil {
				JSONError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}
