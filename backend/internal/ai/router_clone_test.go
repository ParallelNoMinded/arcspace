package ai

import (
	"testing"

	"arcspace/backend/internal/mcp"
)

func presetTestRouter(t *testing.T) *Router {
	t.Helper()
	ps := mcp.LoadProviders(t.TempDir())
	_ = ps.Add(mcp.AIProvider{Name: "zen", BaseURL: "https://zen.example/v1", Model: "m-zen", APIKey: "k-zen", Enabled: true})
	// Имя — не из встроенных сидов LoadProviders (orx там уже есть).
	_ = ps.Add(mcp.AIProvider{Name: "orx", BaseURL: "https://or.example/v1", Model: "m-or", APIKey: "k-or", Enabled: true})
	router := NewRouter(ps)
	router.SyncFromStore()
	return router
}

func entryModel(t *testing.T, r *Router, name string) string {
	t.Helper()
	p, err := r.GetProvider(name)
	if err != nil {
		t.Fatalf("GetProvider(%s): %v", name, err)
	}
	if len(p.Models()) == 0 {
		t.Fatalf("provider %s has no models", name)
	}
	return p.Models()[0]
}

// TestCloneWithKeysAndModel — оверрайд модели действует только в клоне.
func TestCloneWithKeysAndModel(t *testing.T) {
	router := presetTestRouter(t)

	clone, ok := router.CloneWithKeysAndModel(nil, "zen", "claude-haiku-5-5")
	if !ok {
		t.Fatal("expected clone, got false")
	}
	if got := entryModel(t, clone, "zen"); got != "claude-haiku-5-5" {
		t.Errorf("clone model = %q, want override", got)
	}
	if got := entryModel(t, clone, "orx"); got != "m-or" {
		t.Errorf("other provider changed: %q", got)
	}
	// Глобальный роутер не тронут.
	if got := entryModel(t, router, "zen"); got != "m-zen" {
		t.Errorf("global router model changed: %q", got)
	}
}

// TestCloneWithKeysAndModel_PersonalKey — персональный ключ и оверрайд
// применяются одним проходом (ключ не теряется).
func TestCloneWithKeysAndModel_PersonalKey(t *testing.T) {
	router := presetTestRouter(t)

	clone, ok := router.CloneWithKeysAndModel(map[string]string{"zen": "k-personal"}, "zen", "m-custom")
	if !ok {
		t.Fatal("expected clone, got false")
	}
	if got := entryModel(t, clone, "zen"); got != "m-custom" {
		t.Errorf("clone model = %q, want m-custom", got)
	}
}

// TestCloneWithKeysAndModel_NoMatch — не к кому применить: нет клона.
func TestCloneWithKeysAndModel_NoMatch(t *testing.T) {
	router := presetTestRouter(t)

	if _, ok := router.CloneWithKeysAndModel(nil, "нет-такого", "m"); ok {
		t.Error("unknown provider must not match")
	}
	if _, ok := router.CloneWithKeysAndModel(nil, "", ""); ok {
		t.Error("empty override must not clone")
	}
}
