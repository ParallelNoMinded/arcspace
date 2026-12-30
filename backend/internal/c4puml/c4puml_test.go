package c4puml

import (
	"strings"
	"testing"
)

func TestCanonID(t *testing.T) {
	cases := map[string]string{
		"API Gateway":   "api_gateway",
		"api_gateway":   "api_gateway",
		"API-Сервис":    "api_servis",
		"  Платежи  ":   "platezhi",
		"user-service":  "user_service",
		"":              "",
		"!!!":           "",
		"Склад №1":      "sklad_1",
	}
	for in, want := range cases {
		if got := CanonID(in); got != want {
			t.Errorf("CanonID(%q) = %q, want %q", in, got, want)
		}
	}
	// Идемпотентность: повторное применение не меняет результат.
	if a, b := CanonID("API Gateway"), CanonID(CanonID("API Gateway")); a != b {
		t.Errorf("CanonID not idempotent: %q vs %q", a, b)
	}
}

func TestC4Kind(t *testing.T) {
	cases := []struct {
		macro string
		kind  string
		db    bool
		queue bool
	}{
		{"Person", KindActor, false, false},
		{"System_Ext", KindExternal, false, false},
		{"System_Boundary", KindBoundary, false, false},
		{"Deployment_Node", KindNode, false, false},
		{"System", KindSystem, false, false},
		{"Container", KindContainer, false, false},
		{"ContainerDb", KindContainer, true, false},
		{"ContainerQueue", KindContainer, false, true},
		{"Component", KindComponent, false, false},
		{"Unknown_Macro", "", false, false},
	}
	for _, c := range cases {
		kind, db, queue := c4Kind(c.macro)
		if kind != c.kind || db != c.db || queue != c.queue {
			t.Errorf("c4Kind(%q) = (%q, %v, %v), want (%q, %v, %v)",
				c.macro, kind, db, queue, c.kind, c.db, c.queue)
		}
	}
}

func TestParseC4ElementsAndRels(t *testing.T) {
	code := `@startuml
!include <C4/C4_Container>
Person(user, "Пользователь")
System_Boundary(sys, "Система") {
  Container(api, "API", "Go")
  ContainerDb(db, "БД", "PostgreSQL")
}
Rel(user, api, "HTTPS")
Rel(api, db, "SQL")
@enduml`
	d := ParseC4(code)
	if !d.Present {
		t.Error("diagram must be present")
	}
	if len(d.Elems) < 4 {
		t.Fatalf("elems = %d, want >= 4", len(d.Elems))
	}
	if len(d.Rels) != 2 {
		t.Fatalf("rels = %d, want 2", len(d.Rels))
	}
	// Ищем контейнер api и проверяем вид.
	found := false
	for _, e := range d.Elems {
		if e.ID == "api" {
			found = true
			if e.Kind != KindContainer {
				t.Errorf("api kind = %q, want container", e.Kind)
			}
		}
	}
	if !found {
		t.Error("container api not parsed")
	}
}

func TestParseC4Empty(t *testing.T) {
	d := ParseC4("   ")
	if d.Present {
		t.Error("empty code must not be present")
	}
	if len(d.Elems) != 0 || len(d.Rels) != 0 {
		t.Errorf("empty code must give empty diagram: %+v", d)
	}
}

func TestParseSequenceParticipantsAndMessages(t *testing.T) {
	code := `@startuml
actor user as "Пользователь"
participant api as "API"
user -> api: GET /api/v1/orders
api --> user: 200 OK
@enduml`
	s := ParseSequence(code)
	if !s.Present {
		t.Error("sequence must be present")
	}
	if len(s.Msgs) != 2 {
		t.Fatalf("messages = %d, want 2", len(s.Msgs))
	}
	if s.Msgs[0][0] != "user" || s.Msgs[0][1] != "api" {
		t.Errorf("msg[0] = %v, want [user api]", s.Msgs[0])
	}
	// Участники объявлены.
	ids := map[string]bool{}
	for _, p := range s.Participants {
		ids[p.ID] = true
	}
	if !ids["user"] || !ids["api"] {
		t.Errorf("participants = %v, want user and api", ids)
	}
	// Эндпоинт из сообщения нормализован.
	if len(s.Endpoints) == 0 {
		t.Error("endpoints must be extracted from HTTP verb in message")
	}
}

func TestParseSequenceEmpty(t *testing.T) {
	s := ParseSequence("")
	if s.Present {
		t.Error("empty code must not be present")
	}
}

func TestNormEndpointPath(t *testing.T) {
	cases := map[string]string{
		"/api/v1/Documents/{docId}/": "/documents/{}",
		"/api/v1/orders":             "/orders",
		"/orders/{id}":               "/orders/{}",
		"/users/:id":                 "/users/{}",
		"/api/orders/":               "/orders",
		"":                           "/",
	}
	for in, want := range cases {
		if got := NormEndpointPath(in); got != want {
			t.Errorf("NormEndpointPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIdentStem(t *testing.T) {
	// Множественное число отсекается: users → user.
	if a, b := IdentStem("users"), IdentStem("user"); a != b {
		t.Errorf("IdentStem(users)=%q != IdentStem(user)=%q", a, b)
	}
	// Разные слова дают разные основы.
	if IdentStem("orders") == IdentStem("users") {
		t.Error("different words must give different stems")
	}
}

func TestSortedKeys(t *testing.T) {
	got := sortedKeys(map[string]bool{"b": true, "a": true, "c": true})
	if len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Errorf("sortedKeys = %v, want [a b c]", got)
	}
	if len(sortedKeys(map[string]bool{})) != 0 {
		t.Error("empty map must give empty slice")
	}
}

func TestParseER(t *testing.T) {
	code := `@startuml
entity users {
  * id : uuid
  name : varchar
}
entity orders {
  * id : uuid
  user_id : uuid
}
users ||--o{ orders
@enduml`
	er := ParseER(code)
	if len(er.Tables) < 2 {
		t.Fatalf("tables = %d, want >= 2", len(er.Tables))
	}
	// Ключи таблицы: основы имён для сопоставления с FK и ресурсами API.
	keys := ERTableKeys(er.Tables[0])
	if len(keys) == 0 {
		t.Error("ERTableKeys must not be empty")
	}
	_ = strings.TrimSpace
}
