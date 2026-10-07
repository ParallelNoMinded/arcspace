package api

import (
	"context"
	"strings"
	"testing"
)

func TestParseC4Response_RawPlantUML(t *testing.T) {
	raw := "@startuml\n!include <C4/C4_Container>\nContainer(a, \"App\", \"Go\")\n@enduml"
	d := parseC4Response(context.Background(), raw)
	if d == nil {
		t.Fatal("expected diagram for raw PlantUML, got nil")
	}
	if !strings.HasPrefix(d.PumlCode, "@startuml") || !strings.Contains(d.PumlCode, "C4_Container") {
		t.Fatalf("pumlCode lost content: %q", d.PumlCode)
	}
}

func TestParseC4Response_JSON(t *testing.T) {
	d := parseC4Response(context.Background(), `{"pumlCode":"@startuml\nContainer(a, \"App\")\n@enduml","summary":"ok"}`)
	if d == nil {
		t.Fatal("expected diagram for JSON, got nil")
	}
	if d.Summary != "ok" {
		t.Fatalf("summary not parsed: %q", d.Summary)
	}
}

func TestParseC4Response_Garbage(t *testing.T) {
	if d := parseC4Response(context.Background(), "this is not puml and not json"); d != nil {
		t.Fatalf("expected nil for garbage, got %+v", d)
	}
}

func TestParseC4Response_BareOpenAPIYAML(t *testing.T) {
	raw := "openapi: 3.0.3\ninfo:\n  title: Test API\n  version: 1.0.0\npaths:\n  /users:\n    get:\n      summary: List users"
	d := parseC4Response(context.Background(), raw)
	if d == nil {
		t.Fatal("expected diagram for bare OpenAPI YAML, got nil")
	}
	if d.OpenAPISpec == "" {
		t.Fatal("openapiSpec not set for bare YAML response")
	}
	if d.PumlCode != "" {
		t.Fatalf("pumlCode should be empty for YAML response, got %q", d.PumlCode)
	}
	if !strings.HasPrefix(d.OpenAPISpec, "openapi:") {
		t.Fatalf("openapiSpec lost content: %q", d.OpenAPISpec)
	}
}

func TestParseC4Response_YAMLInPumlCode(t *testing.T) {
	raw := `{"pumlCode":"openapi: 3.0.3\ninfo:\n  title: Test API\npaths: {}","summary":"ok"}`
	d := parseC4Response(context.Background(), raw)
	if d == nil {
		t.Fatal("expected diagram, got nil")
	}
	if d.OpenAPISpec == "" {
		t.Fatalf("YAML in pumlCode should be moved to openapiSpec, got %+v", d)
	}
	if d.PumlCode != "" {
		t.Fatalf("pumlCode should be cleared after YAML move, got %q", d.PumlCode)
	}
	if d.Summary != "ok" {
		t.Fatalf("summary not parsed: %q", d.Summary)
	}
}

func TestParseC4Response_YAMLWrappedInStartuml(t *testing.T) {
	raw := `{"pumlCode":"@startuml\nopenapi: 3.0.3\ninfo:\n  title: Test API\npaths: {}\n@enduml","summary":"ok"}`
	d := parseC4Response(context.Background(), raw)
	if d == nil {
		t.Fatal("expected diagram, got nil")
	}
	if d.OpenAPISpec == "" {
		t.Fatalf("wrapped YAML should be unwrapped into openapiSpec, got %+v", d)
	}
	if strings.Contains(d.OpenAPISpec, "@startuml") || strings.Contains(d.OpenAPISpec, "@enduml") {
		t.Fatalf("openapiSpec still contains PlantUML wrapper: %q", d.OpenAPISpec)
	}
}

func TestParseC4Response_JSONOpenAPISpec(t *testing.T) {
	raw := `{"openapiSpec":"openapi: 3.0.3\ninfo:\n  title: T\npaths: {}","summary":"ok"}`
	d := parseC4Response(context.Background(), raw)
	if d == nil {
		t.Fatal("expected diagram, got nil")
	}
	if d.OpenAPISpec == "" || strings.Contains(d.OpenAPISpec, "```") {
		t.Fatalf("openapiSpec should be clean YAML, got %q", d.OpenAPISpec)
	}
}

func TestParseC4Response_PlantUMLStillWrapped(t *testing.T) {
	raw := `{"pumlCode":"Container(a, \"App\", \"Go\")","summary":"ok"}`
	d := parseC4Response(context.Background(), raw)
	if d == nil {
		t.Fatal("expected diagram, got nil")
	}
	if !strings.HasPrefix(d.PumlCode, "@startuml") || !strings.HasSuffix(d.PumlCode, "@enduml") {
		t.Fatalf("PlantUML should stay wrapped, got %q", d.PumlCode)
	}
}

// TestParseC4Response_MultilineJSONString — регрессия: модель вернула JSON,
// где внутри значения pumlCode стоят РЕАЛЬНЫЕ переводы строк (вместо \n).
// Стандартный Unmarshal такое отвергает — терпимый сканер обязан спасти.
func TestParseC4Response_MultilineJSONString(t *testing.T) {
	raw := "{\n  \"pumlCode\": \"@startuml\n!include <C4/C4_Deployment>\nDeployment_Node(r, \"R\")\n@enduml\",\n  \"summary\": \"deploy\"\n}"
	d := parseC4Response(context.Background(), raw)
	if d == nil {
		t.Fatal("expected diagram for multiline JSON string, got nil")
	}
	if !strings.Contains(d.PumlCode, "C4_Deployment") || !strings.Contains(d.PumlCode, "Deployment_Node") {
		t.Fatalf("pumlCode lost content: %q", d.PumlCode)
	}
	if d.Summary != "deploy" {
		t.Fatalf("summary not parsed: %q", d.Summary)
	}
}

func TestParsePlantUMLErrorLine(t *testing.T) {
	if n := ParsePlantUMLErrorLine("Error line 42 in file: diagram.puml"); n != 42 {
		t.Fatalf("got %d, want 42", n)
	}
	if n := ParsePlantUMLErrorLine("error LINE 7: something"); n != 7 {
		t.Fatalf("got %d, want 7", n)
	}
	if n := ParsePlantUMLErrorLine("no line info here"); n != -1 {
		t.Fatalf("got %d, want -1", n)
	}
	if n := ParsePlantUMLErrorLine(""); n != -1 {
		t.Fatalf("got %d, want -1", n)
	}
}

func TestErrorContextLines(t *testing.T) {
	code := "l1\nl2\nl3\nl4\nl5"
	ctx := ErrorContextLines(code, 3, 1)
	if !strings.Contains(ctx, ">>>l3") {
		t.Fatalf("error line not marked: %q", ctx)
	}
	if !strings.Contains(ctx, "l2") || !strings.Contains(ctx, "l4") {
		t.Fatalf("radius broken: %q", ctx)
	}
	if ErrorContextLines(code, 0, 1) != "" || ErrorContextLines("", 3, 1) != "" {
		t.Fatal("expected empty for invalid input")
	}
}

func TestBuildRepairPrompt_ContainsCodeAndError(t *testing.T) {
	code := "@startuml\nContainer(api, \"API\", \"Go\")\n@enduml"
	p := buildRepairPrompt("deploy", "reqs", code, "Error line 2 in file")
	for _, want := range []string{"REPAIR", "Container(api", "Error line 2", "НЕ переименовывать", "ПОЛНЫЙ"} {
		if !strings.Contains(p, want) {
			t.Fatalf("prompt missing %q", want)
		}
	}
}

func TestEntityLossRatio(t *testing.T) {
	before := pumlEntityNames("@startuml\nContainer(api, \"A\", \"Go\")\nContainer(db, \"B\", \"Go\")\n@enduml")
	afterSame := pumlEntityNames("@startuml\nContainer(api, \"A\", \"Go\")\nContainer(db, \"B\", \"Go\")\n@enduml")
	if r := entityLossRatio(before, afterSame); r != 0 {
		t.Fatalf("same entities loss = %v, want 0", r)
	}
	afterHalf := pumlEntityNames("@startuml\nContainer(api, \"A\", \"Go\")\n@enduml")
	if r := entityLossRatio(before, afterHalf); r != 0.5 {
		t.Fatalf("half entities loss = %v, want 0.5", r)
	}
	if r := entityLossRatio(map[string]bool{}, afterSame); r != 0 {
		t.Fatalf("empty before loss = %v, want 0", r)
	}
}
