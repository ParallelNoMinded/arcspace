package mcp

import (
	"os"
	"testing"
)

func TestProviderStore_AddAndGet(t *testing.T) {
	store := &ProviderStore{
		path:      os.DevNull,
		Providers: []AIProvider{},
	}

	p := AIProvider{Name: "test-provider", BaseURL: "http://localhost:8080", Model: "test-model", APIKey: "sk-test", Enabled: true}
	if err := store.Add(p); err != nil {
		t.Fatalf("Add failed: %v", err)
	}

	got := store.Get("test-provider")
	if got == nil {
		t.Fatal("Get returned nil")
	}
	if got.Name != "test-provider" {
		t.Errorf("expected name 'test-provider', got '%s'", got.Name)
	}
}

func TestProviderStore_Add_Duplicate(t *testing.T) {
	store := &ProviderStore{
		path:      os.DevNull,
		Providers: []AIProvider{{Name: "dup"}},
	}

	err := store.Add(AIProvider{Name: "dup"})
	if err == nil {
		t.Fatal("expected error for duplicate, got nil")
	}
}

func TestProviderStore_List(t *testing.T) {
	store := &ProviderStore{
		path:      os.DevNull,
		Providers: []AIProvider{{Name: "a"}, {Name: "b"}},
	}

	list := store.List()
	if len(list) != 2 {
		t.Fatalf("expected 2 providers, got %d", len(list))
	}
}

func TestProviderStore_Delete(t *testing.T) {
	store := &ProviderStore{
		path:      os.DevNull,
		Providers: []AIProvider{{Name: "target", BuiltIn: false}},
	}

	if err := store.Delete("target"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if store.Get("target") != nil {
		t.Error("provider still exists after delete")
	}
}

func TestProviderStore_Delete_BuiltIn(t *testing.T) {
	store := &ProviderStore{
		path:      os.DevNull,
		Providers: []AIProvider{{Name: "builtin", BuiltIn: true}},
	}

	if err := store.Delete("builtin"); err == nil {
		t.Fatal("expected error deleting builtin provider")
	}
}

func TestToSafe_HidesKey(t *testing.T) {
	safe := ToSafe(AIProvider{Name: "test", APIKey: "sk-abc123xyz"})
	if safe.HasKey != true {
		t.Error("HasKey should be true")
	}
	if safe.KeyHint != "sk-a...3xyz" {
		t.Errorf("unexpected key hint: %s", safe.KeyHint)
	}
}

func TestToSafe_EmptyKey(t *testing.T) {
	safe := ToSafe(AIProvider{Name: "test"})
	if safe.HasKey {
		t.Error("HasKey should be false for empty key")
	}
}

func TestNormalizeNvidiaModel(t *testing.T) {
	cases := []struct {
		name  string
		model string
		want  string
	}{
		{"nvidia", "nemotron-3-ultra-550b-a55b", "nvidia/nemotron-3-ultra-550b-a55b"},
		{"nvidia", "nvidia/nemotron-3-ultra-550b-a55b", "nvidia/nemotron-3-ultra-550b-a55b"},
		{"nvidia", "", ""},
		{"github_models", "gpt-4o", "gpt-4o"},
		{"github_models", "nvidia/nemotron-3-ultra-550b-a55b", "nvidia/nemotron-3-ultra-550b-a55b"},
	}
	for _, c := range cases {
		if got := NormalizeNvidiaModel(c.name, c.model); got != c.want {
			t.Errorf("NormalizeNvidiaModel(%q, %q) = %q, want %q", c.name, c.model, got, c.want)
		}
	}
}
