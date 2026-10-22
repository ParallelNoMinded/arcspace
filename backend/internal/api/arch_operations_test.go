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
	"arcspace/backend/internal/artifacts"

	"go.yaml.in/yaml/v3"
)

func opsModel() *ArchModel {
	m := &ArchModel{System: ArchNode{ID: "edu", Name: "ИИ-агенты"},
		Actors:     []ArchNode{{ID: "student", Name: "Студент"}},
		Externals:  []ArchNode{{ID: "fm", Name: "Foundation Models"}},
		Containers: []ArchContainer{{ID: "web", Name: "Веб", Tech: "React", Kind: ckUI}, {ID: "api", Name: "API", Tech: "Go", Kind: ckService}, {ID: "db", Name: "PostgreSQL", Tech: "PostgreSQL", Kind: ckDB}},
		Tables: []ArchTable{{ID: "grades", Name: "Оценки", Fields: []ArchField{{Name: "id", Type: "uuid", PK: true}, {Name: "score", Type: "int", NotNull: true},
			{Name: "status", Type: "text", Enum: []string{"draft", "approved"}}, {Name: "created_at", Type: "timestamptz"}}}},
		Operations: []ArchOperation{
			{ID: "approve", Method: "post", Path: "grades/{id}/approve/", Summary: "Утвердить", ContainerID: "API", Tables: []string{"grades", "ghost"}, Stories: []string{"ST-3"}},
			{ID: "list_grades", Method: "GET", Path: "/grades", ContainerID: "db", Tables: []string{"grades"}, Stories: []string{"ST-2"}},
			{ID: "dup", Method: "POST", Path: "/grades/{id}/approve"},
			{ID: "bad", Method: "TRACE", Path: "/x"},
		},
		Scenarios: []ArchScenario{{ID: "grade", Name: "Проверка", StoryID: "ST-3", Steps: []ArchStep{
			{From: "student", To: "web", Label: "Открывает работу"},
			{From: "web", To: "api", Label: "Утверждение", OperationID: "approve"},
			{From: "api", To: "db", Label: "Сохраняет оценку"},
			{From: "api", To: "ghost", Label: "Неизвестный участник"},
		}}, {ID: "short", Name: "Короткий", Steps: []ArchStep{{From: "student", To: "web", Label: "Один шаг"}}}},
	}
	m.Normalize()
	return m
}

func TestOperationsNormalizeAndSpec(t *testing.T) {
	m := opsModel()
	if len(m.Operations) != 2 {
		t.Fatalf("ops: %+v", m.Operations)
	}
	ap := m.Operations[1]
	if ap.Method != "POST" || ap.Path != "/grades/{id}/approve" || ap.ContainerID != "api" || len(ap.Tables) != 1 {
		t.Fatalf("approve: %+v", ap)
	}
	if m.Operations[0].ContainerID != "api" { // db не владеет операциями — первый сервис
		t.Fatalf("owner: %+v", m.Operations[0])
	}
	spec := renderAPISpec(m)
	var doc struct {
		OpenAPI string                    `yaml:"openapi"`
		Paths   map[string]map[string]any `yaml:"paths"`
		Comp    struct {
			Schemas map[string]map[string]any `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal([]byte(spec), &doc); err != nil {
		t.Fatalf("spec is not YAML: %v\n%s", err, spec)
	}
	if doc.OpenAPI == "" || doc.Paths["/grades/{id}/approve"]["post"] == nil || doc.Comp.Schemas["Grades"] == nil {
		t.Fatalf("spec: %s", spec)
	}
	ops := specOperations(spec)
	if refs := ops["POST /grades/{id}/approve"]; len(refs) != 1 || !strings.EqualFold(refs[0], "ST-3") {
		t.Fatalf("x-stories: %v", ops)
	}
	if !looksLikeOpenAPIYAML(spec) {
		t.Fatal("spec must pass the OpenAPI check")
	}
	if renderAPISpec(m) != spec {
		t.Fatal("spec must be deterministic")
	}

	// Ручная правка контракта: новая операция переходит в модель.
	edited := strings.Replace(spec, "paths:\n", "paths:\n  /exports:\n    get:\n      operationId: export\n      responses:\n        '200':\n          description: OK\n", 1)
	if !absorbSpecEdits(m, edited) || len(m.Operations) != 3 {
		t.Fatalf("absorb: %+v", m.Operations)
	}
}

func TestScenariosNormalizeAndSequence(t *testing.T) {
	m := opsModel()
	if len(m.Scenarios) != 1 || len(m.Scenarios[0].Steps) != 3 {
		t.Fatalf("scenarios: %+v", m.Scenarios)
	}
	if got := m.Scenarios[0].Steps[1].Label; got != "POST /grades/{id}/approve (Утверждение)" {
		t.Fatalf("op step label: %q", got)
	}
	code, _ := renderSequence(m)
	for _, want := range []string{"actor \"Студент\" as student", "database \"PostgreSQL\" as db", "== Сценарий 1: Проверка (ST-3) ==", "web -> api: POST /grades/{id}/approve"} {
		if !strings.Contains(code, want) {
			t.Errorf("sequence lacks %q:\n%s", want, code)
		}
	}
	m.Normalize() // повторная нормализация не дублирует пояснение
	if got := m.Scenarios[0].Steps[1].Label; got != "POST /grades/{id}/approve (Утверждение)" {
		t.Fatalf("label after renormalize: %q", got)
	}
	tabs := renderAllModelTabs(m)
	if tabs["api"] == nil || tabs["api"].OpenAPISpec == "" || tabs["sequence"] == nil || tabs["sequence"].Source != diagramSourceModel {
		t.Fatalf("model tabs: %+v", tabs)
	}
}

// Изменились истории WBS — операции и сценарии строятся заново; не
// изменились — модель не вызывается.
func TestCompleteModelRebuildsOperationsOnStoriesChange(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		content := `{"operations":[{"id":"submit","method":"POST","path":"/homeworks","containerId":"api","stories":["ST-9"]}]}`
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "x", "object": "chat.completion", "created": 1, "model": "m",
			"choices": []any{map[string]any{"index": 0, "finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": content}}}})
	}))
	t.Cleanup(srv.Close)
	router := newFakeRouter(t, srv.URL)
	queue := ai.NewRequestQueue(2, time.Minute)
	stories := []WBSStory{{ID: "ST-2", Name: "Список"}, {ID: "ST-3", Name: "Утверждение"}}

	m := opsModel()
	m.Scenarios = nil
	m.Basis = map[string]string{artifacts.Stories: storiesFingerprint(stories)}
	n := modelNeeds{Operations: true, Stories: stories}
	if changed, err := completeModel(context.Background(), queue, router, m, "PRD", n); err != nil || changed || calls.Load() != 0 {
		t.Fatalf("same stories: changed=%v err=%v calls=%d", changed, err, calls.Load())
	}
	n.Stories = append(stories, WBSStory{ID: "ST-9", Name: "Сдача работы"})
	changed, err := completeModel(context.Background(), queue, router, m, "PRD", n)
	if err != nil || !changed || calls.Load() != 1 || len(m.Operations) != 1 || m.Operations[0].ID != "submit" {
		t.Fatalf("new stories: changed=%v err=%v calls=%d ops=%+v", changed, err, calls.Load(), m.Operations)
	}
}

func TestC3ContainerChoice(t *testing.T) {
	m := opsModel()
	m.Components = []ArchComponent{{ID: "router", ContainerID: "api", Name: "Роутер", Operations: []string{"approve", "ghost"}}}
	m.Normalize()
	if ops := m.Components[0].Operations; len(ops) != 1 || ops[0] != "approve" {
		t.Fatalf("component ops: %v", ops)
	}
	changed, err := completeModel(context.Background(), nil, nil, m, "", modelNeeds{C3Container: "web"})
	if err != nil || !changed {
		t.Fatalf("choose web: %v %v", changed, err)
	}
	if target, _ := m.C3Target(); target.ID != "web" {
		t.Fatalf("target: %s", target.ID)
	}
	if _, err := completeModel(context.Background(), nil, nil, m, "", modelNeeds{C3Container: "db"}); err == nil {
		t.Fatal("a database cannot be the C3 container")
	}
	m.C3Container = "api"
	m.Normalize()
	if !dropComponentsOf(m, "api") || len(m.Components) != 0 {
		t.Fatal("rebuild drops components of the target")
	}
}

// Граф проекта: история ← операция ← сервис и компонент.
func TestProjectGraphOperationsTrace(t *testing.T) {
	m := opsModel()
	m.Components = []ArchComponent{{ID: "grading", ContainerID: "api", Name: "Оценки", Operations: []string{"approve"}}}
	m.Normalize()
	resp := AnalysisResponse{ArchModel: m, API: &C4Diagram{OpenAPISpec: renderAPISpec(m)},
		WBSStories: []WBSStory{{ID: "ST-3", EpicID: "EP-1", Name: "Утверждение"}}}
	g := buildProjectGraph("# PRD\n", resp, nil)
	ix := g.Index()
	op := "operation:POST /grades/{id}/approve"
	served := map[string]bool{}
	for _, e := range ix.In[op] {
		served[e.From] = true
	}
	implements := false
	for _, e := range ix.Out[op] {
		implements = implements || e.To == "story:ST-3"
	}
	if !served["container:api"] || !served["component:grading"] || !implements {
		t.Fatalf("trace: in=%v out=%v", ix.In[op], ix.Out[op])
	}
}
