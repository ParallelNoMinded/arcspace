package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/api"
	"arcspace/backend/internal/plantuml"
)

func call(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer test")
	h.ServeHTTP(w, req)
	return w
}

func TestBoundaries(t *testing.T) {
	h := newHandler("test", nil, nil)
	for _, path := range []string{"/v1/diagrams", "/v1/diagrams/unknown"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
	for _, body := range []string{`{"requirements":" "}`, `{"requirements":"x","projectId":"project"}`, `{"requirements":"x","types":["c2","c2"]}`, `{"requirements":"x","types":["unknown"]}`, `{"requirements":"x"}{}`} {
		if w := call(h, "POST", "/v1/diagrams", body); w.Code != 400 {
			t.Fatalf("%s: %d", body, w.Code)
		}
	}
	if w := call(h, "POST", "/v1/diagrams", strings.Repeat("x", 1<<20+1)); w.Code != 413 {
		t.Fatal(w.Code)
	}
	for _, path := range []string{"/v1/diagrams/unknown", "/api/projects", "/api/jobs", "/api/render-puml"} {
		if w := call(h, "GET", path, ""); w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
}

func waitResult(t *testing.T, h http.Handler, path string) result {
	t.Helper()
	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		w := call(h, "GET", path, "")
		var out result
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		if out.Status != "running" {
			return out
		}
	}
	t.Fatal("job timed out")
	return result{}
}

func pipeline(t *testing.T, replies ...string) *api.JobProcessorSet {
	t.Helper()
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path %s", r.URL.Path)
		}
		model := replies[min(int(calls.Add(1))-1, len(replies)-1)]
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": model}, "finish_reason": "stop"}}})
	}))
	t.Cleanup(upstream.Close)
	t.Setenv("OPENROUTER_BASE_URL", upstream.URL+"/v1")
	t.Setenv("OPENROUTER_MODEL", "fixture")
	t.Setenv("OPENROUTER_API_KEY", "test")
	t.Setenv("MISTRAL_API_KEY", "")
	t.Setenv("AGENTROUTER_API_KEY", "")
	t.Setenv("OPENROUTER_MODEL2", "")
	router, err := diagramRouter()
	if err != nil {
		t.Fatal(err)
	}
	return &api.JobProcessorSet{Router: router, Queue: ai.NewRequestQueueFromEnv()}
}

const invalidModel = `{"system":{"name":"Каталог"},"containers":[{"id":"web_ui","kind":"ui","name":"Витрина"},{"id":"items_db","kind":"db","name":"Хранилище"}],"relations":[{"from":"web_ui","to":"items_db","label":"Читает","protocol":"SQL"}],"tables":[{"id":"item","name":"Товар","fields":[{"name":"id","type":"UUID","pk":true}]}]}`
const simpleModel = `{"system":{"name":"Каталог"},"containers":[{"id":"catalog_api","kind":"service","name":"Сервис каталога"}]}`

func generate(t *testing.T, types string, replies ...string) result {
	t.Helper()
	p := pipeline(t, replies...)
	h := newHandler("test", p.GenerateDiagrams, func(context.Context, string) (string, error) { return "<svg/>", nil })
	w := call(h, "POST", "/v1/diagrams", `{"requirements":"Каталог","types":`+types+`}`)
	if w.Code != 202 {
		t.Fatal(w.Code)
	}
	return waitResult(t, h, w.Header().Get("Location"))
}

func TestRepairReplacesAllViews(t *testing.T) {
	out := generate(t, `["c2","er"]`, invalidModel, simpleModel)
	if !strings.Contains(out.Diagrams["c2"].PumlCode, "catalog_api") || out.Errors["er"] != "insufficient_data" || out.Quality.Verdict != "pass" {
		t.Fatalf("unexpected repaired batch: %+v", out)
	}
}

func TestFinalQuality(t *testing.T) {
	for _, reply := range []string{"{}", invalidModel} {
		out := generate(t, `["c2"]`, invalidModel, reply)
		if out.Status != "partial" || out.Quality.Verdict != "fail" || out.Diagrams["c2"].SVG == "" || len(out.Quality.Findings) == 0 || out.Quality.Findings[0].Severity != "blocker" {
			t.Fatalf("missing unresolved blocker: %+v", out)
		}
	}
	out := generate(t, `["c2"]`, invalidModel, simpleModel)
	if out.Status != "done" || out.Quality.Verdict != "pass" || len(out.Quality.Findings) != 0 {
		t.Fatalf("stale findings: %+v", out)
	}
}

func TestOptionalStages(t *testing.T) {
	const operations = `{"operations":[{"id":"search","method":"GET","path":"/items","summary":"Поиск","containerId":"catalog_api"}]}`
	const components = `{"components":[{"id":"search_ctrl","name":"Поиск","tech":"Go"},{"id":"item_repo","name":"Хранилище","tech":"SQL"}]}`
	const empty = `{}`
	for _, tc := range []struct {
		name, types  string
		replies      []string
		failed, kept string
	}{
		{"api", `["c1","api","sequence","c3"]`, []string{simpleModel, empty, empty, components}, "api", "c3"},
		{"sequence", `["c1","api","sequence","c3"]`, []string{simpleModel, operations, empty, empty, components}, "sequence", "c3"},
		{"c3", `["c1","api","c3"]`, []string{simpleModel, operations, empty, empty}, "c3", "api"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := generate(t, tc.types, tc.replies...)
			if out.Status != "partial" || out.Errors[tc.failed] != "generation_failed" || out.Diagrams["c1"].SVG == "" {
				t.Fatalf("missing partial result: %+v", out)
			}
			if _, ok := out.Diagrams[tc.kept]; !ok {
				t.Fatalf("missing %s: %+v", tc.kept, out)
			}
			if tc.failed == "api" && out.Errors["sequence"] != "dependency_failed" {
				t.Fatal(out.Errors)
			}
			if tc.failed != "api" && out.Diagrams["api"].OpenAPISpec == "" {
				t.Fatal("lost OpenAPI")
			}
		})
	}
	out := generate(t, `["sequence"]`, simpleModel, empty)
	if out.Status != "failed" || out.Quality != nil || len(out.Errors) != 1 || out.Errors["sequence"] != "dependency_failed" {
		t.Fatal(out)
	}
}

func TestAsyncPipeline(t *testing.T) {
	// Only the upstream LLM is simulated when RUN_PLANTUML is set.
	const model = `{"system":{"id":"platform","name":"Каталог"},"actors":[{"id":"user","name":"Покупатель"}],"containers":[{"id":"catalog_api","name":"Каталог API","kind":"service","tech":"Go"}],"relations":[{"from":"user","to":"catalog_api","label":"Ищет товары","protocol":"HTTPS"}]}`
	p := pipeline(t, model, model)
	render := func(context.Context, string) (string, error) { return "<svg>Каталог</svg>", nil }
	if os.Getenv("RUN_PLANTUML") == "1" {
		t.Setenv("PLANTUML_SECURITY_PROFILE", "SANDBOX")
		render = plantuml.Render
	}
	h := newHandler("test", p.GenerateDiagrams, render)
	w := call(h, "POST", "/v1/diagrams", `{"requirements":"Каталог товаров, мониторинг Prometheus","types":["c1","c2","deploy","er"]}`)
	if w.Code != 202 {
		t.Fatal(w.Code)
	}
	out := waitResult(t, h, w.Header().Get("Location"))
	if out.Status != "partial" || out.Errors["er"] != "insufficient_data" || len(out.Diagrams) != 3 {
		t.Fatalf("%s %v", out.Status, out.Errors)
	}
	checkRenderedViews(t, out)
}

func checkRenderedViews(t *testing.T, out result) {
	t.Helper()
	for _, name := range []string{"c1", "c2", "deploy"} {
		d := out.Diagrams[name]
		if !strings.Contains(d.PumlCode, "Каталог") || !strings.Contains(html.UnescapeString(d.SVG), "Каталог") {
			t.Errorf("%s: %s %v", name, d.PumlCode, out.Errors)
		}
	}
	if len(out.Diagrams["deploy"].DeployViews) != 1 {
		t.Errorf("unexpected deploy views %v", out.Errors)
	}
	for _, view := range out.Diagrams["deploy"].DeployViews {
		if view.SVG == "" || view.PumlCode == out.Diagrams["deploy"].PumlCode {
			t.Error("missing distinct deploy view")
		}
	}
}

func TestCapacityAndFailures(t *testing.T) {
	release := make(chan struct{})
	h := newHandler("test", func(context.Context, string, string, []string, bool) (*api.DiagramBatch, error) {
		<-release
		return nil, errors.New("upstream private details")
	}, nil)
	submit := func() *httptest.ResponseRecorder { return call(h, "POST", "/v1/diagrams", `{"requirements":"test"}`) }
	a, b, c := submit(), submit(), submit()
	close(release)
	if a.Code != 202 || b.Code != 202 || c.Code != 429 {
		t.Fatal(a.Code, b.Code, c.Code)
	}
	for _, w := range []*httptest.ResponseRecorder{a, b} {
		path := w.Header().Get("Location")
		if waitResult(t, h, path).Status != "failed" || strings.Contains(call(h, "GET", path, "").Body.String(), "private") {
			t.Fatal("unexpected failure response")
		}
	}
}

func TestDiagramLayout(t *testing.T) {
	// Echo the actual renderer input to check both the SVG path and the download.
	s := service{render: func(_ context.Context, code string) (string, error) { return code, nil }}
	const deploy = `@startuml
!include <C4/C4_Deployment>
Deployment_Node(app, "App", "VM")
System_Ext(ext, "External")
Rel(app, ext, "HTTPS")
@enduml`
	out := s.result(context.Background(), &api.DiagramBatch{Tabs: map[string]*api.C4Diagram{
		"c2":       {PumlCode: "@startuml\nrectangle A\n@enduml"},
		"deploy":   {PumlCode: deploy, DeployViews: map[string]string{"network": deploy, "delivery": deploy, "operations": deploy}},
		"sequence": {PumlCode: "@startuml\nLAYOUT_TOP_DOWN()\nparticipant A\n@enduml"},
	}})
	check := func(name string, a artifact) {
		t.Helper()
		if strings.Count(a.SVG, "skinparam linetype ortho") != 1 || a.PumlCode != a.SVG {
			t.Errorf("%s: expected one orthogonal layout in render input and matching download", name)
		}
	}
	check("c2", out.Diagrams["c2"])
	check("sequence", out.Diagrams["sequence"])
	if strings.Contains(out.Diagrams["sequence"].PumlCode, "LAYOUT_TOP_DOWN()") {
		t.Error("sequence retained C4 layout")
	}
	runtime := out.Diagrams["deploy"]
	for _, name := range []string{"runtime", "network", "delivery", "operations"} {
		a := runtime
		if name != "runtime" {
			a = runtime.DeployViews[name]
		}
		check(name, a)
		if !strings.Contains(a.PumlCode, "Rel_R(app, ext,") {
			t.Errorf("%s: missing direction for external system", name)
		}
	}
}

func TestPartialRender(t *testing.T) {
	s := service{render: func(context.Context, string) (string, error) { return "", errors.New("bad diagram") }}
	out := s.result(context.Background(), &api.DiagramBatch{Tabs: map[string]*api.C4Diagram{"c1": {PumlCode: "source"}, "api": {OpenAPISpec: "spec"}}})
	if out.Status != "partial" || out.Errors["c1"] != "render_failed" || out.Diagrams["c1"].PumlCode != "source" || out.Diagrams["api"].OpenAPISpec != "spec" {
		t.Fatal(out)
	}
}

func TestRepairStageFailureKeepsOriginalBatch(t *testing.T) {
	const base = `{"system":{"name":"Каталог"},"actors":[{"id":"user","name":"Покупатель"}],"containers":[{"id":"catalog_api","kind":"service","name":"Сервис каталога"}]}`
	const ops = `{"operations":[{"id":"search","method":"GET","path":"/items","summary":"Поиск","containerId":"catalog_api"}]}`
	const scenarios = `{"scenarios":[{"id":"search","steps":[{"from":"user","to":"catalog_api","label":"GET /missing"},{"from":"catalog_api","to":"user","label":"Ответ"}]}]}`
	out := generate(t, `["api","sequence"]`, base, ops, scenarios, base, "{}")
	if out.Status != "partial" || !strings.Contains(out.Diagrams["api"].OpenAPISpec, "/items") || !strings.Contains(out.Diagrams["sequence"].PumlCode, "GET /missing") || out.Quality == nil || len(out.Quality.Findings) == 0 {
		t.Fatalf("lost original batch: %+v", out)
	}
}

func TestDiagramRouterValidation(t *testing.T) {
	t.Setenv("MISTRAL_API_KEY", "")
	t.Setenv("AGENTROUTER_API_KEY", "")
	for _, tc := range []struct{ key, model, base string }{
		{" ", "fixture", "https://example.org"},
		{"test", " ", "https://example.org"},
		{"test", "fixture", "invalid"},
		{"test", "fixture", "https://example.org/v1?"},
		{"test", "fixture", "https://example.org/v1#"},
		{"test", "fixture", "https://example.org:99999/v1"},
	} {
		t.Setenv("OPENROUTER_API_KEY", tc.key)
		t.Setenv("OPENROUTER_MODEL", tc.model)
		t.Setenv("OPENROUTER_BASE_URL", tc.base)
		if _, err := diagramRouter(); err == nil {
			t.Fatal("expected invalid provider to prevent startup")
		}
	}
}

func TestDeployChecksOriginalPRD(t *testing.T) {
	const sandbox = `{"system":{"name":"Практикум"},"containers":[{"id":"runner","kind":"service","name":"Песочница","tech":"gVisor"}]}`
	const cloud = `{"system":{"name":"Каталог"},"containers":[{"id":"catalog_api","kind":"service","name":"API","tech":"Cloud.ru Functions"}]}`
	const isolation = "Код студента выполняется в изолированной среде без доступа в сеть."
	for _, tc := range []struct{ name, prd, first, updated, threshold, wantStatus, wantVerdict string }{
		{"missing sandbox", isolation, simpleModel, simpleModel, "0", "partial", "fail"},
		{"fixed sandbox", isolation, simpleModel, sandbox, "0", "done", "pass"},
		{"wrong cloud", "Размещение только в Yandex Cloud.", cloud, cloud, "0", "partial", "fail"},
		{"lossy summary", isolation, "Приложение для студентов", simpleModel, "1", "partial", "fail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PRD_SUMMARY_TOKENS", tc.threshold)
			p := pipeline(t, tc.first, tc.updated)
			h := newHandler("test", p.GenerateDiagrams, func(context.Context, string) (string, error) { return "<svg/>", nil })
			w := call(h, "POST", "/v1/diagrams", `{"requirements":"`+tc.prd+`","types":["deploy"]}`)
			out := waitResult(t, h, w.Header().Get("Location"))
			if out.Status != tc.wantStatus || out.Quality == nil || out.Quality.Verdict != tc.wantVerdict {
				t.Fatalf("%s: %+v", out.Status, out.Quality)
			}
			if tc.wantVerdict == "fail" && (len(out.Quality.Findings) == 0 || out.Quality.Findings[0].Severity != "blocker") {
				t.Fatal(out.Quality.Findings)
			}
		})
	}
}

func TestBadModelLogOmitsResponse(t *testing.T) {
	const marker = "SYNTHETIC_PRIVATE_RESPONSE"
	p := pipeline(t, marker)
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(diagramLogger(&logs))
	defer slog.SetDefault(old)
	if _, err := p.GenerateDiagrams(context.Background(), "fixture-job", "Каталог", []string{"c2"}, false); err == nil {
		t.Fatal("invalid model accepted")
	}
	// Проверяем также диагностику с телом ошибки HTTP от общего роутера.
	slog.Warn("default provider failed", "error", errors.New(marker))
	const model = `{"system":{"name":"Каталог"},"containers":[{"id":"private_service","kind":"service","name":"API"},{"id":"items_db","kind":"db","name":"База"}]}`
	const components = `{"components":[{"id":"items_db","name":"База"},{"id":"repo","name":"Запросы"}]}`
	generate(t, `["c3"]`, model, components)
	got := logs.String()
	if strings.Contains(got, "private_service") || !strings.Contains(got, "dropped") || strings.Contains(got, marker) || !strings.Contains(got, "fixture-job") || !strings.Contains(got, "invalid_json") {
		t.Error("expected job and reason without raw response")
	}
}

func TestDiagramDeadlines(t *testing.T) {
	for _, stage := range []string{"model", "repair", "render"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				generate := func(ctx context.Context, _ string, _ string, _ []string, _ bool) (*api.DiagramBatch, error) {
					if stage != "render" {
						<-ctx.Done()
					}
					if stage == "model" {
						return nil, ctx.Err()
					}
					return &api.DiagramBatch{Tabs: map[string]*api.C4Diagram{"c1": {PumlCode: "source"}}}, nil
				}
				render := func(ctx context.Context, _ string) (string, error) {
					if stage == "render" {
						<-ctx.Done()
					}
					return "<svg/>", ctx.Err()
				}
				h := newHandler("test", generate, render)
				w := call(h, "POST", "/v1/diagrams", `{"requirements":"test","types":["c1"]}`)
				time.Sleep(28*time.Minute + 59*time.Second)
				if !strings.Contains(call(h, "GET", w.Header().Get("Location"), "").Body.String(), `"running"`) {
					t.Fatal("job must still be running before minute 29")
				}
				time.Sleep(time.Minute + 2*time.Second)
				raw := call(h, "GET", w.Header().Get("Location"), "").Body.Bytes()
				var out result
				if err := json.Unmarshal(raw, &out); err != nil {
					t.Fatal(err)
				}
				switch stage {
				case "model":
					if out.Status != "failed" || !bytes.Contains(raw, []byte(`"timeout"`)) {
						t.Fatal(string(raw))
					}
				case "repair":
					if out.Diagrams["c1"].SVG == "" {
						t.Fatal(string(raw))
					}
				case "render":
					if out.Status != "partial" || out.Diagrams["c1"].PumlCode != "source" || out.Errors["c1"] != "render_failed" {
						t.Fatal(string(raw))
					}
				}
			})
		})
	}
}

func TestWrappedArchModel(t *testing.T) {
	out := generate(t, `["c2"]`, `{"archModel":`+simpleModel+`}`)
	if !strings.Contains(out.Diagrams["c2"].PumlCode, "catalog_api") {
		t.Fatalf("wrapped model lost: %s", out.Status)
	}
}

func TestModelFailureCodes(t *testing.T) {
	p := pipeline(t, `{"archModel":{"system":{"name":"private"}}}`)
	for code, generate := range map[string]generator{
		"invalid_model": p.GenerateDiagrams,
		"provider_failed": func(context.Context, string, string, []string, bool) (*api.DiagramBatch, error) {
			return nil, errors.Join(ai.ErrAllProvidersFailed, errors.New("private"))
		},
	} {
		h := newHandler("test", generate, nil)
		w := call(h, "POST", "/v1/diagrams", `{"requirements":"test","types":["c2"]}`)
		path := w.Header().Get("Location")
		out := waitResult(t, h, path)
		raw := call(h, "GET", path, "").Body.String()
		if out.Status != "failed" || !strings.Contains(raw, `"error":"`+code+`"`) || strings.Contains(raw, "private") {
			t.Errorf("%s: %s", code, raw)
		}
	}
}
