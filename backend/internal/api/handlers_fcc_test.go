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

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/vault"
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

// TestProvidersHandler_PostInvalidName — имя с пробелом обязано дать 400// БЕЗ создания сиротской записи стора (регрессия: раньше был 201,
// а vault молча отвергал имя — карточка «ключ есть», строки в vault нет).
func TestProvidersHandler_PostInvalidName(t *testing.T) {
	ps := mcp.LoadProviders(t.TempDir())
	router := ai.NewRouter(ps)
	vlt := vault.Load(nil)
	h := ProvidersHandler(ps, router, vlt)

	body := `{"name":"Bad Name","baseUrl":"https://api.example.com/v1","model":"m","apiKey":"sk-test-key-123"}`
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/api/fcc/providers", strings.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if ps.Get("Bad Name") != nil {
		t.Fatal("orphan provider record created for invalid name")
	}

	valid := `{"name":"good-name","baseUrl":"https://api.example.com/v1","model":"m","apiKey":"sk-test-key-123"}`
	rec2 := httptest.NewRecorder()
	h(rec2, httptest.NewRequest(http.MethodPost, "/api/fcc/providers", strings.NewReader(valid)))
	if rec2.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec2.Code, rec2.Body.String())
	}
	if ps.Get("good-name") == nil {
		t.Fatal("valid provider was not created")
	}
}

// TestVaultKeyItemHandler_PutInvalidName — личный ключ с пробелом в имени
// провайдера обязан дать 400 с текстом правила, а не тихую ошибку.
func TestVaultKeyItemHandler_PutInvalidName(t *testing.T) {
	vlt := vault.Load(nil)
	h := VaultKeyItemHandler(vlt)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/vault/keys/Bad%20Name",
		strings.NewReader(`{"apiKey":"sk-test-key-123"}`))
	h(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "invalid provider name") {
		t.Fatalf("error should explain the rule, got: %s", rec.Body.String())
	}
}

// TestProvidersAPIKind_PostPatch — apiKind принимается в POST/PATCH,
// мусор отвергается 400, регистр нормализуется.
func TestProvidersAPIKind_PostPatch(t *testing.T) {
	ps := mcp.LoadProviders(t.TempDir())
	router := ai.NewRouter(ps)
	vlt := vault.Load(nil)
	post := ProvidersHandler(ps, router, vlt)
	item := ProvidersItemHandler(ps, router, vlt)

	bad := `{"name":"kind-bad","baseUrl":"https://api.example.com/v1","model":"m","apiKey":"sk-test-key-123","apiKind":"grpc"}`
	rec := httptest.NewRecorder()
	post(rec, httptest.NewRequest(http.MethodPost, "/api/fcc/providers", strings.NewReader(bad)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad apiKind status = %d, want 400: %s", rec.Code, rec.Body.String())
	}

	ok := `{"name":"kind-ok","baseUrl":"https://api.example.com/v1","model":"m","apiKey":"sk-test-key-123","apiKind":"Responses"}`
	rec2 := httptest.NewRecorder()
	post(rec2, httptest.NewRequest(http.MethodPost, "/api/fcc/providers", strings.NewReader(ok)))
	if rec2.Code != http.StatusCreated {
		t.Fatalf("post status = %d, want 201: %s", rec2.Code, rec2.Body.String())
	}
	if got := ps.Get("kind-ok"); got == nil || got.APIKind != "responses" {
		t.Fatalf("apiKind not stored normalized, got %+v", got)
	}

	patchBad := httptest.NewRecorder()
	patchBadReq := httptest.NewRequest(http.MethodPatch, "/api/fcc/providers/kind-ok",
		strings.NewReader(`{"apiKind":"soap"}`))
	item(patchBad, patchBadReq)
	if patchBad.Code != http.StatusBadRequest {
		t.Fatalf("patch bad apiKind status = %d, want 400", patchBad.Code)
	}

	patch := httptest.NewRecorder()
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/fcc/providers/kind-ok",
		strings.NewReader(`{"apiKind":"messages"}`))
	item(patch, patchReq)
	if patch.Code != http.StatusOK {
		t.Fatalf("patch status = %d, want 200: %s", patch.Code, patch.Body.String())
	}
	if got := ps.Get("kind-ok"); got == nil || got.APIKind != "messages" {
		t.Fatalf("patched apiKind not stored, got %+v", got)
	}
}

// TestProvidersModel_Trimmed — модель и baseURL с пробелами по краям
// (copy-paste) обязаны сохраняться подрезанными: иначе upstream отвечает
// 400 "Model is unavailable", а в UI пробел не виден.
func TestProvidersModel_Trimmed(t *testing.T) {
	ps := mcp.LoadProviders(t.TempDir())
	router := ai.NewRouter(ps)
	vlt := vault.Load(nil)
	post := ProvidersHandler(ps, router, vlt)
	item := ProvidersItemHandler(ps, router, vlt)

	body := `{"name":"trim-me","baseUrl":"https://api.example.com/v1  ","model":"  m-1 ","apiKey":"sk-test-key-123"}`
	rec := httptest.NewRecorder()
	post(rec, httptest.NewRequest(http.MethodPost, "/api/fcc/providers", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("post status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	if got := ps.Get("trim-me"); got == nil || got.Model != "m-1" || got.BaseURL != "https://api.example.com/v1" {
		t.Fatalf("post values not trimmed, got %+v", got)
	}

	patchRec := httptest.NewRecorder()
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/fcc/providers/trim-me",
		strings.NewReader(`{"model":"\tm-2\n"}`))
	item(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch status = %d, want 200: %s", patchRec.Code, patchRec.Body.String())
	}
	if got := ps.Get("trim-me"); got == nil || got.Model != "m-2" {
		t.Fatalf("patched model not trimmed, got %+v", got)
	}
}
