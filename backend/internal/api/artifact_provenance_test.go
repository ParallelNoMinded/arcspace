package api

import (
	"context"
	"testing"
)

func TestProvenance(t *testing.T) {
	if got := routeLabel("route:openrouter|https://openrouter.ai/api/v1|z-ai/glm-5"); got != "openrouter · z-ai/glm-5" {
		t.Errorf("route: %q", got)
	}
	if got := routeLabel("provider:cloudru|GLM-5"); got != "cloudru · GLM-5" {
		t.Errorf("provider: %q", got)
	}
	m := &ArchModel{Basis: map[string]string{"passport": "abc"}}
	tabs := map[string]*C4Diagram{"c2": {PumlCode: "x"}, "er": nil}
	stampModelProvenance(context.Background(), m, tabs) // нет происхождения в ctx — ничего
	if m.Provenance != nil {
		t.Fatal("no provenance without a job")
	}
	ctx := withProvenance(context.Background(), SchemaProvenance{LLM: "cloudru · GLM-5", Action: "feedback", By: "head"})
	stampModelProvenance(ctx, m, tabs)
	if m.Provenance == nil || m.Provenance.Inputs["passport"] != "abc" || tabs["c2"].Provenance == nil || tabs["c2"].Provenance.Action != "feedback" {
		t.Fatalf("stamped: %+v %+v", m.Provenance, tabs["c2"].Provenance)
	}
	if regenAction(EnqueueAnalysisReq{Fresh: true}, "fb") != "fresh" || regenAction(EnqueueAnalysisReq{}, "fb") != "feedback" ||
		regenAction(EnqueueAnalysisReq{Mode: "repair"}, "") != "repair" || regenAction(EnqueueAnalysisReq{}, "") != "generate" {
		t.Error("regenAction")
	}
}
