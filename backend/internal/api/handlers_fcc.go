package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/vault"
)

func SkillsHandler(store *mcp.SkillStore, host *mcp.MCPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			type skillOut struct {
				Name        string     `json:"name"`
				Title       string     `json:"title"`
				Description string     `json:"description"`
				Enabled     bool       `json:"enabled"`
				Tools       []mcp.Tool `json:"tools"`
			}
			out := make([]skillOut, 0)
			for _, s := range store.Skills {
				title := ""
				description := ""
				if s.SKILL != nil {
					title = s.SKILL.Title
					description = s.SKILL.Description
				}
				tools := s.Tools
				if tools == nil {
					tools = []mcp.Tool{}
				}
				out = append(out, skillOut{Name: s.Name, Title: title, Description: description, Enabled: s.Enabled, Tools: tools})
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
		case http.MethodGet:
			skill := store.Get(name)
			if skill == nil {
				JSONError(w, "skill not found", http.StatusNotFound)
				return
			}
			body, err := os.ReadFile(filepath.Join(skill.Dir, "SKILL.md"))
			if err != nil {
				JSONError(w, "read error: "+err.Error(), http.StatusInternalServerError)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"name": skill.Name, "body": string(body)})
		case http.MethodPut:
			var update struct {
				Body string `json:"body"`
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
			skillPath := filepath.Join(skill.Dir, "SKILL.md")
			if err := os.WriteFile(skillPath, []byte(update.Body), 0644); err != nil {
				JSONError(w, "write error: "+err.Error(), http.StatusInternalServerError)
				return
			}
			reloaded, err := mcp.LoadSkill(skill.Dir)
			if err != nil {
				JSONError(w, "skill parse error: "+err.Error(), http.StatusBadRequest)
				return
			}
			for i := range store.Skills {
				if store.Skills[i].Name == name {
					store.Skills[i] = reloaded
					break
				}
			}
			json.NewEncoder(w).Encode(map[string]string{"status": "updated", "name": name})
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
	Name    string `json:"name"`
	URL     string `json:"url,omitempty"`
	Enabled bool   `json:"enabled"`
	Config *struct {
		Command string            `json:"command"`
		Args    []string          `json:"args"`
		Env     map[string]string `json:"env"`
	} `json:"config,omitempty"`
}

var (
	userMCPServers      = make([]MCPServerEntry, 0)
	userMCPServersMu    sync.RWMutex
	userMCPServersPath  string
	userMCPServersOnce  sync.Once
)

const userMCPServersFile = "user-mcp.json"

func initMCPServers(saveDir string) {
	userMCPServersOnce.Do(func() {
		userMCPServersPath = filepath.Join(saveDir, userMCPServersFile)
		data, err := os.ReadFile(userMCPServersPath)
		if err == nil {
			// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
			_ = json.Unmarshal(data, &userMCPServers)
		}
	})
}

func saveUserMCPServers() {
	if userMCPServersPath == "" {
		return
	}
	data, err := json.MarshalIndent(userMCPServers, "", "  ")
	if err != nil {
		return
	}
	os.WriteFile(userMCPServersPath, data, 0644)
}

func MCPHandler(saveDir string) http.HandlerFunc {
	initMCPServers(saveDir)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			userMCPServersMu.RLock()
			defer userMCPServersMu.RUnlock()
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
			userMCPServersMu.Lock()
			userMCPServers = append(userMCPServers, entry)
			saveUserMCPServers()
			userMCPServersMu.Unlock()
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(entry)
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func MCPItemHandler(saveDir string) http.HandlerFunc {
	initMCPServers(saveDir)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		name := strings.TrimPrefix(r.URL.Path, "/api/fcc/mcp/")
		if name == "" {
			JSONError(w, "mcp name required", http.StatusBadRequest)
			return
		}
		switch r.Method {
		case http.MethodGet:
			userMCPServersMu.RLock()
			defer userMCPServersMu.RUnlock()
			for _, s := range userMCPServers {
				if s.Name == name {
					json.NewEncoder(w).Encode(s)
					return
				}
			}
			JSONError(w, "mcp server not found", http.StatusNotFound)
		case http.MethodPatch:
			var update struct {
				Enabled *bool `json:"enabled"`
			}
			if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
				JSONError(w, "invalid body", http.StatusBadRequest)
				return
			}
			userMCPServersMu.Lock()
			idx := -1
			for i, s := range userMCPServers {
				if s.Name == name {
					idx = i
					break
				}
			}
			if idx < 0 {
				userMCPServersMu.Unlock()
				JSONError(w, "mcp server not found", http.StatusNotFound)
				return
			}
			if update.Enabled != nil {
				userMCPServers[idx].Enabled = *update.Enabled
			}
			saveUserMCPServers()
			userMCPServersMu.Unlock()
			json.NewEncoder(w).Encode(userMCPServers[idx])
		case http.MethodPut:
			var entry MCPServerEntry
			if err := json.NewDecoder(r.Body).Decode(&entry); err != nil {
				JSONError(w, "invalid body", http.StatusBadRequest)
				return
			}
			userMCPServersMu.Lock()
			idx := -1
			for i, s := range userMCPServers {
				if s.Name == name {
					idx = i
					break
				}
			}
			if idx < 0 {
				userMCPServersMu.Unlock()
				JSONError(w, "mcp server not found", http.StatusNotFound)
				return
			}
			entry.Name = name
			userMCPServers[idx] = entry
			saveUserMCPServers()
			userMCPServersMu.Unlock()
			json.NewEncoder(w).Encode(entry)
		case http.MethodDelete:
			userMCPServersMu.Lock()
			idx := -1
			for i, s := range userMCPServers {
				if s.Name == name {
					idx = i
					break
				}
			}
			if idx < 0 {
				userMCPServersMu.Unlock()
				JSONError(w, "mcp server not found", http.StatusNotFound)
				return
			}
			userMCPServers = append(userMCPServers[:idx], userMCPServers[idx+1:]...)
			saveUserMCPServers()
			userMCPServersMu.Unlock()
			json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func ProvidersHandler(ps *mcp.ProviderStore, router *ai.Router, vlt *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			json.NewEncoder(w).Encode(ps.ListSafeWithEffective(r.Context(), auth.ContextEmail(r.Context()), vlt))
		case http.MethodPost:
			var input mcp.ProviderInput
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				JSONError(w, "invalid provider", http.StatusBadRequest)
				return
			}
			input.Name = strings.TrimSpace(input.Name)
			if input.Name == "" {
				JSONError(w, "provider name required", http.StatusBadRequest)
				return
			}
			// Формат имени — как в vault: иначе запишется сиротская запись
			// стора без строки vault (vault.Set отвергнет имя позже молча).
			if !vault.ValidName(input.Name) {
				JSONError(w, "invalid provider name: "+vault.ValidNameHint, http.StatusBadRequest)
				return
			}
			// Имена регистронезависимы для резолва ключей: дубли в другом
			// регистре ("Foo" vs "foo") порождают невидимые ключи.
			for _, existing := range ps.List() {
				if strings.EqualFold(existing.Name, input.Name) {
					JSONError(w, "provider already exists", http.StatusConflict)
					return
				}
			}
			p := mcp.AIProvider{
				Name:    input.Name,
				BaseURL: strings.TrimSpace(input.BaseURL),
				Model:   strings.TrimSpace(input.Model),
				APIKey:  input.APIKey,
				Enabled: input.Enabled,
				APIKind: ai.NormalizeAPIKind(input.APIKind),
			}
			if strings.TrimSpace(input.APIKind) != "" && p.APIKind != strings.ToLower(strings.TrimSpace(input.APIKind)) {
				JSONError(w, "invalid apiKind: chat, responses or messages", http.StatusBadRequest)
				return
			}
			if err := ps.Add(p); err != nil {
				JSONError(w, err.Error(), http.StatusConflict)
				return
			}
			// Ключ кастомного провайдера: админ пишет глобально (owner="")
			// и сразу шерит (shared=true) — механизм добавления общих моделей.
			// Разработчик пишет ТОЛЬКО в свой personal vault (owner=email),
			// без Share: ключ виден только ему в «Моих ключах».
			if input.APIKey != "" && vlt != nil {
				vkt := auth.ContextEmail(r.Context())
				if auth.ContextRole(r.Context()) == auth.RoleAdmin {
					if _, err := vlt.Set(r.Context(), vkt, vault.GlobalOwner, input.Name, input.APIKey, input.Model); err != nil {
						slog.Warn("vault set on provider create", "kind", "best_effort")
					} else if err := vlt.Share(r.Context(), vkt, vault.GlobalOwner, input.Name, input.Model); err != nil {
						slog.Warn("vault share on provider create", "kind", "best_effort", "err", err)
					}
				} else if _, err := vlt.Set(r.Context(), vkt, vkt, input.Name, input.APIKey, input.Model); err != nil {
					slog.Warn("vault set personal on provider create", "kind", "best_effort")
				}
			}
			router.SyncFromStore()
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(mcp.ToSafe(p))
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func ProvidersItemHandler(ps *mcp.ProviderStore, router *ai.Router, vlt *vault.Vault) http.HandlerFunc {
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
				Enabled *bool   `json:"enabled"`
				APIKey  *string `json:"apiKey,omitempty"`
				Model   *string `json:"model,omitempty"`
				BaseURL *string `json:"baseUrl,omitempty"`
				APIKind *string `json:"apiKind,omitempty"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&update); err != nil {
				JSONError(w, "invalid body", http.StatusBadRequest)
				return
			}
			if update.APIKind != nil {
				raw := strings.TrimSpace(*update.APIKind)
				if raw != "" && ai.NormalizeAPIKind(raw) != strings.ToLower(raw) {
					JSONError(w, "invalid apiKind: chat, responses or messages", http.StatusBadRequest)
					return
				}
			}
			existing := ps.Get(name)
			if existing == nil {
				JSONError(w, "provider not found", http.StatusNotFound)
				return
			}
			if update.APIKind != nil {
				existing.APIKind = ai.NormalizeAPIKind(strings.TrimSpace(*update.APIKind))
			}
			actor := auth.ContextEmail(r.Context())
			if update.Enabled != nil {
				existing.Enabled = *update.Enabled
			}
			if update.APIKey != nil {
				// Ключ: админ — в глобальный vault (+Share), разработчик —
				// только в свой personal vault (owner=email), без Share.
				// Невалидное имя записи — сразу 400, а не тихий успех.
				if !vault.ValidName(name) {
					JSONError(w, "invalid provider name: "+vault.ValidNameHint, http.StatusBadRequest)
					return
				}
				if vlt != nil {
					if *update.APIKey == "" {
						if err := vlt.DeleteProvider(r.Context(), actor, vault.GlobalOwner, name); err != nil && !errors.Is(err, vault.ErrNotConfigured) {
							slog.Warn("vault delete on provider patch", "kind", "best_effort")
						}
				} else if auth.ContextRole(r.Context()) == auth.RoleAdmin {
					// Share требует непустую модель (иначе vault отвечает
					// "model required" и запись общей не становится).
					model := ""
					if update.Model != nil {
						model = strings.TrimSpace(*update.Model)
					}
					if model == "" {
						model = strings.TrimSpace(existing.Model)
					}
					// Убираем устаревшие строки других моделей, чтобы общей
					// осталась ровно одна актуальная модель.
					if err := vlt.DeleteProvider(r.Context(), actor, vault.GlobalOwner, name); err != nil && !errors.Is(err, vault.ErrNotConfigured) {
						slog.Warn("vault delete stale on provider patch", "kind", "best_effort")
					}
					if _, err := vlt.Set(r.Context(), actor, vault.GlobalOwner, name, *update.APIKey, model); err != nil && !errors.Is(err, vault.ErrNotConfigured) {
						slog.Warn("vault set on provider patch", "kind", "best_effort")
					} else if model == "" {
						slog.Warn("vault share skipped: model required to share", "kind", "best_effort")
					} else if err := vlt.Share(r.Context(), actor, vault.GlobalOwner, name, model); err != nil && !errors.Is(err, vault.ErrNotConfigured) {
						slog.Warn("vault share on provider patch", "kind", "best_effort")
					}
				} else if _, err := vlt.Set(r.Context(), actor, actor, name, *update.APIKey, ""); err != nil && !errors.Is(err, vault.ErrNotConfigured) {
						slog.Warn("vault set personal on provider patch", "kind", "best_effort")
					}
				}
				existing.APIKey = *update.APIKey
			}
			if update.Model != nil {
				// Trim обязателен: невидимый пробел в model (из copy-paste)
				// даёт upstream 400 "Model is unavailable", а в UI его не видно.
				existing.Model = strings.TrimSpace(*update.Model)
			}
			if update.BaseURL != nil {
				existing.BaseURL = strings.TrimSpace(*update.BaseURL)
			}
			if err := ps.Update(name, *existing); err != nil {
				JSONError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			router.SyncFromStore()
			json.NewEncoder(w).Encode(mcp.ToSafe(*existing))
		case http.MethodDelete:
			// Удаление записи провайдера (не ключей — они в vault).
			// Built-in удалять нельзя. Чужую кастомную запись удаляет только
			// админ; разработчик — только сиротскую (ни одной vault-строки
			// ни у кого): иначе мёртвые карточки висят в UI и анализ падает.
			existing := ps.Get(name)
			if existing == nil {
				JSONError(w, "provider not found", http.StatusNotFound)
				return
			}
			if existing.BuiltIn {
				JSONError(w, "built-in provider cannot be deleted", http.StatusBadRequest)
				return
			}
			if auth.ContextRole(r.Context()) != auth.RoleAdmin {
				if vlt == nil {
					JSONError(w, "forbidden", http.StatusForbidden)
					return
				}
				for _, e := range vlt.ListAll(r.Context()) {
					if strings.EqualFold(e.Provider, name) {
						JSONError(w, "provider has vault keys — ask admin to delete the record", http.StatusConflict)
						return
					}
				}
			}
			if err := ps.Delete(name); err != nil {
				JSONError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			router.SyncFromStore()
			w.WriteHeader(http.StatusNoContent)
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

// POST /api/fcc/providers/{name}/test — живой пинг провайдера коротким
// completion-запросом (MaxTokens=16: с 1 токеном некоторые модели возвращают
// 200 с пустым текстом — «empty response»; больше — жалко ключей с мелким
// лимитом, 402). Ключ: сначала personal vault вызывающего,
// иначе глобальный ключ роутера. Всегда отвечает 200 + {ok, model?, latencyMs?, error?}.
func ProviderTestHandler(ps *mcp.ProviderStore, router *ai.Router, vlt *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/fcc/providers/"), "/test")
		if name == "" || ps.Get(name) == nil {
			JSONError(w, "provider not found", http.StatusNotFound)
			return
		}
		email := auth.ContextEmail(r.Context())
		rt := router
		if vlt != nil && email != "" {
			// Ключи HydrateUser — в нижнем регистре (написание имени в сторе
			// и в vault может различаться регистром).
			if keys := vlt.HydrateUser(r.Context(), email); keys[strings.ToLower(name)] != "" {
				lname := strings.ToLower(name)
				if cloned, ok := router.CloneWithUserKeys(map[string]string{lname: keys[lname]}); ok {
					rt = cloned
				}
			}
		}
		ctx, cancel := context.WithTimeout(ai.WithSessionID(r.Context(), "arcspace-test"), 90*time.Second)
		defer cancel()
		start := time.Now()
		resp, err := rt.Complete(ctx, name, ai.CompletionRequest{
			Messages:  []ai.Message{{Role: "user", Content: "ping"}},
			MaxTokens: 16,
			Purpose:   "provider.test",
		})
		out := map[string]any{"ok": err == nil, "latencyMs": time.Since(start).Milliseconds()}
		if err != nil {
			out["error"] = err.Error()
		} else if resp != nil {
			out["model"] = resp.Model
		}
		json.NewEncoder(w).Encode(out)
	}
}

// GET /api/admin/status/providers — диагностический снимок состояния
// провайдеров для админа: одним запросом видно, где рвётся цепочка
// (стор, vault, роутер). Секреты наружу не отдаются (только флаги).
func ProviderStatusHandler(ps *mcp.ProviderStore, router *ai.Router, vlt *vault.Vault) http.HandlerFunc {
	type status struct {
		Name             string `json:"name"`
		BuiltIn          bool   `json:"builtIn"`
		Enabled          bool   `json:"enabled"`
		HasKey           bool   `json:"hasKey"`
		BaseURLSet       bool   `json:"baseURLSet"`
		Model            string `json:"model"`
		VaultGlobal      bool   `json:"vaultGlobal"`
		VaultPersonal    bool   `json:"vaultPersonal"`
		InRouter         bool   `json:"inRouter"`
		RouterConfigured bool   `json:"routerConfigured"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		email := auth.ContextEmail(r.Context())
		global := map[string]bool{}
		personal := map[string]bool{}
		if vlt != nil {
			for _, e := range vlt.ListAll(r.Context()) {
				if e.Owner == vault.GlobalOwner {
					global[strings.ToLower(e.Provider)] = true
				} else if email != "" && e.Owner == email {
					personal[strings.ToLower(e.Provider)] = true
				}
			}
		}
		inRouter := map[string]bool{}
		configured := map[string]bool{}
		if router != nil {
			for _, n := range router.ListProviders() {
				inRouter[strings.ToLower(n)] = true
				if p, err := router.GetProvider(n); err == nil && p != nil {
					configured[strings.ToLower(n)] = p.IsConfigured()
				}
			}
		}
		out := []status{}
		if ps != nil {
			for _, p := range ps.List() {
				lname := strings.ToLower(p.Name)
				out = append(out, status{
					Name:             p.Name,
					BuiltIn:          p.BuiltIn,
					Enabled:          p.Enabled,
					HasKey:           p.APIKey != "",
					BaseURLSet:       strings.TrimSpace(p.BaseURL) != "",
					Model:            p.Model,
					VaultGlobal:      global[lname],
					VaultPersonal:    personal[lname],
					InRouter:         inRouter[lname],
					RouterConfigured: configured[lname],
				})
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"providers": out})
	}
}
