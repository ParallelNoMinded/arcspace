package api

import (
	"context"
	"reflect"
	"testing"

	"arcspace/backend/internal/ai"
)

func TestGenerationCacheKey(t *testing.T) {
	req := ai.CompletionRequest{Messages: []ai.Message{{Role: "user", Content: "PRD"}}, Purpose: "diagram.c1", MaxTokens: 100, Deterministic: true}
	base := generationCacheKey("provider:a|m1", req)
	if base != generationCacheKey("provider:a|m1", req) {
		t.Fatal("key must be stable")
	}
	other := req
	other.Messages = []ai.Message{{Role: "user", Content: "PRD2"}}
	cases := map[string]string{
		"model":   generationCacheKey("provider:a|m2", req),
		"prompt":  generationCacheKey("provider:a|m1", other),
		"purpose": generationCacheKey("provider:a|m1", ai.CompletionRequest{Messages: req.Messages, Purpose: "diagram.c2", MaxTokens: 100}),
	}
	for what, k := range cases {
		if k == base {
			t.Errorf("changing %s must change the key", what)
		}
	}
}

func TestCacheableResponse(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		purpose, content string
		want             bool
	}{
		{"diagram.c1", "```json\n{\"pumlCode\": \"@startuml\\n@enduml\"}\n```", true},
		{"diagram.c1", "{\"pumlCode\": broken", false},
		{"diagram.c1", "{\"summary\": \"без кода\"}", false},
		{"wbs.tasks", "{\"tasks\": []}", false},
		{"wbs.tasks.ai", "{\"tasks\": [{\"name\": \"Задача\"}]}", true},
		{"arch.model", "{\"system\": {\"name\": \"X\"}, \"containers\": []}", false},
		{"arch.components", "{\"components\": []}", false},
		{"summarize", "Сжатый PRD текстом", true},
		{"analyze.other", "{\"risks\": []}", true},
		{"diagram.c1", "  ", false},
	}
	for _, c := range cases {
		if got := cacheableResponse(ctx, c.purpose, c.content); got != c.want {
			t.Errorf("%s %q: got %v", c.purpose, c.content, got)
		}
	}
}

func TestServedByRoute(t *testing.T) {
	if !servedByRoute("route:zen|https://x|glm-5.2", "z-ai/glm-5.2") || servedByRoute("provider:a|glm-5.2", "gpt-4o") || !servedByRoute("provider:a|", "any") {
		t.Fatal("served-by-route check")
	}
}

func TestFreshGenerationContext(t *testing.T) {
	if isFreshGeneration(context.Background()) || !isFreshGeneration(WithFreshGeneration(context.Background())) {
		t.Fatal("fresh flag must travel in context")
	}
}

func TestFingerprintDiff(t *testing.T) {
	a := GenerationFingerprint{PRDHash: "p", PromptVersion: "v", Pipeline: "x", Routes: map[string]string{"diagrams": "m1", "wbs": "m"}}
	b := a
	b.Routes = map[string]string{"diagrams": "m2", "wbs": "m"}
	b.Fresh = true
	if got := a.diff(b); !reflect.DeepEqual(got, []string{"route:diagrams"}) {
		t.Fatalf("diff = %v (fresh must not count)", got)
	}
	b.PRDHash = "q"
	if got := a.diff(b); !reflect.DeepEqual(got, []string{"prd", "route:diagrams"}) {
		t.Fatalf("diff = %v", got)
	}
}

func TestPromptVersionStable(t *testing.T) {
	if v := promptVersionOnce(); v == "" || v != promptVersionOnce() {
		t.Fatalf("prompt version = %q", v)
	}
}
