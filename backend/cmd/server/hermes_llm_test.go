package main

import (
	"context"
	"testing"

	"arcspace/backend/internal/mcp"
)

// Без назначения группы «Hermes» модель идёт через глобальный openrouter:
// ключ из настроек провайдера или OPENROUTER_API_KEY, модель выбирает Hermes.
func TestHermesUpstreamDefault(t *testing.T) {
	ps := mcp.LoadProviders(t.TempDir())
	t.Setenv("OPENROUTER_BASE_URL", "")
	t.Setenv("OPENROUTER_API_KEY", "sk-or-env")
	up := hermesUpstream(context.Background(), nil, ps, nil)
	if up.Key == "" || up.Model != "" || up.BaseURL == "" || up.Source == "" {
		t.Errorf("default openrouter: %+v", up)
	}
}

func TestDiagramUpstreamUsesOpenRouterProvider(t *testing.T) {
	t.Setenv("OPENROUTER_BASE_URL", "")
	t.Setenv("OPENROUTER_API_KEY", "")
	ps := &mcp.ProviderStore{Providers: []mcp.AIProvider{
		{Name: "other", APIKey: "different"},
		{Name: "openrouter", APIKey: "shared", Model: "provider/model", BaseURL: "https://openrouter.ai/api/v1"},
	}}
	up := diagramUpstream(context.Background(), nil, ps, nil)
	if up.Key != "shared" || up.Model != "provider/model" || up.BaseURL != "https://openrouter.ai/api/v1" {
		t.Fatal("provider configuration not applied")
	}
	if hermesUpstream(context.Background(), nil, ps, nil).Model != "" {
		t.Fatal("model override leaked into Hermes")
	}
	ps.Providers = ps.Providers[:1]
	if diagramUpstream(context.Background(), nil, ps, nil).Key != "" {
		t.Fatal("unexpected fallback to another provider")
	}
}
