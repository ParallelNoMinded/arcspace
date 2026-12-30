package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"arcspace/backend/internal/ai"
)

func TestStandaloneSlowStage(t *testing.T) {
	for _, stage := range []string{"summary", "model", "both attempts time out"} {
		t.Run(stage, func(t *testing.T) {
			t.Setenv("ARCH_MODEL_RUNS", "1")
			t.Setenv("PRD_SUMMARY_TOKENS", "0")
			if stage == "summary" {
				t.Setenv("PRD_SUMMARY_TOKENS", "1")
			}
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct{ Messages []ai.Message }
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) < 2 {
					t.Error("missing prompt")
					w.WriteHeader(400)
					return
				}
				if calls.Add(1) == 1 || stage == "both attempts time out" {
					select {
					case <-r.Context().Done():
					case <-time.After(4 * time.Second):
						t.Error("upstream request not canceled")
					}
					return
				}
				prompt := req.Messages[1].Content
				if !strings.Contains(prompt, "Каталог книг") || stage == "model" && !strings.Contains(prompt, "компактную модель") {
					t.Error("missing original PRD or compact retry")
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": `{"system":{"name":"Каталог"},"containers":[{"id":"catalog_api","kind":"service","name":"API"}]}`}}}})
			}))
			defer srv.Close()
			s := JobProcessorSet{Router: newFakeRouter(t, srv.URL), Queue: ai.NewRequestQueue(1, time.Second)}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			batch, err := s.GenerateDiagrams(ctx, "fixture", "Каталог книг для библиотеки", []string{"c2"}, false)
			if stage == "both attempts time out" {
				if err == nil || ctx.Err() != context.DeadlineExceeded || calls.Load() != 2 {
					t.Fatalf("calls=%d, err=%v, ctx=%v", calls.Load(), err, ctx.Err())
				}
				return
			}
			if err != nil || ctx.Err() != nil || batch == nil || batch.Tabs["c2"] == nil || calls.Load() != 2 {
				t.Fatalf("calls=%d, err=%v, ctx=%v", calls.Load(), err, ctx.Err())
			}
		})
	}
}
