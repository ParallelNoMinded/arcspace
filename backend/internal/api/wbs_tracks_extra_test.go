package api

import (
	"context"
	"testing"
)

func TestTrackLabel(t *testing.T) {
	if got := trackLabel(TrackAI); got != "AI-разработка" {
		t.Errorf("trackLabel(TrackAI) = %q, want AI-разработка", got)
	}
	if got := trackLabel(""); got != "Полная разработка" {
		t.Errorf("trackLabel('') = %q, want Полная разработка", got)
	}
	if got := trackLabel("full"); got != "Полная разработка" {
		t.Errorf("trackLabel(full) = %q, want Полная разработка", got)
	}
}

// diagramUsable: nil-схема — не годна.
func TestDiagramUsableNil(t *testing.T) {
	if diagramUsable(context.TODO(), "c1", nil) {
		t.Error("nil diagram must not be usable")
	}
}

// diagramUsable для API: пустой OpenAPI — не годен.
func TestDiagramUsableAPINoSpec(t *testing.T) {
	if diagramUsable(context.TODO(), "api", &C4Diagram{}) {
		t.Error("api diagram without OpenAPI spec must not be usable")
	}
}

// diagramUsable для C4: пустой pumlCode — не годен (без рендера).
func TestDiagramUsableEmptyPuml(t *testing.T) {
	if diagramUsable(context.TODO(), "c1", &C4Diagram{PumlCode: "   "}) {
		t.Error("diagram with empty pumlCode must not be usable")
	}
}
