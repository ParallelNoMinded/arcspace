package pumltext

import (
	"strings"
	"testing"
)

func TestLooksLikeOpenAPIYAML(t *testing.T) {
	cases := map[string]bool{
		"openapi: 3.0.0\npaths: {}":       true,
		"---\nopenapi: 3.0.0":             true,
		"# комментарий\nopenapi: 3.0.0":   true,
		"  \n\nopenapi: 3.0.0":            true,
		"@startuml\nContainer(a)":         false,
		"":                                false,
		"paths: {}":                       false,
	}
	for in, want := range cases {
		if got := LooksLikeOpenAPIYAML(in); got != want {
			t.Errorf("LooksLikeOpenAPIYAML(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestCleanPumlCode(t *testing.T) {
	cases := map[string]string{
		"  @startuml\nA\n@enduml  ":       "@startuml\nA\n@enduml",
		"```puml\n@startuml\nA\n@enduml\n```": "@startuml\nA\n@enduml",
		"```plantuml\n@startuml\nA\n@enduml\n```": "@startuml\nA\n@enduml",
		"```\n@startuml\nA\n@enduml\n```": "@startuml\nA\n@enduml",
	}
	for in, want := range cases {
		if got := CleanPumlCode(in); got != want {
			t.Errorf("CleanPumlCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEnsurePumlWrapping(t *testing.T) {
	// Без @startuml/@enduml — оборачивается.
	got := EnsurePumlWrapping("Container(a)")
	if !strings.HasPrefix(got, "@startuml") || !strings.HasSuffix(got, "@enduml") {
		t.Errorf("must wrap: %q", got)
	}
	// Уже обёрнутый — не меняется.
	already := "@startuml\nContainer(a)\n@enduml"
	if got := EnsurePumlWrapping(already); got != already {
		t.Errorf("already wrapped changed: %q", got)
	}
	// OpenAPI YAML не оборачивается.
	yaml := "openapi: 3.0.0\npaths: {}"
	if got := EnsurePumlWrapping(yaml); got != yaml {
		t.Errorf("yaml must not be wrapped: %q", got)
	}
	// Фенсы снимаются.
	if got := EnsurePumlWrapping("```puml\nContainer(a)\n```"); strings.Contains(got, "```") {
		t.Errorf("fences must be stripped: %q", got)
	}
}

func TestStripPumlWrapping(t *testing.T) {
	// YAML внутри @startuml/@enduml — обёртка снимается.
	got := StripPumlWrapping("@startuml\nopenapi: 3.0.0\npaths: {}\n@enduml")
	if !strings.Contains(got, "openapi: 3.0.0") || strings.Contains(got, "@startuml") {
		t.Errorf("wrapping must be stripped: %q", got)
	}
	// Только @startuml без перевода строки — пусто.
	if got := StripPumlWrapping("@startuml"); got != "" {
		t.Errorf("bare @startuml = %q, want empty", got)
	}
}

func TestExtractJSONStringLenient(t *testing.T) {
	// Обычная строка.
	raw := `{"pumlCode":"@startuml\nA\n@enduml","summary":"ok"}`
	got, ok := ExtractJSONStringLenient(raw, "pumlCode")
	if !ok || got != "@startuml\nA\n@enduml" {
		t.Errorf("got = %q, ok = %v", got, ok)
	}
	// Сырой перевод строки внутри значения — превращается в \n.
	raw2 := "{\"pumlCode\":\"@startuml\nA\n@enduml\"}"
	got, ok = ExtractJSONStringLenient(raw2, "pumlCode")
	if !ok || !strings.Contains(got, "@startuml") {
		t.Errorf("raw newline: got = %q, ok = %v", got, ok)
	}
	// Ключа нет.
	if _, ok := ExtractJSONStringLenient(raw, "нет"); ok {
		t.Error("missing key must return false")
	}
	// Оборванный JSON — false.
	if _, ok := ExtractJSONStringLenient(`{"pumlCode":"@startuml`, "pumlCode"); ok {
		t.Error("truncated json must return false")
	}
	// Не строка после ключа.
	if _, ok := ExtractJSONStringLenient(`{"pumlCode":123}`, "pumlCode"); ok {
		t.Error("non-string value must return false")
	}
}

func TestParseC4Lenient(t *testing.T) {
	raw := `{"pumlCode":"@startuml\nA\n@enduml","openapiSpec":"openapi: 3.0.0","summary":"Сводка"}`
	f, ok := ParseC4Lenient(raw)
	if !ok {
		t.Fatal("ParseC4Lenient must find fields")
	}
	if f.PumlCode == "" || f.OpenAPISpec == "" || f.Summary != "Сводка" {
		t.Errorf("fields = %+v", f)
	}
	// Нет полей — false.
	if _, ok := ParseC4Lenient("просто текст"); ok {
		t.Error("no fields must return false")
	}
}
