package api

import (
	"reflect"
	"strings"
	"testing"
)

func TestOrderDiagramTypes(t *testing.T) {
	got := orderDiagramTypes([]string{"sequence", "api", "c1", "er", "x"})
	if !reflect.DeepEqual(got, []string{"c1", "er", "api", "sequence", "x"}) {
		t.Fatalf("got %v", got)
	}
}

func TestC3TargetContainer(t *testing.T) {
	// voice_engine — 5 связей, api_gw — 4; БД и очереди не выбираются.
	target, ok := c3TargetContainer(parseC4(c2Example()))
	if !ok || target.ID != "voice_engine" {
		t.Fatalf("target = %+v", target)
	}
}

func TestDiagramContextRegistry(t *testing.T) {
	in := CheckInput{Diagrams: map[string]string{"c1": c1Example(), "c2": c2Example(), "er": erExample()}, Spec: apiMapExample()}
	stories := []WBSStory{{ID: "US-001", Name: "Запуск кампании обзвона"}}
	cases := map[string][]string{
		"c2":       {registryHeader, "- crm «Внешняя CRM»", "- platform «Платформа голосовых кампаний»"},
		"c3":       {"Container_Boundary(voice_engine, \"Голосовой движок\")", "- telephony «SIP-телефония»"},
		"deploy":   {"- scoring_svc «Сервис оценки» [Python / LLM]"},
		"er":       {"- pg_db «БД кампаний» [PostgreSQL 16]", "- US-001 Запуск кампании обзвона"},
		"api":      {"- call: id, campaign_id, phone, duration, created_at"},
		"sequence": {"История US-001", "- GET /calls/{}/scores", "- manager «Менеджер кампаний»"},
	}
	for tab, wants := range cases {
		got := diagramContextFor(tab, in, stories)
		for _, w := range wants {
			if !strings.Contains(strings.ToLower(got), strings.ToLower(w)) {
				t.Errorf("%s: no %q in\n%s", tab, w, got)
			}
		}
	}
	if got := diagramContextFor("c1", in, stories); got != "" {
		t.Errorf("c1 must have no registry, got %q", got)
	}
	if got := diagramContextFor("c3", CheckInput{Diagrams: map[string]string{}}, nil); got != "" {
		t.Errorf("no C2 → no C3 registry, got %q", got)
	}
}

func TestPromptUsesRegistryVerbatim(t *testing.T) {
	reg := diagramContextFor("deploy", CheckInput{Diagrams: map[string]string{"c2": c2Example()}}, nil)
	p := BuildPrompt(PTDeploy, "PRD", reg)
	if !strings.Contains(p, reg) || strings.Contains(p, "summary only") || strings.Contains(p, "AWS eu-west") {
		t.Fatal("deploy prompt must embed the registry and drop old contradictions")
	}
	raw := BuildPrompt(PTC3Components, "PRD", "@startuml\n@enduml")
	if !strings.Contains(raw, "id, названия и технологии её элементов используй 1-в-1") {
		t.Fatal("raw context must be framed as id source")
	}
}

func TestClosestStory(t *testing.T) {
	stories := []WBSStory{{ID: "US-1", Name: "Загрузка документа"}, {ID: "US-2", Name: "Поиск заявок по статусу"}}
	if got := closestStory(AIGeneratedTask{Name: "Фильтр поиска заявок"}, stories); got != "US-2" {
		t.Fatalf("got %s", got)
	}
	if got := closestStory(AIGeneratedTask{Name: "Что-то иное"}, stories); got != "US-1" {
		t.Fatalf("tie must pick the first story, got %s", got)
	}
}

func TestTasksArchContext(t *testing.T) {
	got := tasksArchContext(CheckInput{Diagrams: map[string]string{"c2": c2Example(), "er": erExample()}, Spec: apiMapExample()})
	for _, w := range []string{"archRefs", "таблицы: call, campaign, score", "/calls/{id}/scores", "api_gw"} {
		if !strings.Contains(got, w) {
			t.Errorf("no %q in %s", w, got)
		}
	}
}
