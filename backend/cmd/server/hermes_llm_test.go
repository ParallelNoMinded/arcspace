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
