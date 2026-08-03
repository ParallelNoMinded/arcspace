package api

import (
	"strings"
	"testing"
)

func TestParseC4Response_RawPlantUML(t *testing.T) {
	raw := "@startuml\n!include <C4/C4_Container>\nContainer(a, \"App\", \"Go\")\n@enduml"
	d := parseC4Response(raw)
	if d == nil {
		t.Fatal("expected diagram for raw PlantUML, got nil")
	}
	if !strings.HasPrefix(d.PumlCode, "@startuml") || !strings.Contains(d.PumlCode, "C4_Container") {
		t.Fatalf("pumlCode lost content: %q", d.PumlCode)
	}
}

func TestParseC4Response_JSON(t *testing.T) {
	d := parseC4Response(`{"pumlCode":"@startuml\nContainer(a, \"App\")\n@enduml","summary":"ok"}`)
	if d == nil {
		t.Fatal("expected diagram for JSON, got nil")
	}
	if d.Summary != "ok" {
		t.Fatalf("summary not parsed: %q", d.Summary)
	}
}

func TestParseC4Response_Garbage(t *testing.T) {
	if d := parseC4Response("this is not puml and not json"); d != nil {
		t.Fatalf("expected nil for garbage, got %+v", d)
	}
}
