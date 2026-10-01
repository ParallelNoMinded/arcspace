package ai

import (
	"context"
	"testing"

	"arcspace/backend/internal/mcp"
)

func TestModelRouter_Resolve_Default(t *testing.T) {
	mr := NewModelRouter("github_models/gpt-4o-mini", "github_models/gpt-4o", "github_models/gpt-4o", "github_models/gpt-4o-mini")

	_, model := mr.Resolve("claude-sonnet-4-20250514")
	if model != "gpt-4o" {
		t.Errorf("expected gpt-4o, got %s", model)
	}
}

func TestModelRouter_Resolve_Haiku(t *testing.T) {
	mr := NewModelRouter("github_models/gpt-4o-mini", "", "", "")

	_, model := mr.Resolve("claude-haiku-4-20250514")
	if model != "gpt-4o-mini" {
		t.Errorf("expected gpt-4o-mini, got %s", model)
	}
}

func TestModelRouter_Resolve_Opus(t *testing.T) {
	mr := NewModelRouter("github_models/gpt-4o-mini", "openrouter/gpt-4o", "", "")

	prov, model := mr.Resolve("claude-opus-4-20250514")
	if prov != "openrouter" {
		t.Errorf("expected openrouter, got %s", prov)
	}
	if model != "gpt-4o" {
		t.Errorf("expected gpt-4o, got %s", model)
	}
}

func TestModelRouter_Resolve_NoSlash(t *testing.T) {
	mr := NewModelRouter("gpt-4o-mini", "", "", "")

	prov, model := mr.Resolve("claude-sonnet-4-20250514")
	if prov != "nvidia" {
		t.Errorf("expected nvidia, got %s", prov)
	}
	if model != "gpt-4o-mini" {
		t.Errorf("expected gpt-4o-mini, got %s", model)
	}
}

func TestModelRouter_Resolve_Unknown(t *testing.T) {
	mr := NewModelRouter("github_models/gpt-4o", "", "", "")

	prov, model := mr.Resolve("some-random-model")
	if prov != "github_models" {
		t.Errorf("expected github_models, got %s", prov)
	}
	if model != "gpt-4o" {
		t.Errorf("expected gpt-4o, got %s", model)
	}
}

// TestModelRouter_Resolve_ExplicitModel проверяет, что модель из запроса
// в формате "provider/model" используется как есть (слэш в имени модели
// сохраняется), а не подменяется env-моделью.
func TestModelRouter_Resolve_ExplicitModel(t *testing.T) {
	mr := NewModelRouter("github_models/gpt-4o", "", "", "")

	prov, model := mr.Resolve("nvidia/nvidia/nemotron-3-ultra-550b-a55b")
	if prov != "nvidia" {
		t.Errorf("expected nvidia, got %s", prov)
	}
	if model != "nvidia/nemotron-3-ultra-550b-a55b" {
		t.Errorf("expected full nvidia model, got %s", model)
	}

	prov, model = mr.Resolve("github_models/gpt-4o")
	if prov != "github_models" || model != "gpt-4o" {
		t.Errorf("expected github_models/gpt-4o, got %s/%s", prov, model)
	}
}

// TestResolveChatModel_SlashedModelID — регрессия: model id со слэшем
// ("openrouter/free") обязан уходить целиком, а не резаться до "free"
// (иначе upstream 404 No endpoints available).
func TestResolveChatModel_SlashedModelID(t *testing.T) {
	mr := NewModelRouter("openrouter/openrouter/free", "", "", "")
	store := mcp.LoadProviders(t.TempDir())
	// Built-in openrouter подмешивается сам; задаём ему модель-regression.
	if err := store.Update("openrouter", mcp.AIProvider{Name: "openrouter", BaseURL: "https://openrouter.ai/api/v1", Model: "openrouter/free", APIKey: "k", Enabled: true}); err != nil {
		t.Fatalf("update: %v", err)
	}
	ctx := context.Background()

	prov, model := resolveChatModel(ctx, mr, store, nil, "", "openrouter/free")
	if prov != "openrouter" || model != "openrouter/free" {
		t.Errorf("bare slashed id: got %s/%s, want openrouter/openrouter/free", prov, model)
	}

	prov, model = resolveChatModel(ctx, mr, store, nil, "", "openrouter/openrouter/free")
	if prov != "openrouter" || model != "openrouter/free" {
		t.Errorf("canonical id: got %s/%s, want openrouter/openrouter/free", prov, model)
	}

	// Неизвестный id — старое поведение (резка по первому слэшу), без паники.
	prov, model = resolveChatModel(ctx, mr, store, nil, "", "foo/bar")
	if prov != "foo" || model != "bar" {
		t.Errorf("unknown id: got %s/%s, want foo/bar", prov, model)
	}
}

// TestModelRouter_Resolve_BareModelNames проверяет модели с вложенным слэшем
// (nvidia/nemotron-3-ultra-550b-a55b) — режется только первый сегмент.
func TestModelRouter_Resolve_BareModelNames(t *testing.T) {
	mr := NewModelRouter("github_models/gpt-4o", "", "", "")

	prov, model := mr.Resolve("nvidia/nemotron-3-ultra-550b-a55b")
	if prov != "nvidia" {
		t.Errorf("expected nvidia, got %s", prov)
	}
	if model != "nemotron-3-ultra-550b-a55b" {
		t.Errorf("expected bare nvidia model, got %s", model)
	}
}
