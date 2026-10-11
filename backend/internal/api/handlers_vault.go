package api

// HTTP-эндпоинты per-user vault'а API-ключей.
//
// RBAC:
//   - /api/vault/keys[/{provider}]   — developer+: работа ТОЛЬКО со своим ключом
//     (владелец всегда берётся из контекста запроса, никогда из тела).
//   - /api/admin/vault[...]          — admin: просмотр всех владельцев и отзыв.
//
// Безопасность ответов: плейнтекст ключей не возвращается никогда,
// только last4 и модель. Все значения валидируются (whitelist regex),
// все SQL-запросы параметризованы. Мутации ограничены rate-limit'ом.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/vault"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func vaultErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, vault.ErrNotConfigured):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "vault is not configured"})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid provider name or key length"})
	}
}

// GET /api/vault/keys — свои сохранённые ключи (маскированные).
func VaultKeysHandler(v *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		email := auth.ContextEmail(r.Context())
		if !vault.Allow(email) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
		writeJSON(w, http.StatusOK, v.ListOwner(r.Context(), email))
	}
}

// PUT/DELETE /api/vault/keys/{provider} — свой ключ (developer+).
func VaultKeyItemHandler(v *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := auth.ContextEmail(r.Context())
		if !vault.Allow(email) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
		provider := strings.TrimPrefix(r.URL.Path, "/api/vault/keys/")
		ctx := r.Context()
		switch r.Method {
		case http.MethodPut, http.MethodPost:
			var body struct {
				APIKey string `json:"apiKey"`
				Model  string `json:"model,omitempty"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil || strings.TrimSpace(body.APIKey) == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "apiKey required"})
				return
			}
			if !vault.ValidName(provider) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid provider name: " + vault.ValidNameHint})
				return
			}
			l4, err := v.Set(ctx, email, email, provider, strings.TrimSpace(body.APIKey), body.Model)
			if err != nil {
				vaultErr(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "saved", "provider": provider, "last4": l4})
		case http.MethodDelete:
			if err := v.DeleteProvider(ctx, email, email, provider); err != nil {
				vaultErr(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "provider": provider})
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

// GET /api/admin/vault — все записи всех владельцев (?audit=30 — хвост журнала).
func AdminVaultListHandler(v *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		admin := auth.ContextEmail(r.Context())
		if !vault.Allow(admin) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
		out := map[string]any{"entries": v.ListAll(r.Context())}
		if tail := r.URL.Query().Get("audit"); tail != "" {
			limit := 0
			for _, c := range tail {
				if c < '0' || c > '9' {
					limit = 0
					break
				}
				limit = limit*10 + int(c-'0')
				if limit > 200 {
					limit = 200
				}
			}
			if limit > 0 {
				out["audit"] = v.AuditTail(r.Context(), limit)
			}
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// PUT/POST/DELETE /api/admin/vault/{owner}/{provider} — выдача/замена/отзыв ключа (admin).
func AdminVaultItemHandler(v *vault.Vault, ps *mcp.ProviderStore, router *ai.Router) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		admin := auth.ContextEmail(r.Context())
		if !vault.Allow(admin) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/admin/vault/")
		parts := strings.SplitN(rest, "/", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expected /api/admin/vault/{owner}/{provider}"})
			return
		}
		owner, provider := parts[0], parts[1]
		// Сентинел "global" — глобальный владелец: пустой owner нельзя
		// передать сегментом пути ("/api/admin/vault//provider" не парсится).
		if owner == "global" {
			owner = vault.GlobalOwner
		}
		switch r.Method {
		case http.MethodPut, http.MethodPost:
			var body struct {
				APIKey string `json:"apiKey"`
				Model  string `json:"model,omitempty"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil || strings.TrimSpace(body.APIKey) == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "apiKey required"})
				return
			}
			l4, err := v.Set(r.Context(), admin, owner, provider, strings.TrimSpace(body.APIKey), body.Model)
			if err != nil {
				vaultErr(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "saved", "provider": provider, "owner": owner, "last4": l4})
		case http.MethodPatch:
			var body struct {
				Model  string `json:"model"`
				Shared bool   `json:"shared"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil || strings.TrimSpace(body.Model) == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model required"})
				return
			}
			var err error
			mdl := strings.TrimSpace(body.Model)
			if body.Shared {
				err = v.Share(r.Context(), admin, owner, provider, mdl)
			} else {
				err = v.Unshare(r.Context(), admin, owner, provider, mdl)
			}
			if err != nil {
				vaultErr(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"status": "updated", "provider": provider, "owner": owner, "model": mdl, "shared": body.Shared})
		case http.MethodDelete:
			if err := v.DeleteProvider(r.Context(), admin, owner, provider); err != nil {
				vaultErr(w, err)
				return
			}
			syncStoreAfterAdminDelete(r.Context(), ps, router, v, owner, provider)
			writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

// syncStoreAfterAdminDelete чистит in-memory ключ провайдера после отзыва ключа
// админом и удаляет запись кастомного провайдера, если ключей не осталось:
// иначе удалённые ключи продолжают висеть карточками/моделями в UI,
// а анализ падает с невнятным 401 на пустом ключе.
func syncStoreAfterAdminDelete(ctx context.Context, ps *mcp.ProviderStore, router *ai.Router, v *vault.Vault, owner, provider string) {
	if ps == nil {
		return
	}
	if owner == vault.GlobalOwner {
		if p := ps.Get(provider); p != nil {
			cp := *p
			cp.APIKey = ""
			if err := ps.Update(provider, cp); err != nil {
				slog.Warn("provider store key clear failed", "provider", provider, "error", err)
			} else if !cp.BuiltIn && !hasGlobalVaultKey(ctx, v, provider) {
				if err := ps.Delete(provider); err != nil {
					slog.Warn("custom provider record delete failed", "provider", provider, "error", err)
				}
			}
		}
	}
	if router != nil {
		router.SyncFromStore()
	}
}

// hasGlobalVaultKey проверяет, остались ли глобальные записи провайдера в vault.
func hasGlobalVaultKey(ctx context.Context, v *vault.Vault, provider string) bool {
	if v == nil {
		return false
	}
	for _, e := range v.ListAll(ctx) {
		if e.Owner == vault.GlobalOwner && e.Provider == provider {
			return true
		}
	}
	return false
}
