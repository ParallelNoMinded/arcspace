package api

import (
	"encoding/json"
	"strings"
	"testing"
)

const consC2 = `@startuml
Container(web_ui, "Web UI", "React")
Container(api_service, "API", "Go")
ContainerDb(postgres, "DB", "PostgreSQL")
System_Ext(crm, "CRM")
@enduml`

const consER = `@startuml
class "documents" as documents {
  +id : uuid
}
class "audit_logs" as audit_logs {
  +id : uuid
}
@enduml`

const consSpec = `openapi: 3.0.0
paths:
  /api/v1/documents:
    get:
      summary: list
  /api/v1/documents/{id}:
    get:
      summary: one
  /api/v1/reports:
    get:
      summary: reports
`

func consResult(t *testing.T) []byte {
	t.Helper()
	b, _ := json.Marshal(map[string]any{
		"c2Containers": map[string]any{"pumlCode": consC2},
		"_er":          map[string]any{"pumlCode": consER},
		"_api":         map[string]any{"openapiSpec": consSpec},
	})
	return b
}

func TestArchContextFrom(t *testing.T) {
	a := archContextFrom(consistencyInputFromResult(consResult(t)))
	if strings.Join(a.Containers, ",") != "api_service,postgres,web_ui" || strings.Join(a.ExternalSystems, ",") != "crm" {
		t.Errorf("containers/ext: %+v", a)
	}
	if strings.Join(a.Tables, ",") != "audit_logs,documents" || len(a.APIPaths) != 3 || !a.HasUI {
		t.Errorf("tables/paths/ui: %+v", a)
	}
	if apiResource("/api/v1/documents/{id}") != "documents" || apiResource("/v2/reports") != "reports" || identStem("categories") != "categor" {
		t.Error("apiResource/identStem")
	}
}

func TestHermesWBSConsistency(t *testing.T) {
	wbs := WBSFlatPayload{
		Phases:  []WBSPhase{{ID: "PH-1", Name: "MVP"}},
		Epics:   []WBSEpic{{ID: "EP-1", PhaseID: "PH-1", Name: "Документы"}},
		Stories: []WBSStory{{ID: "US-1", EpicID: "EP-1", Name: "Загрузка"}},
		Tasks: []WBSTask{
			{ID: "TSK-1", StoryID: "US-1", Name: "Разработать REST API документов: GET /documents", EstimatedHours: 6, RoleName: "Бэкенд-разработчик", EstimateRationale: "CRUD"},
			{ID: "TSK-2", StoryID: "US-1", Name: "Реализовать экран", EstimatedHours: 4, RoleName: "Фронтенд-разработчик", EstimateRationale: "экран"},
			{ID: "TSK-3", StoryID: "US-1", Name: "Setup monitoring dashboards", EstimatedHours: 8, RoleName: "DevOps-инженер"},
			{ID: "AIT-1", StoryID: "US-1", Track: TrackAI, Name: "Сгенерировать API документов и тесты", EstimatedHours: 9, RoleName: "Бэкенд-разработчик", EstimateRationale: "ИИ"},
		},
	}
	rep := CheckConsistency(consistencyWithWBS(consResult(t), wbs))
	got := map[string]string{}
	for _, f := range rep.Findings {
		got[f.Message] += f.Location + "; "
	}
	for msg, loc := range map[string]string{
		"Неконкретное название задачи":             "TSK-2",
		"Название задачи не на русском":            "TSK-3",
		"Нет обоснования оценки":                   "TSK-3",
		"Часы без норматива вне диапазона 0.5–6 ч": "AIT-1",
		"Ресурс API не упомянут в задачах WBS":     "/reports",
		"Таблица ERD не упомянута в задачах WBS":   "audit_logs",
	} {
		if !strings.Contains(got[msg], loc) {
			t.Errorf("finding %q at %q missing; got %v", msg, loc, got)
		}
	}
	if strings.Contains(got["Ресурс API не упомянут в задачах WBS"], "/documents") || strings.Contains(got["Таблица ERD не упомянута в задачах WBS"], "documents;") {
		t.Errorf("covered resource reported: %v", got)
	}
	c := summarizeConsistency(rep)
	if len(c.WBSFindings) != 6 || c.Score >= 100 {
		t.Errorf("summary: %+v", c)
	}

	// Без пометки Hermes — проверки формулировки и покрытия не применяются.
	in := consistencyWithWBS(consResult(t), wbs)
	in.WBSSource = ""
	for _, f := range CheckConsistency(in).Findings {
		if f.Message == "Неконкретное название задачи" || f.Message == "Ресурс API не упомянут в задачах WBS" {
			t.Errorf("builtin WBS got Hermes check: %+v", f)
		}
	}
}
