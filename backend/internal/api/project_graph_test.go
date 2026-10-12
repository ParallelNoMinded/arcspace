package api

import (
	"strings"
	"testing"

	"arcspace/backend/internal/archgraph"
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
	g := buildProjectGraph(prd, resp)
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
