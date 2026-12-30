package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arcspace/backend/internal/archmodel"
)

// exportModel — модель для проверки эндпоинтов волны F.
func exportModel() *archmodel.Model {
	return &archmodel.Model{
		System:    archmodel.Node{ID: "system", Name: "Платёжная система"},
		Actors:    []archmodel.Node{{ID: "user", Name: "Пользователь"}},
		Externals: []archmodel.Node{{ID: "bank", Name: "Банк"}},
		Containers: []archmodel.Container{
			{ID: "api", Name: "API", Tech: "Go", Kind: archmodel.KindService},
			{ID: "db", Name: "БД", Tech: "PostgreSQL", Kind: archmodel.KindDB},
		},
		Relations: []archmodel.Rel{
			{From: "user", To: "api", Label: "Отправляет запрос", Protocol: "HTTPS"},
			{From: "api", To: "db", Label: "Читает и пишет"},
		},
		Tables: []archmodel.Table{
			{ID: "orders", Name: "Заказы", Fields: []archmodel.Field{{Name: "id", Type: "uuid", PK: true}}},
		},
		Operations: []archmodel.Operation{
			{ID: "create_order", Method: "POST", Path: "/orders", Summary: "Создать заказ", ContainerID: "api", Tables: []string{"orders"}},
		},
		Scenarios: []archmodel.Scenario{
			{ID: "pay", Name: "Оплата", Steps: []archmodel.Step{{From: "user", To: "api", Label: "POST /pay"}}},
		},
	}
}

// Метод не GET — 405.
func TestArchExportMethodNotAllowed(t *testing.T) {
	h := &ProjectHandler{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/projects/p1/spec.md", nil)
	h.handleSpec(rec, req, "p1")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("spec.md POST = %d, want 405", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/p1/agent-guides", nil)
	h.handleAgentGuides(rec, req, "p1")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("agent-guides POST = %d, want 405", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/p1/lld/api", nil)
	h.handleLLD(rec, req, "p1", "api")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("lld POST = %d, want 405", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/p1/mermaid/c1", nil)
	h.handleTabMermaid(rec, req, "p1", "c1")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("mermaid POST = %d, want 405", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/p1/alttext/c1", nil)
	h.handleTabAltText(rec, req, "p1", "c1")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("alttext POST = %d, want 405", rec.Code)
	}
}

// Спецификация из модели: Markdown с ключевыми разделами.
func TestSpecMarkdownFromModel(t *testing.T) {
	md := archmodel.SpecMarkdown(exportModel())
	for _, want := range []string{"# Платёжная система", "## Контейнеры", "## Операции API", "## Сценарии"} {
		if !strings.Contains(md, want) {
			t.Errorf("spec lacks %q", want)
		}
	}
}

// Файлы агентов из модели: три файла, JSON-ответ.
func TestAgentGuidesFromModel(t *testing.T) {
	g := archmodel.ExportAgentGuides(exportModel())
	if !strings.HasPrefix(g.ClaudeMD, "# CLAUDE.md") || !strings.HasPrefix(g.AgentsMD, "# AGENTS.md") || !strings.HasPrefix(g.CursorRules, "# .cursorrules") {
		t.Error("agent guides headers unexpected")
	}
	// JSON-сериализация для эндпоинта.
	b, err := json.Marshal(g)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out map[string]string
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, k := range []string{"claudeMd", "agentsMd", "cursorRules"} {
		if out[k] == "" {
			t.Errorf("json key %q is empty", k)
		}
	}
}

// LLD контейнера: контроллеры, сервисы, репозитории.
func TestLLDFromModel(t *testing.T) {
	lld, ok := exportModel().BuildLLD("api")
	if !ok {
		t.Fatal("BuildLLD(api) not found")
	}
	if len(lld.Controllers) != 1 || lld.Controllers[0].ID != "create_order" {
		t.Errorf("controllers = %+v", lld.Controllers)
	}
	if len(lld.Repositories) != 1 || lld.Repositories[0].Table != "orders" {
		t.Errorf("repositories = %+v", lld.Repositories)
	}
}

// Mermaid и alt-text по вкладкам.
func TestTabMermaidAndAltText(t *testing.T) {
	m := exportModel()
	for _, tab := range []string{"c1", "c2", "c3", "deploy", "er", "sequence"} {
		if code := archmodel.RenderTabMermaid(m, tab); code == "" {
			t.Errorf("tab %s: empty mermaid", tab)
		}
		if text := archmodel.TabAltText(m, tab); text == "" {
			t.Errorf("tab %s: empty alt text", tab)
		}
	}
}
