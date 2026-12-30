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
	up := openRouterUpstream(ctx, providers, vlt)
	up.Model = "" // Без назначения модель выбирает сам Hermes.
	return up
}

// Для внешних схем разрешён только общий OpenRouter, без личных ключей и назначения Hermes.
func openRouterUpstream(ctx context.Context, providers *mcp.ProviderStore, vlt *vault.Vault) api.HermesUpstream {
	up := api.HermesUpstream{BaseURL: strings.TrimSpace(os.Getenv("OPENROUTER_BASE_URL"))}
	var p *mcp.AIProvider
	if providers != nil {
		p = providers.Get("openrouter")
	}
	if p != nil && up.BaseURL == "" {
		up.BaseURL = strings.TrimSpace(p.BaseURL)
	}
	if vlt != nil {
		if k, model := vlt.Resolve(ctx, vault.GlobalOwner, "openrouter"); k != "" {
			up.Key, up.Source = k, "глобальный ключ: openrouter"
			up.Model = strings.TrimSpace(model)
		}
	}
	if up.Model == "" && p != nil {
		up.Model = strings.TrimSpace(p.Model)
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

// diagramUpstream учитывает назначение администратором группы схем только
// для OpenRouter. Закрытые персональные ключи здесь недоступны.
func diagramUpstream(ctx context.Context, routing *ai.TaskRouting, providers *mcp.ProviderStore, vlt *vault.Vault) api.HermesUpstream {
	routes, err := routing.All(ctx)
	if err != nil {
		return api.HermesUpstream{}
	}
	if route := routes[ai.GroupDiagrams]; route.Provider == "openrouter" {
		rr, err := routing.ResolveRoute(ctx, route)
		if err != nil {
			return api.HermesUpstream{}
		}
		return api.HermesUpstream{BaseURL: rr.BaseURL, Key: rr.Key, Model: rr.Model, Source: "diagrams: openrouter"}
	}
	up := openRouterUpstream(ctx, providers, vlt)
	if up.Key == "" && vlt != nil {
		_, key, model := vlt.ResolveShared(ctx, "openrouter", "")
		if key != "" {
			up.Key, up.Source = key, "shared: openrouter"
			if model != "" {
				up.Model = model
			}
		}
	}
	return up
}
