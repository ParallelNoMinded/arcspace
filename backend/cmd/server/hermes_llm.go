package main

import (
	"context"
	"os"
	"strings"

	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/vault"
)

// openRouterUpstream — базовый URL и глобальный ключ OpenRouter ArcSpace для
// прокси модели Hermes (ADR-034). Ключ: глобальная запись хранилища ключей →
// провайдер openrouter в настройках → OPENROUTER_API_KEY.
func openRouterUpstream(ctx context.Context, providers *mcp.ProviderStore, vlt *vault.Vault) (string, string) {
	base := strings.TrimSpace(os.Getenv("OPENROUTER_BASE_URL"))
	var key string
	if vlt != nil {
		key, _ = vlt.Resolve(ctx, vault.GlobalOwner, "openrouter")
	}
	if providers != nil {
		if p := providers.Get("openrouter"); p != nil {
			if key == "" {
				key = strings.TrimSpace(p.APIKey)
			}
			if base == "" {
				base = strings.TrimSpace(p.BaseURL)
			}
		}
	}
	if key == "" {
		key = strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY"))
	}
	if base == "" {
		base = "https://openrouter.ai/api/v1"
	}
	return base, key
}
