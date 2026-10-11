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
	"arcspace/backend/internal/db"
)

func trackNorms() normIndex {
	return newNormIndex([]db.NormTask{
		{ID: "API-01", Title: "REST API ресурса", BaseHours: 16, VibecodingHours: 4},
		{ID: "UI-01", Title: "Экран списка", BaseHours: 8},
	})
}

func TestNormalizeTrack(t *testing.T) {
	for in, want := range map[string]string{"": TrackFull, "full": TrackFull, "AI": TrackAI, " both ": TrackBoth, "x": TrackFull} {
		if got := normalizeTrack(in); got != want {
			t.Errorf("normalizeTrack(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReplaceTrackTasksKeepsOtherTrack(t *testing.T) {
	existing := []WBSTask{
		{ID: "TSK-0001", StoryID: "S1"},
		{ID: "AIT-0001", StoryID: "S1", Track: TrackAI},
		{ID: "TSK-0002", StoryID: "S1"},
	}
	out, removed := replaceTrackTasks(existing, map[string][]WBSTask{
		TrackAI: {{ID: "AIT-0001", StoryID: "S1", Track: TrackAI, Name: "новая"}},
	})
	if len(out) != 3 || out[0].ID != "TSK-0001" || out[1].ID != "TSK-0002" || out[2].Name != "новая" {
		t.Fatalf("unexpected tasks: %+v", out)
	}
	if !removed["AIT-0001"] || removed["TSK-0001"] || len(removed) != 1 {
		t.Fatalf("removed = %v", removed)
	}
	risks := dropRisksOfTasks([]WBSRisk{{ID: "r1", TaskID: "AIT-0001"}, {ID: "r2", TaskID: "TSK-0001"}, {ID: "r3", StoryID: "S1"}}, removed)
	if len(risks) != 2 || risks[0].ID != "r2" || risks[1].ID != "r3" {
		t.Fatalf("risks = %+v", risks)
	}
}

func TestApplyNormEstimatesAI(t *testing.T) {
	tasks := applyNormEstimatesAI([]WBSTask{
		{ID: "AIT-0001", NormID: "API-01", NormScale: 1.5, EstimatedHours: 99},
		{ID: "AIT-0002", NormID: "UI-01", NormScale: 1},
		{ID: "AIT-0003", EstimatedHours: 2.33},
	}, trackNorms())
	// vibecodingHours × k
	if tasks[0].EstimatedHours != 6 || tasks[0].AIHours != 6 || tasks[0].Track != TrackAI || tasks[0].NormRisk != "" {
		t.Errorf("norm task: %+v", tasks[0])
	}
	// без vibecodingHours — baseHours × коэффициент вайбкодинга
	if tasks[1].EstimatedHours != 1 {
		t.Errorf("fallback vibe: %v", tasks[1].EstimatedHours)
	}
	if tasks[2].EstimatedHours != 2.3 || tasks[2].NormRisk != NormRiskPending || tasks[2].Track != TrackAI {
		t.Errorf("no norm: %+v", tasks[2])
	}
}

func TestTasksForEstimatorByTrack(t *testing.T) {
	legacy := []WBSTask{{ID: "TSK-1", EstimatedHours: 16, AIHours: 4}, {ID: "TSK-2", EstimatedHours: 8, AIHours: 1, NormRisk: NormRiskPending}}
	got := tasksForEstimator(legacy, "ai")
	if len(got) != 1 || got[0].EstimatedHours != 4 {
		t.Fatalf("legacy ai: %+v", got)
	}
	withAI := append(legacy, WBSTask{ID: "AIT-1", Track: TrackAI, EstimatedHours: 3})
	got = tasksForEstimator(withAI, "ai")
	if len(got) != 1 || got[0].ID != "AIT-1" || got[0].EstimatedHours != 3 {
		t.Fatalf("ai track: %+v", got)
	}
	got = tasksForEstimator(withAI, "full")
	if len(got) != 1 || got[0].ID != "TSK-1" || got[0].EstimatedHours != 16 {
		t.Fatalf("full: %+v", got)
	}
	if n := len(tasksForTotals(withAI)); n != 2 {
		t.Fatalf("totals tasks = %d", n)
	}
}

func TestWithoutAITasksJSON(t *testing.T) {
	out := withoutAITasksJSON(json.RawMessage(`[{"id":"TSK-1"},{"id":"AIT-1","track":"ai"}]`))
	if string(out) != `[{"id":"TSK-1"}]` {
		t.Fatalf("got %s", out)
	}
}

func TestAIPromptAndCatalog(t *testing.T) {
	cat := buildNormsCatalogContextAI(trackNorms())
	if !strings.Contains(cat, `"aiHours":4`) || !strings.Contains(cat, `"aiHours":1`) || strings.Contains(cat, "baseHours") {
		t.Fatalf("catalog: %s", cat)
	}
	p := buildTasksPromptForTrack(TrackAI, "", `[{"id":"S1"}]`, cat)
	for _, want := range []string{"AI-разработка", "aiHours × normScale", "ревью", `"tasks"`} {
		if !strings.Contains(p, want) {
			t.Errorf("AI prompt lacks %q", want)
		}
	}
	if strings.Contains(buildTasksPromptForTrack(TrackFull, "", "", ""), "## Tasks / Задачи — AI-разработка") {
		t.Error("full prompt must stay the full-development prompt")
	}
}

// Генерация AI-трека через OpenAI-совместимый фейк: id AIT-…, Track = ai,
// часы — по нормативу AI-разработки, история без задач получает заглушку.
func TestGenerateTrackTasksAI(t *testing.T) {
	var mu sync.Mutex
	var prompts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var body struct {
			Messages []struct{ Content string } `json:"messages"`
		}
		_ = json.Unmarshal(b, &body)
		mu.Lock()
		prompts = append(prompts, body.Messages[len(body.Messages)-1].Content)
		mu.Unlock()
		content := `{"tasks":[{"name":"Сгенерировать CRUD заявок с тестами","storyId":"S1","epicId":"E1","roleName":"Бэкенд-разработчик","normId":"API-01","normScale":1.5,"estimatedHours":7,"estimateRationale":"Типовой ресурс"}]}`
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "x", "object": "chat.completion", "created": 1, "model": "m",
			"choices": []any{map[string]any{"index": 0, "finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": content}}},
		})
	}))
	t.Cleanup(srv.Close)
	router := newFakeRouter(t, srv.URL)
	queue := ai.NewRequestQueue(4, time.Minute)
	stories := []WBSStory{{ID: "S1", EpicID: "E1", Name: "Создание заявки"}, {ID: "S2", EpicID: "E2", Name: "Отчёты"}}
	groups := []taskGroup{{storiesJSON: `[{"id":"S1"}]`, epicNames: "E1"}}

	tasks, err := generateTrackTasks(context.Background(), queue, router, TrackAI, groups, stories, trackNorms(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) < 2 {
		t.Fatalf("tasks = %+v", tasks)
	}
	first := tasks[0]
	if first.ID != "AIT-0001" || first.Track != TrackAI || first.EstimatedHours != 6 || first.StoryID != "S1" {
		t.Errorf("first task: %+v", first)
	}
	covered := map[string]bool{}
	for _, tk := range tasks {
		if tk.Track != TrackAI || !strings.HasPrefix(tk.ID, "AIT-") {
			t.Errorf("task not in AI track: %+v", tk)
		}
		covered[tk.StoryID] = true
	}
	if !covered["S2"] {
		t.Error("story without tasks must get a placeholder")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(prompts) == 0 || !strings.Contains(prompts[0], "AI-разработка") {
		t.Error("AI track must use the AI prompt")
	}
}
