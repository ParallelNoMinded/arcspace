package api

import (
	"testing"

	"arcspace/backend/internal/wbsplan"
)

func TestParseReferenceWBS(t *testing.T) {
	flat := `{"phases":[{"id":"PH-1","name":"Discovery"}],"epics":[{"id":"EP-1","phaseId":"PH-1","name":"Агенты"}],
		"stories":[{"id":"ST-1","epicId":"EP-1","name":"Проверка ДЗ"}],
		"tasks":[{"id":"T-1","storyId":"ST-1","name":"Оркестратор","estimatedHours":24},{"id":"T-2","storyId":"ST-1","name":"AI","estimatedHours":5,"track":"ai"}]}`
	ref, err := parseReferenceWBS([]byte(flat))
	if err != nil || len(ref) != 1 || ref[0].Phase != "Discovery" || ref[0].Hours != 24 {
		t.Fatalf("flat payload: %+v %v", ref, err)
	}
	list := `{"tasks":[{"phase":"MVP","name":"CI/CD","hours":10}]}`
	ref, err = parseReferenceWBS([]byte(list))
	if err != nil || len(ref) != 1 || ref[0].Phase != "MVP" || ref[0].Hours != 10 {
		t.Fatalf("task list: %+v %v", ref, err)
	}
	if _, err := parseReferenceWBS([]byte(`{"tasks":[]}`)); err == nil {
		t.Fatal("empty reference must fail")
	}
}

func TestAddPlanTasks(t *testing.T) {
	items := []wbsplan.Item{
		{ID: "node:store:db", Area: wbsplan.AreaStores, Target: "store:db", Work: "Развёртывание БД", NormID: "N-DB", Hours: 12, Basis: "§6.3", Decided: true},
		{ID: "ctl:ci", Area: wbsplan.AreaPipelines, Target: "ci", Work: "CI", Basis: "norm"},
		{ID: "ctl:tests", Area: wbsplan.AreaPipelines, Target: "tests", Work: "Автотесты", Basis: "norm"},
	}
	ph, ep, st, tk := addPlanTasks(nil, nil, nil, []WBSTask{{ID: "T-PLAT-1"}}, items)
	if len(ph) != 1 || len(ep) != 1 || ep[0].ID != platformEpicID || len(st) != 2 || len(tk) != 4 {
		t.Fatalf("structure: ph=%d ep=%d st=%d tk=%d", len(ph), len(ep), len(st), len(tk))
	}
	db := tk[1]
	if db.ID != "T-PLAT-2" || db.NormID != "N-DB" || db.NormScale != 1 || len(db.ArchRefs) != 1 || db.ArchRefs[0] != "db" {
		t.Fatalf("db task: %+v", db)
	}
	if tk[2].NormRisk != "pending" || tk[2].StoryID != tk[3].StoryID {
		t.Fatalf("pipeline tasks share a story and wait for a norm: %+v %+v", tk[2], tk[3])
	}
	// Повторное применение не создаёт второй эпик.
	_, ep2, _, _ := addPlanTasks(ph, ep, st, tk, items[:1])
	if len(ep2) != 1 {
		t.Fatalf("epic duplicated: %d", len(ep2))
	}
}
