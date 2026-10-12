package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/mcp"
)

func TestGroupForPurpose(t *testing.T) {
	for purpose, want := range map[string]TaskGroup{
		"diagram.c1": GroupDiagrams, "diagram.er.repair": GroupDiagrams, "diagram.c3.autofix": GroupDiagrams,
		"summarize": GroupAnalysis, "analyze.other": GroupAnalysis,
		"wbs.prd": GroupWBS, "wbs.tasks.ai": GroupWBS, "tasks": GroupWBS, "wbs.stories": GroupWBS,
	} {
		if got, ok := GroupForPurpose(purpose); !ok || got != want {
			t.Errorf("%s → %s, %v", purpose, got, ok)
		}
	}
	for _, purpose := range []string{"", "provider.test", "chat"} {
		if _, ok := GroupForPurpose(purpose); ok {
			t.Errorf("%q must not be routed", purpose)
		}
	}
}

// Назначенная группа: запрос уходит в провайдер назначения с его ключом и
// моделью, минуя провайдера запроса; неназначенная — прежним путём.
func TestRouterTaskRouting(t *testing.T) {
	type hit struct{ auth, model string }
	hits := map[string][]hit{}
	upstream := func(name string) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			var body map[string]any
			_ = json.Unmarshal(b, &body)
			model, _ := body["model"].(string)
			hits[name] = append(hits[name], hit{r.Header.Get("Authorization"), model})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"x","object":"chat.completion","created":1,"model":"` + model + `","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"ok ` + name + `"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	def, haiku := upstream("default"), upstream("haiku")

	ps := mcp.LoadProviders(t.TempDir())
	_ = ps.Add(mcp.AIProvider{Name: "default", BaseURL: def.URL, Model: "m-default", APIKey: "k-default", Enabled: true})
	_ = ps.Add(mcp.AIProvider{Name: "claude-haiku", BaseURL: haiku.URL, Model: "claude-haiku-5-5", APIKey: "sk-ant-haiku", Enabled: true})
	router := NewRouter(ps)
	router.SyncFromStore()

	routing := NewTaskRouting(nil, ps, nil)
	routing.cache = map[TaskGroup]TaskRoute{
		GroupDiagrams: {Owner: KeyStore, Provider: "claude-haiku", Model: "claude-haiku-5-5-latest"},
	}
	routing.loadedAt = time.Now().Add(time.Hour) // кеш не истекает в тесте
	router.SetTaskRouting(routing)
	q := NewRequestQueue(2, time.Minute)
	ctx := context.Background()
	msg := []Message{{Role: "user", Content: "hi"}}

	resp, err := router.CompleteWithQueuePreferred(ctx, q, "default", CompletionRequest{Messages: msg, Purpose: "diagram.c2"})
	if err != nil || !strings.Contains(resp.Content, "haiku") {
		t.Fatalf("routed: %+v %v", resp, err)
	}
	if h := hits["haiku"]; len(h) != 1 || h[0].auth != "Bearer sk-ant-haiku" || h[0].model != "claude-haiku-5-5-latest" {
		t.Errorf("routed request: %+v", h)
	}
	if resp, err := router.CompleteWithQueuePreferred(ctx, q, "default", CompletionRequest{Messages: msg, Purpose: "wbs.prd"}); err != nil || !strings.Contains(resp.Content, "default") {
		t.Errorf("unrouted group must use requested provider: %+v %v", resp, err)
	}

	// Клон с личными ключами сохраняет назначения.
	clone, _ := router.CloneWithUserKeys(map[string]string{"default": "k-personal"})
	if clone.TaskRouting() != routing {
		t.Error("clone lost task routing")
	}

	// Явно выбранная модель (плашка/окно выбора) важнее назначения группы:
	// запрос без провайдера уходит в выбранный провайдер с выбранной моделью.
	pinned, ok := router.CloneWithKeysAndModel(nil, "default", "m-picked")
	if !ok {
		t.Fatal("pinned clone not created")
	}
	if resp, err := pinned.CompleteWithQueuePreferred(ctx, q, "", CompletionRequest{Messages: msg, Purpose: "diagram.c3"}); err != nil || !strings.Contains(resp.Content, "default") {
		t.Errorf("pinned must bypass task routing: %+v %v", resp, err)
	}
	if h := hits["default"]; h[len(h)-1].model != "m-picked" {
		t.Errorf("pinned model: %+v", h)
	}
	if sig := pinned.RouteSignature(ctx, "", "diagram.c3"); sig != "provider:default|m-picked" {
		t.Errorf("pinned signature = %q", sig)
	}

	// Назначение с несуществующим провайдером — понятная ошибка, а не тихий откат.
	routing.cache[GroupDiagrams] = TaskRoute{Owner: KeyStore, Provider: "нет-такого", Model: "x"}
	if _, err := router.CompleteWithQueuePreferred(ctx, q, "", CompletionRequest{Messages: msg, Purpose: "diagram.c1"}); err == nil || !strings.Contains(err.Error(), "Генерация схем") {
		t.Errorf("broken route: %v", err)
	}
}
