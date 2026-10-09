package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/mcp"
)

const dolyaNestedSample = `{
  "mode": "extracted",
  "projectTitle": "Портал заявок",
  "projectSummary": "Сервис приёма и обработки заявок.",
  "phases": [
    {"name": "MVP", "description": "Минимальный продукт", "epics": [
      {"name": "Приём заявок", "description": "Создание заявок", "businessValue": "Рост конверсии", "assumptions": "SSO уже есть", "stories": [
        {"name": "Создание заявки", "description": "Клиент создаёт заявку", "acceptanceCriteria": "1. Форма\n2. Валидация", "constraints": ""},
        {"name": "Статус заявки", "description": "Клиент видит статус", "acceptanceCriteria": ["Статус обновляется", "Есть история"]}
      ]}
    ]},
    {"name": "Фаза 2", "description": "Расширение", "epics": [
      {"name": "Аналитика", "stories": [{"name": "Отчёт по заявкам"}]},
      {"name": "Интеграции", "stories": []}
    ]}
  ]
}`

func TestFlattenDolyaScopeKeepsPhasesAndLinks(t *testing.T) {
	scope, err := parseDolyaScope("```json\n" + dolyaNestedSample + "\n```")
	if err != nil {
		t.Fatal(err)
	}
	if scope.Mode != "extracted" {
		t.Errorf("mode = %q", scope.Mode)
	}
	phases, epics, stories := flattenDolyaScope(scope)

	// Фазы — ровно как в PRD, с исходными названиями (не «Прессейл»).
	if len(phases) != 2 || phases[0].Name != "MVP" || phases[1].Name != "Фаза 2" {
		t.Fatalf("phases = %+v", phases)
	}
	if phases[1].OrderIndex != 1 {
		t.Errorf("phase orderIndex = %d", phases[1].OrderIndex)
	}
	// Эпики привязаны к своим фазам, эпик без историй не выбрасывается (как в Доле).
	if len(epics) != 3 {
		t.Fatalf("epics = %d", len(epics))
	}
	if epics[0].PhaseID != phases[0].ID || epics[1].PhaseID != phases[1].ID || epics[2].PhaseID != phases[1].ID {
		t.Errorf("epic→phase links: %+v", epics)
	}
	if epics[2].Name != "Интеграции" || epics[2].OrderIndex != 1 {
		t.Errorf("epic without stories: %+v", epics[2])
	}
	if epics[0].BusinessValue != "Рост конверсии" || epics[0].Assumptions != "SSO уже есть" {
		t.Errorf("epic fields: %+v", epics[0])
	}
	// Истории привязаны к эпикам, критерии — дословно; массив склеивается по строкам.
	if len(stories) != 3 {
		t.Fatalf("stories = %d", len(stories))
	}
	if stories[0].EpicID != epics[0].ID || stories[2].EpicID != epics[1].ID {
		t.Errorf("story→epic links: %+v", stories)
	}
	if stories[0].AcceptanceCriteria != "1. Форма\n2. Валидация" {
		t.Errorf("criteria verbatim: %q", stories[0].AcceptanceCriteria)
	}
	if stories[1].AcceptanceCriteria != "Статус обновляется\nЕсть история" {
		t.Errorf("criteria array: %q", stories[1].AcceptanceCriteria)
	}
	if stories[1].OrderIndex != 1 || stories[2].OrderIndex != 0 {
		t.Errorf("story orderIndex: %d %d", stories[1].OrderIndex, stories[2].OrderIndex)
	}
	// id уникальны.
	seen := map[string]bool{}
	for _, id := range []string{phases[0].ID, phases[1].ID, epics[0].ID, epics[1].ID, epics[2].ID, stories[0].ID, stories[1].ID, stories[2].ID} {
		if id == "" || seen[id] {
			t.Errorf("bad/duplicate id %q", id)
		}
		seen[id] = true
	}
}

func TestParseDolyaScopeModeAndSchema(t *testing.T) {
	s, err := parseDolyaScope(`{"projectTitle":"X","phases":[]}`)
	if err != nil || s.Mode != "generated" {
		t.Errorf("default mode: %q err=%v", s.Mode, err)
	}
	if _, err := parseDolyaScope(`{"projectTitle":"X"}`); err == nil {
		t.Error("no phases must be an error (как в Доле)")
	}
	if _, err := parseDolyaScope(`не json`); err == nil {
		t.Error("non-JSON must be an error")
	}
}

func TestDolyaPrdUserPromptTruncatesLikeDolya(t *testing.T) {
	long := strings.Repeat("я", dolyaPrdMaxChars+500)
	p := dolyaPrdUserPrompt(long)
	if !strings.HasPrefix(p, "Analyze this PRD and produce the project scope:\n\n") {
		t.Errorf("prefix: %q", p[:60])
	}
	if !strings.HasSuffix(p, "\n\nOutput language MUST match the PRD inside PRD.") {
		t.Error("suffix differs from Доля")
	}
	if n := strings.Count(p, "я"); n != dolyaPrdMaxChars {
		t.Errorf("PRD chars = %d, want %d", n, dolyaPrdMaxChars)
	}
}

// fakeDolyaProvider — OpenAI-совместимый сервер: запоминает запросы и отдаёт
// вложенный JSON. rejectJSONMode=true имитирует провайдера без response_format.
func fakeDolyaProvider(t *testing.T, rejectJSONMode bool) (*httptest.Server, *[]map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var reqs []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(b, &body)
		mu.Lock()
		reqs = append(reqs, body)
		mu.Unlock()
		if _, hasRF := body["response_format"]; hasRF && rejectJSONMode {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"response_format not supported"}}`))
			return
		}
		resp := map[string]any{
			"id": "c1", "object": "chat.completion", "created": 1, "model": "m",
			"choices": []any{map[string]any{"index": 0, "finish_reason": "stop",
				"message": map[string]any{"role": "assistant", "content": dolyaNestedSample}}},
			"usage": map[string]any{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return srv, &reqs
}

func newFakeRouter(t *testing.T, baseURL string) *ai.Router {
	t.Helper()
	ps := mcp.LoadProviders(t.TempDir())
	if err := ps.Add(mcp.AIProvider{Name: "fake", BaseURL: baseURL, Model: "m", APIKey: "k", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	router := ai.NewRouter(ps)
	router.SyncFromStore()
	return router
}

func TestAnalyzePrdLikeDolyaSendsDolyaPrompt(t *testing.T) {
	srv, reqs := fakeDolyaProvider(t, false)
	router := newFakeRouter(t, srv.URL)
	queue := ai.NewRequestQueue(2, time.Minute)

	phases, epics, stories, mode, err := analyzePrdLikeDolya(context.Background(), queue, router, "PRD: Фаза 1 — MVP", "fake")
	if err != nil {
		t.Fatal(err)
	}
	if mode != "extracted" || len(phases) != 2 || len(epics) != 3 || len(stories) != 3 {
		t.Fatalf("mode=%s phases=%d epics=%d stories=%d", mode, len(phases), len(epics), len(stories))
	}
	if len(*reqs) != 1 {
		t.Fatalf("requests = %d", len(*reqs))
	}
	body := (*reqs)[0]
	msgs, _ := body["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages = %v", body["messages"])
	}
	sys := msgs[0].(map[string]any)
	usr := msgs[1].(map[string]any)
	if sys["role"] != "system" || sys["content"] != dolyaPrdSystemPrompt {
		t.Error("system message is not Доля's SYSTEM_PROMPT")
	}
	if usr["role"] != "user" || usr["content"] != dolyaPrdUserPrompt("PRD: Фаза 1 — MVP") {
		t.Errorf("user message: %v", usr["content"])
	}
	if temp, _ := body["temperature"].(float64); temp < 0.29 || temp > 0.31 {
		t.Errorf("temperature = %v", body["temperature"])
	}
	rf, _ := body["response_format"].(map[string]any)
	if rf["type"] != "json_object" {
		t.Errorf("response_format = %v", body["response_format"])
	}
}

func TestAnalyzePrdLikeDolyaRetriesWithoutJSONMode(t *testing.T) {
	srv, reqs := fakeDolyaProvider(t, true)
	router := newFakeRouter(t, srv.URL)
	queue := ai.NewRequestQueue(2, time.Minute)

	phases, _, _, _, err := analyzePrdLikeDolya(context.Background(), queue, router, "PRD", "fake")
	if err != nil {
		t.Fatalf("fallback without response_format failed: %v", err)
	}
	if len(phases) != 2 {
		t.Fatalf("phases = %d", len(phases))
	}
	if len(*reqs) < 2 {
		t.Fatalf("expected retry, requests = %d", len(*reqs))
	}
	if _, has := (*reqs)[len(*reqs)-1]["response_format"]; has {
		t.Error("retry still sends response_format")
	}
}

// В режиме Hermes (ADR-030) анализ не запускает встроенный разбор PRD для WBS:
// WBS строит Hermes отдельной задачей после сохранения проекта.
func TestRunPipelineSkipsBuiltinWBSInHermesMode(t *testing.T) {
	for _, gen := range []string{"hermes", "builtin"} {
		t.Run(gen, func(t *testing.T) {
			t.Setenv("WBS_GENERATOR", gen)
			srv, reqs := fakeDolyaProvider(t, false)
			router := newFakeRouter(t, srv.URL)
			queue := ai.NewRequestQueue(4, time.Minute)
			res := &AnalysisResponse{Thoughts: []string{}}
			runPipeline(context.Background(), queue, router, "PRD: Фаза 1 — MVP", newPhaseResult(res), func(string, interface{}) bool { return true }, "fake")

			prdCalls := 0
			for _, body := range *reqs {
				msgs, _ := body["messages"].([]any)
				if len(msgs) > 0 && msgs[0].(map[string]any)["content"] == dolyaPrdSystemPrompt {
					prdCalls++
				}
			}
			thoughts := strings.Join(res.Thoughts, "\n")
			if gen == "hermes" {
				if prdCalls != 0 || len(res.WBSPhases) != 0 || !strings.Contains(thoughts, "WBS построит Hermes") {
					t.Errorf("hermes: prd calls=%d phases=%d thoughts=%q", prdCalls, len(res.WBSPhases), thoughts)
				}
			} else if prdCalls != 1 || len(res.WBSPhases) == 0 {
				t.Errorf("builtin: prd calls=%d phases=%d", prdCalls, len(res.WBSPhases))
			}
		})
	}
}
