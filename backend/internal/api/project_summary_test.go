package api

import "testing"

func TestProjectSummaryCountsArtifactsRisksAndBackgroundJob(t *testing.T) {
	result := []byte(`{
		"c1Context":{"pumlCode":"a"}, "c2Containers":{"pumlCode":"b"},
		"wbsTasks":[{"id":"T1","normRisk":"pending"}],
		"risks":[{"id":"R1","status":"open"},{"id":"R2","status":"resolved"}]
	}`)

	summary := projectSummary("PRD", result, "running", "diagram_all")
	if !summary.PRDReady || summary.DiagramsReady != 2 || summary.DiagramsTotal != 7 || !summary.WBSReady {
		t.Fatalf("unexpected artifacts summary: %+v", summary)
	}
	if summary.OpenRisks != 2 || summary.BackgroundJob != "running" || summary.BackgroundType != "diagram_all" {
		t.Fatalf("unexpected risks/job summary: %+v", summary)
	}
}

func TestProjectSummaryMLDeliveryBadge(t *testing.T) {
	for want, result := range map[string]string{
		"":          `{}`,
		"unchecked": `{"mlDelivery":{"hasDS":true,"docsStatus":"draft"}}`,
		"stale":     `{"mlDelivery":{"hasDS":true,"docsStatus":"draft","stale":true}}`,
		"approved":  `{"mlDelivery":{"hasDS":true,"docsStatus":"approved"}}`,
	} {
		if got := projectSummary("PRD", []byte(result), "", "").MLDelivery; got != want {
			t.Errorf("%s: got %q", result, got)
		}
	}
	if projectSummary("PRD", []byte(`{"mlDelivery":{"hasDS":false,"docsStatus":"draft"}}`), "", "").MLDelivery != "" {
		t.Error("project without a DS part must have no badge")
	}
}
