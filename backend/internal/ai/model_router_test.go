package ai

import "testing"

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
	if prov != "github_models" {
		t.Errorf("expected github_models, got %s", prov)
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
