package gitlabx

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewClient(t *testing.T) {
	c := NewClient("https://gitlab.example.com/", "tok", nil)
	if c.BaseURL != "https://gitlab.example.com" {
		t.Errorf("BaseURL = %q, want without trailing slash", c.BaseURL)
	}
	if c.Token != "tok" {
		t.Errorf("Token = %q, want tok", c.Token)
	}
	if c.HTTP == nil {
		t.Error("HTTP client must not be nil")
	}
}

// Do отправляет PRIVATE-TOKEN и возвращает тело ответа.
func TestDoSuccess(t *testing.T) {
	var gotToken, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("PRIVATE-TOKEN")
		gotPath = r.URL.Path
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "secret-token", srv.Client())
	body, err := c.Do(context.Background(), http.MethodGet, "/projects", nil)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if gotToken != "secret-token" {
		t.Errorf("PRIVATE-TOKEN = %q, want secret-token", gotToken)
	}
	if gotPath != "/api/v4/projects" {
		t.Errorf("path = %q, want /api/v4/projects", gotPath)
	}
	if string(body) != `{"ok":true}` {
		t.Errorf("body = %s", body)
	}
}

// Do на 4xx возвращает HTTPError со статусом.
func TestDoHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"message":"404 Not found"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok", srv.Client())
	_, err := c.Do(context.Background(), http.MethodGet, "/projects/1", nil)
	if err == nil {
		t.Fatal("expected error on 404")
	}
	if !NotFound(err) {
		t.Errorf("NotFound(err) = false, want true: %v", err)
	}
	var httpErr *HTTPError
	if !strings.Contains(err.Error(), "HTTP 404") {
		t.Errorf("error = %v, want HTTP 404", err)
	}
	_ = httpErr
}

// NotFound на 403 — false (создание разрешено только при точном 404).
func TestNotFoundFalseOn403(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok", srv.Client())
	_, err := c.Do(context.Background(), http.MethodGet, "/projects", nil)
	if err == nil {
		t.Fatal("expected error on 403")
	}
	if NotFound(err) {
		t.Error("NotFound(403) must be false")
	}
}

func TestResolveNamespace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"id":7,"path":"arch","full_path":"arch"},{"id":9,"path":"other","full_path":"other"}]`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok", srv.Client())
	id, err := c.ResolveNamespace(context.Background(), "arch")
	if err != nil {
		t.Fatalf("ResolveNamespace: %v", err)
	}
	if id != 7 {
		t.Errorf("id = %d, want 7", id)
	}
}

// Пустой список неймспейсов — ошибка.
func TestResolveNamespaceNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok", srv.Client())
	if _, err := c.ResolveNamespace(context.Background(), "nope"); err == nil {
		t.Error("empty namespace list must return an error")
	}
}

func TestCreateProject(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotBody)
		w.Write([]byte(`{"id":42,"web_url":"https://gitlab.example.com/arch/proj"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok", srv.Client())
	p, err := c.CreateProject(context.Background(), "Проект", "proj", 7)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if p.ID != 42 {
		t.Errorf("ID = %d, want 42", p.ID)
	}
	if p.WebURL == "" {
		t.Error("WebURL must not be empty")
	}
	if gotBody["visibility"] != "internal" {
		t.Errorf("visibility = %v, want internal", gotBody["visibility"])
	}
	if gotBody["default_branch"] != "main" {
		t.Errorf("default_branch = %v, want main", gotBody["default_branch"])
	}
}

// Ответ без id — ошибка.
func TestCreateProjectNoID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"message":"oops"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok", srv.Client())
	if _, err := c.CreateProject(context.Background(), "P", "p", 0); err == nil {
		t.Error("response without id must return an error")
	}
}

func TestCommitFiles(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotBody)
		w.Write([]byte(`{"id":"abc"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok", srv.Client())
	n, err := c.CommitFiles(context.Background(), 42, "msg", []File{
		{Path: "README.md", Content: "# Привет"},
		{Path: "logo.png", Content: "base64data", Binary: true},
	})
	if err != nil {
		t.Fatalf("CommitFiles: %v", err)
	}
	if n != 2 {
		t.Errorf("files = %d, want 2", n)
	}
	if gotBody["branch"] != "main" {
		t.Errorf("branch = %v, want main", gotBody["branch"])
	}
	actions, _ := gotBody["actions"].([]any)
	if len(actions) != 2 {
		t.Fatalf("actions = %d, want 2", len(actions))
	}
	// Бинарный файл кодируется base64.
	second, _ := actions[1].(map[string]any)
	if second["encoding"] != "base64" {
		t.Errorf("binary encoding = %v, want base64", second["encoding"])
	}
}

// Пустой список файлов — ошибка без запроса к GitLab.
func TestCommitFilesEmpty(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "tok", nil)
	if _, err := c.CommitFiles(context.Background(), 1, "msg", nil); err == nil {
		t.Error("empty file list must return an error")
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("abcdef", 3); got != "abc…" {
		t.Errorf("truncate = %q, want abc…", got)
	}
	if got := truncate("abc", 10); got != "abc" {
		t.Errorf("truncate(short) = %q, want abc", got)
	}
}
