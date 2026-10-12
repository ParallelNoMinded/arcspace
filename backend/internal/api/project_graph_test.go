package api

import (
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/archgraph"
	"arcspace/backend/internal/passport"
)

func TestBuildProjectGraph(t *testing.T) {
	m := platformModel()
	attachPlatform(m, platformPRD)
	m.Tables = []ArchTable{{ID: "grades", Name: "Оценка", Fields: []ArchField{{Name: "id", Type: "UUID", PK: true}}}}
	prd := platformPRD + "\n#### EP-04-ST-06: Утверждение оценки преподавателем\nАвтопроверка ставит балл.\n"
	resp := AnalysisResponse{
		ArchModel:  m,
		WBSPhases:  []WBSPhase{{ID: "ph1", Name: "Разработка"}},
		WBSEpics:   []WBSEpic{{ID: "EP-04", PhaseID: "ph1", Name: "Автопроверка"}},
		WBSStories: []WBSStory{{ID: "EP-04-ST-06", EpicID: "EP-04", Name: "Утверждение оценки преподавателем"}, {ID: "EP-04-ST-07", EpicID: "EP-04", Name: "Выгрузка оценок"}},
		WBSTasks: []WBSTask{
			{ID: "t1", StoryID: "EP-04-ST-06", Name: "Эндпоинт утверждения", EstimatedHours: 6, ArchRefs: []string{"api", "/grades/{id}/approve"}, NormID: "N-API-01", NormTitle: "REST-эндпоинт"},
		},
		API: &C4Diagram{OpenAPISpec: "openapi: 3.0.3\npaths:\n  /grades/{id}/approve:\n    post:\n      summary: Утвердить\n      x-stories: [EP-04-ST-06]\n"},
	}
	g := buildProjectGraph(prd, resp, nil)
	ix := g.Index()
	id := archgraph.NodeID

	for _, want := range []string{
		id(archgraph.KindPlatform, "cloud_ru"), id(archgraph.KindEnv, "dev"), id(archgraph.KindEnv, "demo"),
		id(archgraph.KindZone, "sandbox"), id(archgraph.KindSecurity, "secrets"), id(archgraph.KindStore, "db"),
		id(archgraph.KindTable, "grades"), id(archgraph.KindOperation, "POST /grades/{id}/approve"), id(archgraph.KindNorm, "N-API-01"),
	} {
		if _, ok := ix.Nodes[want]; !ok {
			t.Errorf("missing node %s", want)
		}
	}
	if p := ix.Nodes[id(archgraph.KindPlatform, "cloud_ru")].Provenance; p.Source != archgraph.SourcePRD || p.Ref == "" {
		t.Errorf("platform provenance = %+v", p)
	}
	if p := ix.Nodes[id(archgraph.KindStory, "EP-04-ST-06")].Provenance; p.Ref != "EP-04-ST-06" {
		t.Errorf("story cites %q, want its PRD section", p.Ref)
	}
	has := func(from, to string, k archgraph.EdgeKind) bool {
		for _, e := range ix.Out[from] {
			if e.To == to && e.Kind == k {
				return true
			}
		}
		return false
	}
	op := id(archgraph.KindOperation, "POST /grades/{id}/approve")
	if !has(op, id(archgraph.KindStory, "EP-04-ST-06"), archgraph.EdgeImplements) {
		t.Error("operation does not implement its story")
	}
	task := id(archgraph.KindTask, "t1")
	if !has(task, id(archgraph.KindContainer, "api"), archgraph.EdgeRealizes) || !has(task, op, archgraph.EdgeRealizes) {
		t.Error("task archRefs not linked")
	}

	var msgs []string
	for _, f := range archgraph.Validate(g) {
		msgs = append(msgs, f.Message)
	}
	all := strings.Join(msgs, "\n")
	if !strings.Contains(all, "«Выгрузка оценок» не реализована") {
		t.Errorf("uncovered story not reported:\n%s", all)
	}
	if strings.Contains(all, "несуществующему узлу") {
		t.Errorf("dangling edges:\n%s", all)
	}
}

func TestProjectGraphPassportCausality(t *testing.T) {
	pass := &passport.Passport{
		Facts: []passport.Fact{{ID: "F01", Dim: "stores", Key: "Данные", Value: "в контуре Cloud.ru", Status: "locked", Citation: passport.Citation{Section: "§6.3"}}},
		Gaps: []passport.Gap{
			{ID: "G1", Dim: "stores", Title: "Поиск по базе знаний", Status: "open",
				Alternatives: []passport.Alternative{{ID: "a", Name: "Managed RAG Cloud.ru"}, {ID: "b", Name: "pgvector"}, {ID: "c", Name: "Qdrant"}}},
			{ID: "G2", Dim: "pipelines", Title: "IaC", Status: "open", Alternatives: []passport.Alternative{{ID: "a", Name: "Terraform"}}},
		},
	}
	if _, err := pass.Decide("G1", "a", "", "head", time.Now()); err != nil {
		t.Fatal(err)
	}
	base := &ArchModel{System: ArchNode{ID: "edu", Name: "Платформа"}, Containers: []ArchContainer{{ID: "api", Name: "API", Tech: "FastAPI"}}}
	base.Normalize()
	before := buildProjectGraph("# PRD\n", AnalysisResponse{ArchModel: base}, pass)

	next := base.clone()
	next.Containers = append(next.Containers, ArchContainer{ID: "kb", Name: "Managed RAG", Tech: "Cloud.ru"}, ArchContainer{ID: "gw", Name: "API Gateway", Tech: "Kong"})
	next.Normalize()
	after := buildProjectGraph("# PRD\n", AnalysisResponse{ArchModel: next}, pass)
	ix := after.Index()

	dec := archgraph.NodeID(archgraph.KindDecision, "ADR-P1")
	if _, ok := ix.Nodes[dec]; !ok {
		t.Fatal("decision node missing")
	}
	implied := false
	for _, e := range ix.Out[dec] {
		implied = implied || (e.Kind == archgraph.EdgeImplies && e.To == archgraph.NodeID(archgraph.KindContainer, "kb"))
	}
	if !implied {
		t.Error("decision does not imply the Managed RAG container")
	}
	if len(ix.In[dec]) == 0 || ix.In[dec][0].From != archgraph.NodeID(archgraph.KindConstraint, "F01") {
		t.Errorf("constraint edge missing: %+v", ix.In[dec])
	}
	if _, ok := ix.Nodes[archgraph.NodeID(archgraph.KindAssumption, "G2")]; !ok {
		t.Error("open gap is not an assumption node")
	}

	normal := map[string]bool{}
	for _, c := range archgraph.Diff(before, after) {
		if c.Op == "added" && c.Edge == nil {
			normal[c.NodeID] = c.Normal
		}
	}
	if !normal[archgraph.NodeID(archgraph.KindContainer, "kb")] {
		t.Error("container from a decision must be normal drift")
	}
	if v, ok := normal[archgraph.NodeID(archgraph.KindContainer, "gw")]; !ok || v {
		t.Error("container without a source must be abnormal drift")
	}
}
