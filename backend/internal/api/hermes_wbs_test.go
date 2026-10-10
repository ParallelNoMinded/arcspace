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

	"arcspace/backend/internal/db"
	"arcspace/backend/internal/jobs"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func hermesNorms() normIndex {
	return newNormIndex([]db.NormTask{
		{ID: "API-01", Title: "REST API ресурса", Category: "Backend", BaseHours: 16, VibecodingHours: 4,
			ScalingCoefficients: []db.ScalingCoefficient{{Multiplier: 1.5, Description: "6–10 полей"}}},
		{ID: "UI-01", Title: "Экран формы", Category: "Frontend", BaseHours: 8},
	})
}

func validSubmission() WBSSubmission {
	return WBSSubmission{Phases: []SubmissionPhase{{Name: "MVP", Epics: []SubmissionEpic{{Name: "Заявки", Stories: []SubmissionStory{{
		Name: "Создание заявки",
		Tasks: []SubmissionTask{
			{Track: "full", Name: "REST API создания заявки", RoleName: "Бэкенд-разработчик", NormID: "API-01", NormScale: 1.4, EstimatedHours: 99, EstimateRationale: "Ресурс с 8 полями"},
			{Track: "full", Name: "Интеграция с 1С: выгрузка заявок", RoleName: "backend", EstimatedHours: 12, EstimateRationale: "Норматива нет"},
			{Track: "ai", Name: "Сгенерировать API и форму заявки", RoleName: "Бэкенд-разработчик", NormID: "API-01", NormScale: 1, EstimatedHours: 1, EstimateRationale: "Генерация и ревью"},
		},
	}}}}}}}
}

func TestValidateSubmission(t *testing.T) {
	sub := validSubmission()
	if errs := validateSubmission(&sub, hermesNorms()); len(errs) != 0 {
		t.Fatalf("valid submission rejected: %v", errs)
	}
	bad := validSubmission()
	st := &bad.Phases[0].Epics[0].Stories[0]
	st.Tasks = st.Tasks[:2] // без AI-набора
	st.Tasks[0].RoleName = "Космонавт"
	st.Tasks[1].NormID = "NOPE-1"
	st.Tasks[1].EstimatedHours = 0
	errs := strings.Join(validateSubmission(&bad, hermesNorms()), "\n")
	for _, want := range []string{
		"phases[0].epics[0].stories[0].tasks: нет задач AI-разработки",
		"tasks[0].roleName: \"Космонавт\"",
		"tasks[1].normId: \"NOPE-1\" нет в каталоге",
	} {
		if !strings.Contains(errs, want) {
			t.Errorf("errors lack %q:\n%s", want, errs)
		}
	}
}

func TestBuildSubmissionWBS(t *testing.T) {
	sub := validSubmission()
	wbs, sum := buildSubmissionWBS(&sub, "p1", hermesNorms())
	if len(wbs.Phases) != 1 || wbs.Phases[0].ID != "PHASE-001" || wbs.Epics[0].ID != "EPIC-001" || wbs.Stories[0].ID != "US-001" {
		t.Fatalf("ids: %+v %+v %+v", wbs.Phases, wbs.Epics, wbs.Stories)
	}
	byID := map[string]WBSTask{}
	for _, tk := range wbs.Tasks {
		byID[tk.ID] = tk
	}
	// норматив × коэффициент (1.4 → допустимый 1.5), модельные 99 ч проигнорированы
	if got := byID["TSK-0001"]; got.EstimatedHours != 24 || got.NormScale != 1.5 || got.Track != "" {
		t.Errorf("TSK-0001: %+v", got)
	}
	if got := byID["TSK-0002"]; got.NormRisk != NormRiskPending || got.RoleName != "Бэкенд-разработчик" {
		t.Errorf("TSK-0002: %+v", got)
	}
	if got := byID["AIT-0001"]; got.Track != TrackAI || got.EstimatedHours != 4 {
		t.Errorf("AIT-0001: %+v", got)
	}
	if sum.FullTasks != 2 || sum.AITasks != 1 || sum.FullHours != 24 || sum.AIHours != 4 || sum.PendingTasks != 1 {
		t.Errorf("summary: %+v", sum)
	}
}

func TestRunePage(t *testing.T) {
	s := strings.Repeat("Ж", 10)
	p, more := runePage(s, 8, 5)
	if p != "ЖЖ" || more {
		t.Errorf("page = %q more=%v", p, more)
	}
	if p, more := runePage(s, 0, 4); p != "ЖЖЖЖ" || !more {
		t.Errorf("first page = %q more=%v", p, more)
	}
}

type bearerRT struct{ token string }

func (b bearerRT) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

// MCP-сервер по HTTP так, как к нему подключится Hermes: токен, список
// инструментов, расчёт по нормативу, поиск, прогресс и отказ для чужих job.
func TestArcspaceMCPOverHTTP(t *testing.T) {
	store := newAPIFakeStore()
	mgr := jobs.NewManager(store, nil)
	job, _ := store.Create(context.Background(), jobs.JobWBSHermes, "a@b.c", "", []byte(`{"projectId":"p1"}`))
	store.jobs[job.ID].Status = jobs.StatusRunning
	other, _ := store.Create(context.Background(), jobs.JobDiagram, "a@b.c", "", []byte(`{"projectId":"p1"}`))
	store.jobs[other.ID].Status = jobs.StatusRunning

	m := &ArcspaceMCP{Jobs: mgr, Token: "secret", Norms: func(context.Context) normIndex { return hermesNorms() }}
	srv := httptest.NewServer(m.Handler())
	t.Cleanup(srv.Close)

	// Без токена — 401.
	resp, err := http.Post(srv.URL, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token: %d", resp.StatusCode)
	}

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL, HTTPClient: &http.Client{Transport: bearerRT{"secret"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tl := range tools.Tools {
		names[tl.Name] = true
	}
	// submit_wbs можно вызвать без wbs (сдаётся черновик из check_wbs), check_wbs — нет.
	required := map[string]string{}
	for _, tl := range tools.Tools {
		raw, _ := json.Marshal(tl.InputSchema)
		var sch struct {
			Required []string `json:"required"`
		}
		_ = json.Unmarshal(raw, &sch)
		required[tl.Name] = strings.Join(sch.Required, ",")
	}
	if strings.Contains(required["submit_wbs"], "wbs") || !strings.Contains(required["submit_wbs"], "job_id") {
		t.Errorf("submit_wbs required: %q", required["submit_wbs"])
	}
	for _, want := range []string{"get_wbs_task", "get_prd", "search_norms", "list_norm_categories", "calc_norm_hours", "report_progress", "check_wbs", "submit_wbs"} {
		if !names[want] {
			t.Errorf("tool %q not listed", want)
		}
	}

	call := func(name string, args map[string]any) (*mcp.CallToolResult, string) {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var b strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				b.WriteString(tc.Text)
			}
		}
		return res, b.String()
	}

	_, text := call("calc_norm_hours", map[string]any{"norm_id": "API-01", "scale": 1.4})
	var calc calcNormResult
	if err := json.Unmarshal([]byte(text), &calc); err != nil || calc.AppliedScale != 1.5 || calc.FullHours != 24 || calc.AIHours != 6 {
		t.Errorf("calc_norm_hours: %s (%v)", text, err)
	}
	_, text = call("search_norms", map[string]any{"query": "форма заявки"})
	if !strings.Contains(text, "UI-01") {
		t.Errorf("search_norms: %s", text)
	}
	if res, _ := call("report_progress", map[string]any{"job_id": job.ID, "message": "Разобрал PRD: 3 фазы"}); res.IsError {
		t.Error("report_progress failed for active job")
	}
	evs, _ := store.EventsSince(ctx, job.ID, 0)
	if len(evs) == 0 || !strings.Contains(string(evs[len(evs)-1].Data), "Разобрал PRD") {
		t.Errorf("progress event not published: %+v", evs)
	}
	if res, text := call("report_progress", map[string]any{"job_id": other.ID, "message": "x"}); !res.IsError || !strings.Contains(text, "другого типа") {
		t.Errorf("foreign job must be rejected: %s", text)
	}
}

// Клиент Runs API: запуск с ключом идемпотентности, статус, остановка.
func TestHermesClientRuns(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+" auth="+r.Header.Get("Authorization")+" idem="+r.Header.Get("Idempotency-Key")+" "+string(b))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/runs":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"run_id":"run_1","status":"queued"}`))
		case r.URL.Path == "/v1/runs/run_1":
			_, _ = w.Write([]byte(`{"object":"hermes.run","run_id":"run_1","status":"completed","output":"Готово","usage":{"input_tokens":1200,"output_tokens":300,"total_tokens":1500,"cache_read_tokens":900,"cache_write_tokens":100}}`))
		case r.URL.Path == "/v1/runs/run_1/stop":
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := newHermesClient(HermesConfig{URL: srv.URL, APIKey: "k", Model: "anthropic/claude-opus-5.5", Provider: "openrouter"})
	ctx := context.Background()
	input, instr := hermesWBSPrompt("job-1", "Портал")
	run, err := c.StartRun(ctx, hermesRunRequest{Input: input, Instructions: instr, Model: "anthropic/claude-opus-5.5"}, "job-1")
	if err != nil || run.RunID != "run_1" {
		t.Fatalf("start: %+v %v", run, err)
	}
	st, err := c.GetRun(ctx, "run_1")
	if err != nil || st.Status != "completed" || st.Output != "Готово" {
		t.Fatalf("get: %+v %v", st, err)
	}
	if u := st.Usage; u == nil || u.InputTokens != 1200 || u.OutputTokens != 300 || u.TotalTokens != 1500 || u.CacheReadTokens != 900 || u.empty() {
		t.Errorf("usage: %+v", st.Usage)
	}
	if !(*HermesUsage)(nil).empty() || !(&HermesUsage{}).empty() {
		t.Error("nil/zero usage must be empty")
	}
	if err := c.StopRun(ctx, "run_1"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(seen[0], "auth=Bearer k") || !strings.Contains(seen[0], "idem=job-1") || !strings.Contains(seen[0], `"model":"anthropic/claude-opus-5.5"`) || !strings.Contains(seen[0], "job-1") {
		t.Errorf("start request: %s", seen[0])
	}
}

// Пакетные search_norms и calc_norm_hours (ADR-037): один вызов вместо многих,
// компактный вывод без DoD.
func TestNormToolsBatch(t *testing.T) {
	m := &ArcspaceMCP{Norms: func(context.Context) normIndex { return hermesNorms() }}
	ctx := context.Background()
	_, found, err := m.searchNorms(ctx, nil, searchNormsArg{Queries: []string{"форма заявки", "REST API"}})
	if err != nil || len(found.Results) != 2 || len(found.Norms) != 0 {
		t.Fatalf("batch search: %+v %v", found, err)
	}
	if found.Results[0].Query != "форма заявки" || len(found.Results[0].Norms) == 0 || found.Results[0].Norms[0].ID != "UI-01" {
		t.Errorf("first query: %+v", found.Results[0])
	}
	for _, r := range found.Results {
		for _, n := range r.Norms {
			if n.DoD != "" {
				t.Errorf("compact result has DoD: %+v", n)
			}
		}
	}
	_, calc, err := m.calcNormHours(ctx, nil, calcNormArg{Items: []calcNormItem{{NormID: "API-01", Scale: 1.4}, {NormID: "NOPE", Scale: 1}}})
	if err != nil || len(calc.Items) != 2 || calc.Items[0].AppliedScale != 1.5 || calc.Items[0].FullHours != 24 || calc.Items[1].Error == "" {
		t.Errorf("batch calc: %+v %v", calc, err)
	}
}
