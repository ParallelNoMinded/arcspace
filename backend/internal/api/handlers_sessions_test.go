package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClaudeMdHandler_ListGetPut(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules", "architecture.md"), []byte("# Architecture"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := ClaudeMdHandler(dir)

	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/agent/claude-md", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d", rec.Code)
	}
	var files []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &files); err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name != "rules/architecture.md" {
		t.Errorf("list: unexpected files %+v", files)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/agent/claude-md/rules/architecture.md", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("get: expected 200, got %d", rec.Code)
	}
	var got struct {
		Name string `json:"name"`
		Body string `json:"body"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Body != "# Architecture" {
		t.Errorf("get: unexpected body %q", got.Body)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPut, "/api/agent/claude-md/rules/architecture.md",
		strings.NewReader(`{"body":"# Architecture v2"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("put: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	onDisk, err := os.ReadFile(filepath.Join(dir, "rules", "architecture.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(onDisk) != "# Architecture v2" {
		t.Errorf("put: file not updated")
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPut, "/api/agent/claude-md/commands/new.md",
		strings.NewReader(`{"body":"# New command"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("put new file: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "commands", "new.md")); err != nil {
		t.Errorf("put new file: not created: %v", err)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodDelete, "/api/agent/claude-md/commands/new.md", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "commands", "new.md")); !os.IsNotExist(err) {
		t.Errorf("delete: file still exists: %v", err)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodDelete, "/api/agent/claude-md/commands/new.md", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("delete missing: expected 404, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/agent/claude-md/commands/new.md", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("get after delete: expected 404, got %d", rec.Code)
	}
}

func TestClaudeMdHandler_TraversalRejected(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "safe.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := ClaudeMdHandler(dir)

	for _, target := range []string{
		"/api/agent/claude-md/../escape.md",
		"/api/agent/claude-md/..%2fescape.md",
		"/api/agent/claude-md/sub/../../escape.md",
	} {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("traversal GET %s: expected 400, got %d", target, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPut, "/api/agent/claude-md/../escape.md",
		strings.NewReader(`{"body":"x"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("traversal PUT: expected 400, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/agent/claude-md/not-md.txt", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("non-md: expected 400, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/agent/claude-md/safe.md", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("safe get: expected 200, got %d", rec.Code)
	}
}
