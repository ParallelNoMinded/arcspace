package archmodel

import (
	"strings"
	"testing"
)

func TestCompNameKey(t *testing.T) {
	if got := CompNameKey("API Gateway"); got != "apigateway" {
		t.Errorf("CompNameKey = %q, want apigateway", got)
	}
	if got := CompNameKey("Сервис-платежей"); got != "сервисплатежей" {
		t.Errorf("CompNameKey = %q, want сервисплатежей", got)
	}
	if got := CompNameKey("  "); got != "" {
		t.Errorf("CompNameKey(space) = %q, want empty", got)
	}
}

func TestOpenAPIType(t *testing.T) {
	cases := []struct {
		sql    string
		typ    string
		format string
	}{
		{"uuid", "string", "uuid"},
		{"timestamp", "string", "date-time"},
		{"date", "string", "date"},
		{"boolean", "boolean", ""},
		{"integer", "integer", ""},
		{"serial", "integer", ""},
		{"numeric", "number", ""},
		{"decimal", "number", ""},
		{"jsonb", "object", ""},
		{"varchar", "string", ""},
	}
	for _, c := range cases {
		typ, format := openAPIType(c.sql)
		if typ != c.typ || format != c.format {
			t.Errorf("openAPIType(%q) = (%q, %q), want (%q, %q)", c.sql, typ, format, c.typ, c.format)
		}
	}
}

func TestYq(t *testing.T) {
	if got := yq("простой"); got != `"простой"` {
		t.Errorf("yq = %q, want \"простой\"", got)
	}
	// Кавычки экранируются.
	if got := yq(`a "b"`); got != `"a \"b\""` {
		t.Errorf("yq(quotes) = %q", got)
	}
}

func TestSchemaName(t *testing.T) {
	if got := schemaName(Table{ID: "order_items"}); got != "OrderItems" {
		t.Errorf("schemaName = %q, want OrderItems", got)
	}
	if got := schemaName(Table{ID: "users"}); got != "Users" {
		t.Errorf("schemaName = %q, want Users", got)
	}
}

// DropContainerClones убирает «компоненты», которые на деле — контейнеры модели.
func TestDropContainerClones(t *testing.T) {
	m := &Model{
		Containers: []Container{
			{ID: "api", Name: "API"},
			{ID: "billing", Name: "Биллинг"},
		},
	}
	target := Container{ID: "api", Name: "API"}
	comps := []Component{
		{ID: "billing", Name: "Биллинг"},   // клон контейнера по id
		{ID: "pay", Name: "Биллинг"},        // клон по названию
		{ID: "orders", Name: "Заказы"},      // настоящий компонент
	}
	kept, _ := DropContainerClones(m, target, comps, nil)
	if len(kept) != 1 {
		t.Fatalf("kept = %d, want 1 (только настоящий компонент)", len(kept))
	}
	if kept[0].ID != "orders" {
		t.Errorf("kept[0].ID = %q, want orders", kept[0].ID)
	}
}

// DropComponentsOf убирает компоненты указанного контейнера.
func TestDropComponentsOf(t *testing.T) {
	m := &Model{
		Containers: []Container{{ID: "api", Name: "API"}, {ID: "billing", Name: "Биллинг"}},
		Components: []Component{
			{ID: "c1", ContainerID: "api", Name: "C1"},
			{ID: "c2", ContainerID: "billing", Name: "C2"},
		},
	}
	if !DropComponentsOf(m, "api") {
		t.Error("DropComponentsOf must report change")
	}
	for _, c := range m.Components {
		if c.ContainerID == "api" {
			t.Errorf("component %q of api must be dropped", c.ID)
		}
	}
	if len(m.Components) != 1 {
		t.Errorf("components = %d, want 1", len(m.Components))
	}
	// Повторный вызов — изменений нет.
	if DropComponentsOf(m, "api") {
		t.Error("second DropComponentsOf must report no change")
	}
}

// RenderAPISpec строит OpenAPI из операций модели.
func TestRenderAPISpec(t *testing.T) {
	m := &Model{
		System: Node{ID: "system", Name: "Система"},
		Operations: []Operation{
			{ID: "op1", Method: "GET", Path: "/orders", Summary: "Список заказов"},
		},
	}
	spec := RenderAPISpec(m)
	if !strings.Contains(spec, "openapi:") {
		t.Errorf("spec must contain openapi version:\n%s", spec)
	}
	if !strings.Contains(spec, "/orders") {
		t.Errorf("spec must contain path /orders:\n%s", spec)
	}
}
