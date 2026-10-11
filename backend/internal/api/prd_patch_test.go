package api

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestDiffRequirements(t *testing.T) {
	old := "# PRD\n- Менеджер создаёт кампанию\n- Отчёт по звонкам\n- Отчёт по звонкам\n"
	cur := "# PRD\n- Менеджер создаёт кампанию\n- Отчёт по звонкам\n- Экспорт в CRM\n"
	d := diffRequirements(old, cur)
	if !reflect.DeepEqual(d.Added, []string{"Экспорт в CRM"}) || !reflect.DeepEqual(d.Removed, []string{"Отчёт по звонкам"}) {
		t.Fatalf("diff = %+v", d)
	}
	if !diffRequirements(old, old).empty() {
		t.Fatal("same PRD must give empty diff")
	}
	// Форматирование (маркеры списков, пробелы, регистр ё) — не изменение.
	if !diffRequirements("* Отчёт   по звонкам", "- отчет по звонкам").empty() {
		t.Fatal("formatting-only change must give empty diff")
	}
}

func TestDolyaScopeRoundTrip(t *testing.T) {
	ph, ep, st, _ := wbsFixture()
	ph2, ep2, st2 := flattenDolyaScope(toDolyaScope(ph, ep, st))
	if len(ph2) != 1 || len(ep2) != 1 || len(st2) != 1 || st2[0].Name != st[0].Name || st2[0].EpicID != ep2[0].ID {
		t.Fatalf("round trip: %+v %+v %+v", ph2, ep2, st2)
	}
}

func TestCarryTasks(t *testing.T) {
	base := []WBSStory{
		{ID: "US-001", Name: "Создание кампании", Description: "d1"},
		{ID: "US-002", Name: "Отчёт", Description: "d2"},
	}
	tasks := []WBSTask{
		{ID: "T-0007", StoryID: "US-001", Name: "API"},
		{ID: "T-0009", StoryID: "US-002", Name: "Отчёт API"},
		{ID: "AI-0003", StoryID: "US-001", Name: "AI API", Track: TrackAI},
	}
	// Новая структура: история «Создание кампании» сдвинулась (US-002), «Отчёт» изменён.
	stories := []WBSStory{
		{ID: "US-001", Name: "Экспорт в CRM"},
		{ID: "US-002", Name: "Создание кампании", Description: "d1"},
		{ID: "US-003", Name: "Отчёт", Description: "d2 изменено"},
	}
	got, kept := carryTasks(base, tasks, stories)
	if kept != 1 || len(got) != 2 {
		t.Fatalf("kept=%d tasks=%+v", kept, got)
	}
	if got[0].StoryID != "US-002" || got[0].ID != taskIDPrefix(TrackFull)+"-0001" || got[1].ID != taskIDPrefix(TrackAI)+"-0001" {
		t.Fatalf("tasks must move to the new story id and be renumbered: %+v", got)
	}
}

func TestPatchArchModelUnchanged(t *testing.T) {
	base := fixtureModel()
	base.Rev = 5
	m, err := patchArchModel(context.Background(), nil, nil, base, reqDiff{}, "PRD")
	if err != nil || m.Rev != 0 || renderModelTab(m, "c2").PumlCode != renderModelTab(base, "c2").PumlCode {
		t.Fatalf("unchanged PRD must copy the model (new project, rev 0): %v", err)
	}
}

func TestDBFindPrdBaseline(t *testing.T) {
	pool := testDB(t)
	doc := "doc-" + time.Now().Format("150405.000000")
	m := fixtureModel()
	ph, ep, st, tk := wbsFixture()
	pid := newTestProject(t, pool, map[string]any{
		"prdSource": map[string]any{"system": "sirin", "documentId": doc, "revision": 3},
		"archModel": m, "wbsPhases": ph, "wbsEpics": ep, "wbsStories": st, "wbsTasks": tk,
	})
	b := findPrdBaseline(context.Background(), pool, EnqueueAnalysisReq{PrdSource: &PrdSource{System: "sirin", DocumentID: doc, Revision: 4}})
	if b == nil || b.ProjectID != pid || b.Model == nil || len(b.Stories) != 1 || len(b.Tasks) != 3 {
		t.Fatalf("baseline = %+v", b)
	}
	if findPrdBaseline(context.Background(), pool, EnqueueAnalysisReq{PrdSource: &PrdSource{System: "sirin", DocumentID: "other"}}) != nil {
		t.Fatal("other document has no baseline")
	}
	if b := findPrdBaseline(context.Background(), pool, EnqueueAnalysisReq{BaseProjectID: pid}); b == nil || b.ProjectID != pid {
		t.Fatal("explicit base project")
	}
}

// Ревью: цифры требования — не маркер списка; дубли историй — один к одному.
func TestPatchReviewCases(t *testing.T) {
	d := diffRequirements("- 5 пользователей\n1. Вход по 2FA", "- 50 пользователей\n2) Вход по 2FA")
	if !reflect.DeepEqual(d.Added, []string{"50 пользователей"}) || !reflect.DeepEqual(d.Removed, []string{"5 пользователей"}) {
		t.Fatalf("diff = %+v", d)
	}
	base := []WBSStory{{ID: "US-001", Name: "Отчёт"}, {ID: "US-002", Name: "Отчёт"}}
	tasks := []WBSTask{{ID: "T-1", StoryID: "US-001"}, {ID: "T-2", StoryID: "US-002"}}
	got, kept := carryTasks(base, tasks, []WBSStory{{ID: "US-010", Name: "Отчёт"}, {ID: "US-011", Name: "Отчёт"}})
	if kept != 2 || got[0].StoryID != "US-010" || got[1].StoryID != "US-011" {
		t.Fatalf("duplicates must map one to one: kept=%d %+v", kept, got)
	}
}
