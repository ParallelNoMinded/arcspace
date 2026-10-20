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

// HeaderGrafanaRole — роль для Grafana auth.proxy (GF_AUTH_PROXY_HEADERS=Role:X-Grafana-Role).
const HeaderGrafanaRole = "X-Grafana-Role"

// GrafanaAuthHandler — ext_authz Envoy для /grafana: роль ArcSpace → роль Grafana
// (админ — Admin, остальные — Viewer: дашборды без Explore). Заголовок ставится на
// любой разрешённый запрос: Envoy им перезаписывает присланный клиентом X-Grafana-Role.
func GrafanaAuthHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		role := "Viewer"
		if auth.ContextRole(r.Context()).Level() >= auth.RoleAdmin.Level() {
			role = "Admin"
		}
		w.Header().Set(HeaderGrafanaRole, role)
		w.WriteHeader(http.StatusOK)
	}
}

// AdminUsersHandler: GET /api/admin/users — список пользователей,
// POST /api/admin/users — добавление в белый список {emails, role?},
// PATCH /api/admin/users/{email} — смена роли,
// DELETE /api/admin/users/{email} — удаление доступа.
func AdminUsersHandler(store *auth.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			users, err := store.List(r.Context())
			if err != nil {
				JSONError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if users == nil {
				users = []auth.User{}
			}
			json.NewEncoder(w).Encode(users)
		case http.MethodPost:
			var body struct {
				Emails []string `json:"emails"`
				Role   string   `json:"role"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&body); err != nil {
				JSONError(w, "invalid body", http.StatusBadRequest)
				return
			}
			role := auth.DefaultRole
			if strings.TrimSpace(body.Role) != "" {
				var err error
				role, err = auth.ParseRole(body.Role)
				if err != nil {
					JSONError(w, err.Error(), http.StatusBadRequest)
					return
				}
			}
			emails := ParseAccessEmails(body.Emails)
			if len(emails) == 0 {
				JSONError(w, "no valid emails", http.StatusBadRequest)
				return
			}
			actor := auth.ContextEmail(r.Context())
			added := 0
			for _, email := range emails {
				old := store.RoleOf(r.Context(), email)
				if string(old) == string(role) {
					continue
				}
				if err := store.SetRole(r.Context(), email, role); err != nil {
					JSONError(w, err.Error(), http.StatusInternalServerError)
					return
				}
				from := string(old)
				if from == "" {
					from = "—"
				}
				store.LogRoleChange(r.Context(), actor, email, from, string(role))
				added++
			}
			json.NewEncoder(w).Encode(map[string]any{"added": added, "total": len(emails)})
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
			actor := auth.ContextEmail(r.Context())
			if strings.EqualFold(email, actor) && role != auth.RoleAdmin {
				JSONError(w, "cannot remove your own admin access", http.StatusBadRequest)
				return
			}
			old := store.RoleOf(r.Context(), email)
			if err := store.SetRole(r.Context(), email, role); err != nil {
				JSONError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			from := string(old)
			if from == "" {
				from = "—"
			}
			store.LogRoleChange(r.Context(), actor, email, from, string(role))
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			email := strings.TrimPrefix(r.URL.Path, "/api/admin/users/")
			if email == "" {
				JSONError(w, "email is required", http.StatusBadRequest)
				return
			}
			actor := auth.ContextEmail(r.Context())
			if strings.EqualFold(email, actor) {
				JSONError(w, "cannot remove your own access", http.StatusBadRequest)
				return
			}
			old := store.RoleOf(r.Context(), email)
			if err := store.DeleteUser(r.Context(), email); err != nil {
				JSONError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			from := string(old)
			if from == "" {
				from = "—"
			}
			store.LogRoleChange(r.Context(), actor, email, from, "доступ удалён")
			w.WriteHeader(http.StatusNoContent)
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

// AdminRoleJournalHandler: GET /api/admin/roles/journal — журнал смены ролей.
func AdminRoleJournalHandler(store *auth.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		entries, err := store.Journal(r.Context(), 50)
		if err != nil {
			JSONError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if entries == nil {
			entries = []auth.RoleAuditEntry{}
		}
		json.NewEncoder(w).Encode(entries)
	}
}

// ParseAccessEmails чистит и валидирует список email для белого списка:
// каждая строка может содержать несколько адресов через запятую/точку
// с запятой/пробел (удобно для вставки списком и CSV). Дубли убираются.
func ParseAccessEmails(inputs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, in := range inputs {
		for _, part := range strings.FieldsFunc(in, func(c rune) bool {
			return c == ',' || c == ';' || c == '\n' || c == '\r' || c == '\t' || c == ' '
		}) {
			email := strings.ToLower(strings.TrimSpace(part))
			if email == "" || seen[email] {
				continue
			}
			if !strings.Contains(email, "@") || strings.Contains(email, " ") {
				continue
			}
			seen[email] = true
			out = append(out, email)
		}
	}
	return out
}
