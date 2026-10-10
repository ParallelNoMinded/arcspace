package main

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/api"
	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/vault"
)

// hermesUpstream — куда прокси модели Hermes (ADR-034) отправляет запросы:
// ключ и модель группы «Hermes» из администрирования (ADR-036), а без
// назначения — глобальный openrouter (хранилище ключей → настройки провайдера
// → OPENROUTER_API_KEY) с моделью, которую выбрал Hermes.
func hermesUpstream(ctx context.Context, routing *ai.TaskRouting, providers *mcp.ProviderStore, vlt *vault.Vault) api.HermesUpstream {
	if rr, ok, err := routing.Resolve(ctx, ai.GroupHermes); ok {
		if err != nil {
			slog.Warn("hermes task route", "error", err)
			return api.HermesUpstream{}
		}
		return api.HermesUpstream{BaseURL: rr.BaseURL, Key: rr.Key, Source: rr.KeySource, Model: rr.Model}
	}
	up := api.HermesUpstream{BaseURL: strings.TrimSpace(os.Getenv("OPENROUTER_BASE_URL"))}
	var p *mcp.AIProvider
	if providers != nil {
		p = providers.Get("openrouter")
	}
	if p != nil && up.BaseURL == "" {
		up.BaseURL = strings.TrimSpace(p.BaseURL)
	}
	if vlt != nil {
		if k, _ := vlt.Resolve(ctx, vault.GlobalOwner, "openrouter"); k != "" {
			up.Key, up.Source = k, "глобальный ключ: openrouter"
		}
	}
	if up.Key == "" && p != nil && strings.TrimSpace(p.APIKey) != "" {
		up.Key, up.Source = strings.TrimSpace(p.APIKey), "провайдер: openrouter"
	}
	if up.Key == "" {
		if k := strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY")); k != "" {
			up.Key, up.Source = k, "OPENROUTER_API_KEY"
		}
	}
	if up.BaseURL == "" {
		up.BaseURL = "https://openrouter.ai/api/v1"
	}
	return up
}
