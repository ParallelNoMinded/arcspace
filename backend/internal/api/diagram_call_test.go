package api

import (
	"context"
	"testing"
	"time"

	"arcspace/backend/internal/ai"
)

// API Map в очереди задач (её использует фронт) идёт в JSON-режиме, как синхронный DiagramHandler; без поддержки response_format —
// повтор без него. Остальные диаграммы — обычный вызов.
func TestCallDiagramAIUsesJSONModeForAPIMap(t *testing.T) {
	srv, reqs := fakeDolyaProvider(t, false)
	router := newFakeRouter(t, srv.URL)
	queue := ai.NewRequestQueue(2, time.Minute)

	if _, err := callDiagramAI(context.Background(), queue, router, PTAPIMap, "prompt", "diagram.api"); err != nil {
		t.Fatal(err)
	}
	body := (*reqs)[0]
	rf, _ := body["response_format"].(map[string]any)
	if rf["type"] != "json_object" {
		t.Errorf("response_format = %v", body["response_format"])
	}

	if _, err := callDiagramAI(context.Background(), queue, router, PTSequence, "prompt", "diagram.sequence"); err != nil {
		t.Fatal(err)
	}
	if _, has := (*reqs)[1]["response_format"]; has {
		t.Error("sequence must not use JSON mode")
	}
}

func TestCallDiagramAIRetriesAPIMapWithoutJSONMode(t *testing.T) {
	srv, reqs := fakeDolyaProvider(t, true)
	router := newFakeRouter(t, srv.URL)
	queue := ai.NewRequestQueue(2, time.Minute)

	if _, err := callDiagramAI(context.Background(), queue, router, PTAPIMap, "prompt", "diagram.api"); err != nil {
		t.Fatalf("fallback without response_format failed: %v", err)
	}
	if len(*reqs) < 2 {
		t.Fatalf("expected retry, requests = %d", len(*reqs))
	}
	if _, has := (*reqs)[len(*reqs)-1]["response_format"]; has {
		t.Error("retry still sends response_format")
	}
}
