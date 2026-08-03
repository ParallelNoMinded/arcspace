package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"arcspace/backend/internal/mcp"
)

func TestSkillsItemHandler_GetAndPut(t *testing.T) {
	dir := t.TempDir()
	skillDir := filepath.Join(dir, "test-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	origBody := "# test-skill\n\nDescription: demo\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(origBody), 0o644); err != nil {
		t.Fatal(err)
	}
	skill, err := mcp.LoadSkill(skillDir)
	if err != nil {
		t.Fatal(err)
	}
	store := &mcp.SkillStore{SkillsDir: dir, Skills: []*mcp.Skill{skill}}

	h := SkillsItemHandler(store)

	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/fcc/skills/test-skill", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET: expected 200, got %d", rec.Code)
	}
	var got struct {
		Name string `json:"name"`
		Body string `json:"body"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "test-skill" || got.Body != origBody {
		t.Errorf("GET: unexpected payload: %+v", got)
	}

	newBody := "# test-skill\n\nDescription: updated\n\n## Tools\n- name: foo\n"
	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPut, "/api/fcc/skills/test-skill", strings.NewReader(`{"body":`+mustJSON(t, newBody)+`}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	onDisk, err := os.ReadFile(filepath.Join(skillDir, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(onDisk) != newBody {
		t.Errorf("PUT: file not updated")
	}
	if store.Get("test-skill") == nil || !strings.Contains(store.Get("test-skill").SKILL.Description, "updated") {
		t.Errorf("PUT: skill not reloaded in store: %+v", store.Get("test-skill").SKILL)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/fcc/skills/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET missing: expected 404, got %d", rec.Code)
	}
}

func TestMCPItemHandler_Put(t *testing.T) {
	dir := t.TempDir()
	// Сброс глобального состояния MCP между тестами.
	userMCPServersMu = sync.RWMutex{}
	userMCPServersOnce = sync.Once{}
	userMCPServers = []MCPServerEntry{}
	userMCPServersPath = ""

	initial := `[{"name":"srv","url":"https://old.example.com/sse"}]`
	if err := os.WriteFile(filepath.Join(dir, userMCPServersFile), []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	h := MCPItemHandler(dir)

	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPut, "/api/fcc/mcp/srv",
		strings.NewReader(`{"url":"https://new.example.com/sse","config":{"command":"npx","args":["-y","pkg"],"env":{"TOKEN":"abc"}}}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/fcc/mcp/srv", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET: expected 200, got %d", rec.Code)
	}
	var got MCPServerEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://new.example.com/sse" || got.Config == nil || got.Config.Command != "npx" {
		t.Errorf("PUT not applied: %+v", got)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPut, "/api/fcc/mcp/other",
		strings.NewReader(`{"url":"https://x.example.com/sse"}`)))
	if rec.Code != http.StatusNotFound {
		t.Errorf("PUT missing: expected 404, got %d", rec.Code)
	}
}

func mustJSON(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
