package api

import (
	"strings"
	"testing"

	"arcspace/backend/internal/passport"
)

func TestMLSchemes(t *testing.T) {
	if got := mlSchemes([]byte(`{"wbsTasks":[]}`)); got != "" {
		t.Fatalf("no schemes must give no block: %q", got)
	}
	legacy := mlSchemes([]byte(`{"pumlCode":"Container(api)"}`))
	if !strings.Contains(legacy, "Container(api)") {
		t.Fatalf("legacy scheme lost: %q", legacy)
	}
	got := mlSchemes([]byte(`{"pumlCode":"old","c2Containers":{"pumlCode":"Container(core)"},"_api":{"openapiSpec":"openapi: 3.0.0"}}`))
	if !strings.Contains(got, "Container(core)") || !strings.Contains(got, "openapi: 3.0.0") || strings.Contains(got, "old") {
		t.Fatalf("schemes: %q", got)
	}
}

func TestMLDecisionsAndWBSText(t *testing.T) {
	p := &passport.Passport{Decisions: []passport.Decision{
		{ID: "ADR-P1", GapID: "MLG-abc", Choice: "30 дней", Superseded: true},
		{ID: "ADR-P2", GapID: "MLG-abc", Choice: "90 дней"},
		{ID: "ADR-P3", GapID: "G1", Choice: "не из ML Delivery"},
	}}
	if got := mlDecisions(p); len(got) != 1 || got["MLG-abc"] != "Решение: 90 дней (ADR-P2)" {
		t.Fatalf("decisions: %v", got)
	}
	text := mlWBSText(AnalysisResponse{WBSTasks: []WBSTask{{Name: "Обычная"}, {Name: "DS", MLRef: "05 §2"}, {Name: "AI", Track: TrackAI}}})
	if strings.Index(text, "DS") > strings.Index(text, "Обычная") || strings.Contains(text, "AI") {
		t.Fatalf("wbs text: %q", text)
	}
}
