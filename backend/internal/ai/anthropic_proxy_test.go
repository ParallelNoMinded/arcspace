package ai

import "testing"

func TestValidToolCallsDropsMalformedArguments(t *testing.T) {
	valid, invalid := validToolCalls([]openaiToolCall{
		{ID: "ok", Function: openaiFuncCall{Name: "builtin_get_project", Arguments: `{"id":"p1"}`}},
		{ID: "cut-off", Function: openaiFuncCall{Name: "builtin_get_project", Arguments: `{"id":"p1"`}},
		{ID: "array", Function: openaiFuncCall{Name: "builtin_get_project", Arguments: `[]`}},
	})
	if invalid != 2 {
		t.Fatalf("invalid = %d, want 2", invalid)
	}
	if len(valid) != 1 || valid[0].ID != "ok" {
		t.Fatalf("valid = %#v, want only the valid object call", valid)
	}
}

func TestDiagramSourceUsesActiveDeployView(t *testing.T) {
	result := []byte(`{"_deploy":{"pumlCode":"runtime", "deployViews":{"network":"network source"}}}`)
	if got := diagramSource(result, "_deploy", "deploy", "network"); got != "network source" {
		t.Fatalf("network source = %q", got)
	}
	if got := diagramSource(result, "_deploy", "deploy", "runtime"); got != "runtime" {
		t.Fatalf("runtime source = %q", got)
	}
}
