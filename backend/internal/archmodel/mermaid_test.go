package archmodel

import (
	"strings"
	"testing"
)

// mermaidModel — модель для проверки Mermaid и alt-text по всем вкладкам.
func mermaidModel() *Model {
	m := &Model{
		System:    Node{ID: "system", Name: "Платёжная система"},
		Actors:    []Node{{ID: "user", Name: "Пользователь"}},
		Externals: []Node{{ID: "bank", Name: "Банк"}},
		Containers: []Container{
			{ID: "api", Name: "API", Tech: "Go", Kind: KindService},
			{ID: "db", Name: "БД", Tech: "PostgreSQL", Kind: KindDB},
		},
		Relations: []Rel{
			{From: "user", To: "api", Label: "Отправляет запрос", Protocol: "HTTPS"},
			{From: "api", To: "db", Label: "Читает данные"},
		},
		Components: []Component{
			{ID: "handler", ContainerID: "api", Name: "Обработчик", Tech: "Go"},
			{ID: "repo", ContainerID: "api", Name: "Репозиторий", Tech: "Go"},
		},
		ComponentRelations: []Rel{{From: "handler", To: "repo", Label: "Вызывает"}},
		Tables: []Table{
			{ID: "orders", Name: "Заказы", Fields: []Field{
				{Name: "id", Type: "uuid", PK: true},
				{Name: "user_id", Type: "uuid", FK: "users"},
			}},
			{ID: "users", Name: "Пользователи", Fields: []Field{
				{Name: "id", Type: "uuid", PK: true},
			}},
		},
		Scenarios: []Scenario{
			{ID: "pay", Name: "Оплата", Steps: []Step{
				{From: "user", To: "api", Label: "POST /pay"},
				{From: "api", To: "db", Label: "Сохраняет"},
			}},
		},
	}
	m.C3Container = "api"
	return m
}

// Mermaid для всех вкладок: непустой и с ожидаемыми элементами.
func TestRenderTabMermaid(t *testing.T) {
	m := mermaidModel()
	cases := []struct {
		tab  string
		want []string
	}{
		{"c1", []string{"flowchart TD", "Пользователь", "Платёжная система", "Банк"}},
		{"c2", []string{"flowchart TD", "subgraph", "API", "PostgreSQL"}},
		{"c3", []string{"flowchart TD", "subgraph", "Обработчик", "Репозиторий"}},
		{"deploy", []string{"flowchart TD", "subgraph"}},
		{"er", []string{"erDiagram", "orders", "users", "PK", "FK"}},
		{"sequence", []string{"sequenceDiagram", "participant", "Оплата"}},
		{"dataflow", []string{"flowchart TD"}},
	}
	for _, c := range cases {
		got := RenderTabMermaid(m, c.tab)
		if got == "" {
			t.Errorf("tab %s: empty mermaid", c.tab)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("tab %s: mermaid lacks %q:\n%s", c.tab, w, got)
			}
		}
	}
}

// Неизвестная вкладка — пусто.
func TestRenderTabMermaidUnknown(t *testing.T) {
	if got := RenderTabMermaid(mermaidModel(), "unknown"); got != "" {
		t.Errorf("unknown tab = %q, want empty", got)
	}
}

// Nil-модель не паникует.
func TestRenderTabMermaidNil(t *testing.T) {
	if got := RenderTabMermaid(nil, "c1"); got != "" {
		t.Errorf("nil model = %q, want empty", got)
	}
}

// Alt-text для всех вкладок: непустой и осмысленный.
func TestTabAltText(t *testing.T) {
	m := mermaidModel()
	cases := []struct {
		tab  string
		want []string
	}{
		{"c1", []string{"контекста", "Платёжная система", "Акторов: 1", "внешних систем: 1"}},
		{"c2", []string{"контейнеров", "Контейнеров: 2", "API", "PostgreSQL"}},
		{"c3", []string{"компонентов", "Обработчик", "Репозиторий"}},
		{"deploy", []string{"развёртывания", "Контейнеров: 2"}},
		{"er", []string{"данных", "Таблиц: 2", "Заказы", "Пользователи"}},
		{"sequence", []string{"последовательности", "Сценариев: 1", "Оплата"}},
		{"dataflow", []string{"потоков данных"}},
	}
	for _, c := range cases {
		got := TabAltText(m, c.tab)
		if got == "" {
			t.Errorf("tab %s: empty alt text", c.tab)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("tab %s: alt text lacks %q:\n%s", c.tab, w, got)
			}
		}
	}
}

// Alt-text неизвестной вкладки — пусто.
func TestTabAltTextUnknown(t *testing.T) {
	if got := TabAltText(mermaidModel(), "unknown"); got != "" {
		t.Errorf("unknown tab = %q, want empty", got)
	}
}

// Детерминизм Mermaid и alt-text.
func TestMermaidDeterministic(t *testing.T) {
	m := mermaidModel()
	for _, tab := range []string{"c1", "c2", "c3", "deploy", "er", "sequence"} {
		a, b := RenderTabMermaid(m, tab), RenderTabMermaid(m, tab)
		if a != b {
			t.Errorf("tab %s: mermaid not deterministic", tab)
		}
		aa, bb := TabAltText(m, tab), TabAltText(m, tab)
		if aa != bb {
			t.Errorf("tab %s: alt text not deterministic", tab)
		}
	}
}

// mermaidID: безопасный идентификатор.
func TestMermaidID(t *testing.T) {
	cases := map[string]string{
		"api":         "api",
		"api-gateway": "api_gateway",
		"1service":    "n1service",
		"":            "n",
		"с пробелом":  "s_probelom",
	}
	for in, want := range cases {
		if got := mermaidID(in); got != want {
			t.Errorf("mermaidID(%q) = %q, want %q", in, got, want)
		}
	}
}

// Пустая модель: Mermaid для ER и Sequence пуст (нет данных).
func TestMermaidEmptyModel(t *testing.T) {
	m := &Model{System: Node{ID: "system", Name: "Система"}}
	if got := RenderTabMermaid(m, "er"); got != "" {
		t.Errorf("er on empty model = %q, want empty", got)
	}
	if got := RenderTabMermaid(m, "sequence"); got != "" {
		t.Errorf("sequence on empty model = %q, want empty", got)
	}
	// C1 и C2 рисуются даже для пустой модели.
	if got := RenderTabMermaid(m, "c1"); got == "" {
		t.Error("c1 on empty model must not be empty")
	}
}
