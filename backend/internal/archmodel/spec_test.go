package archmodel

import (
	"strings"
	"testing"
)

// specModel — модель для проверки экспорта спецификации и файлов агентов.
func specModel() *Model {
	return &Model{
		System:    Node{ID: "system", Name: "Платёжная система", Description: "Приём платежей"},
		Actors:    []Node{{ID: "user", Name: "Пользователь", Description: "Клиент"}},
		Externals: []Node{{ID: "bank", Name: "Банк"}},
		Containers: []Container{
			{ID: "api", Name: "API", Tech: "Go", Kind: KindService, Description: "Приём запросов"},
			{ID: "db", Name: "БД", Tech: "PostgreSQL", Kind: KindDB},
		},
		Relations: []Rel{
			{From: "user", To: "api", Label: "Отправляет запрос", Protocol: "HTTPS"},
			{From: "api", To: "db", Label: "Читает и пишет"},
		},
		Tables: []Table{
			{ID: "orders", Name: "Заказы", Fields: []Field{
				{Name: "id", Type: "uuid", PK: true},
				{Name: "user_id", Type: "uuid", FK: "users"},
			}},
		},
		Operations: []Operation{
			{ID: "create_order", Method: "POST", Path: "/orders", Summary: "Создать заказ", ContainerID: "api"},
		},
		Scenarios: []Scenario{
			{ID: "pay", Name: "Оплата", Steps: []Step{
				{From: "user", To: "api", Label: "POST /pay"},
			}},
		},
	}
}

func TestSpecMarkdown(t *testing.T) {
	md := SpecMarkdown(specModel())
	for _, want := range []string{
		"# Платёжная система",
		"Приём платежей",
		"## Обзор",
		"Акторов: 1",
		"## Участники",
		"Пользователь",
		"Банк",
		"## Контейнеры",
		"| API | сервис | Go |",
		"## Связи",
		"Пользователь → API",
		"[HTTPS]",
		"## Модель данных",
		"### Заказы (`orders`)",
		"| id | uuid | PK |",
		"FK → users",
		"## Операции API",
		"| POST | `/orders` | Создать заказ | API |",
		"## Сценарии",
		"### 1. Оплата",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("spec lacks %q:\n%s", want, md)
		}
	}
}

// Пустая модель — минимальная спецификация без паники.
func TestSpecMarkdownEmpty(t *testing.T) {
	md := SpecMarkdown(&Model{})
	if md == "" {
		t.Fatal("spec must not be empty")
	}
	if !strings.Contains(md, "# Архитектура") {
		t.Errorf("empty spec title unexpected:\n%s", md)
	}
	if SpecMarkdown(nil) != "" {
		t.Error("SpecMarkdown(nil) must be empty")
	}
}

// Детерминизм спецификации.
func TestSpecMarkdownDeterministic(t *testing.T) {
	m := specModel()
	if a, b := SpecMarkdown(m), SpecMarkdown(m); a != b {
		t.Error("SpecMarkdown not deterministic")
	}
}

func TestExportAgentGuides(t *testing.T) {
	g := ExportAgentGuides(specModel())
	if !strings.HasPrefix(g.ClaudeMD, "# CLAUDE.md") {
		t.Errorf("claudeMd header unexpected:\n%s", g.ClaudeMD)
	}
	if !strings.HasPrefix(g.AgentsMD, "# AGENTS.md") {
		t.Errorf("agentsMd header unexpected:\n%s", g.AgentsMD)
	}
	if !strings.HasPrefix(g.CursorRules, "# .cursorrules") {
		t.Errorf("cursorRules header unexpected:\n%s", g.CursorRules)
	}
	for _, want := range []string{"Платёжная система", "## Стек", "Go", "PostgreSQL", "## Сервисы и хранилища", "API", "## Правила"} {
		if !strings.Contains(g.ClaudeMD, want) {
			t.Errorf("claudeMd lacks %q:\n%s", want, g.ClaudeMD)
		}
	}
	// AGENTS.md содержит то же тело.
	if !strings.Contains(g.AgentsMD, "## Стек") {
		t.Errorf("agentsMd lacks stack:\n%s", g.AgentsMD)
	}
	// .cursorrules короче, но содержит стек и сервисы.
	if !strings.Contains(g.CursorRules, "Go") || !strings.Contains(g.CursorRules, "API") {
		t.Errorf("cursorRules lacks stack/services:\n%s", g.CursorRules)
	}
}

// Nil-модель — пустые файлы.
func TestExportAgentGuidesNil(t *testing.T) {
	g := ExportAgentGuides(nil)
	if g.ClaudeMD != "" || g.AgentsMD != "" || g.CursorRules != "" {
		t.Error("nil model must give empty guides")
	}
}

// Детерминизм файлов агентов.
func TestExportAgentGuidesDeterministic(t *testing.T) {
	m := specModel()
	a, b := ExportAgentGuides(m), ExportAgentGuides(m)
	if a.ClaudeMD != b.ClaudeMD || a.AgentsMD != b.AgentsMD || a.CursorRules != b.CursorRules {
		t.Error("agent guides not deterministic")
	}
}

// containerKindLabel: человекочитаемые типы.
func TestContainerKindLabel(t *testing.T) {
	cases := map[string]string{
		KindService: "сервис",
		KindUI:      "интерфейс",
		KindDB:      "БД",
		KindQueue:   "очередь",
		KindCache:   "кэш",
		"":          "—",
		"нечто":     "нечто",
	}
	for in, want := range cases {
		if got := containerKindLabel(in); got != want {
			t.Errorf("containerKindLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
