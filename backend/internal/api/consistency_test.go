package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func arbayseInput() CheckInput {
	in := CheckInput{Diagrams: map[string]string{}}
	in.Diagrams["c1"] = `@startuml
!include <C4/C4_Context>
Person(engineer, "Инженер", "desc")
System_Ext(crm, "CRM", "desc")
System(cfg, "Конфигуратор", "desc")
Rel(engineer, cfg, "uses", "HTTPS")
@enduml`
	in.Diagrams["c2"] = `@startuml
!include <C4/C4_Container>
System_Boundary(b, "B") {
Container(api, "API", "FastAPI", "d")
ContainerDb(pg, "DB", "PostgreSQL 16", "d")
}
System_Ext(crm, "CRM", "desc")
Rel(api, pg, "SQL", "SQL")
@enduml`
	in.Diagrams["c3"] = `@startuml
!include <C4/C4_Component>
Container_Boundary(svc, "API") {
Component(ctl, "Ctl", "Python", "d")
}
@enduml`
	in.Diagrams["deploy"] = `@startuml
!include <C4/C4_Deployment>
Deployment_Node(r, "AWS eu-west-1", "R") {
Container(api, "API", "FastAPI", "d")
ContainerDb(pgdb, "PG", "PostgreSQL", "d")
Container(admin_ui, "Admin", "React", "d")
Rel_D(admin_ui, pgdb, "SQL:5432", "SQL")
}
System_Ext(crm, "CRM", "d")
@enduml`
	in.Diagrams["sequence"] = `@startuml
actor u as u
participant s as s
u -> s: GET /api/motherboards/670
s --> u: 200 OK
@enduml`
	in.Diagrams["er"] = `@startuml
class "component" as component <<Table>> {
+id: UUID [PK]
+type: ENUM('motherboard', 'ram') [NOT NULL]
}
class "configuration" as configuration <<Table>> {
+id: UUID [PK]
+user_id: UUID [FK]
}
@enduml`
	in.Spec = "openapi: 3.0.3\ninfo:\n  title: T\npaths:\n  /configurations:\n    post:\n      summary: x\ncomponents:\n  schemas:\n    ConfigurationRequest:\n      type: object\n      properties:\n        type:\n          type: string\n          enum: [motherboard, cpu, memory]\n"
	in.WBS.Phases = json.RawMessage(`[{"id":"PH-1","name":"MVP"}]`)
	in.WBS.Epics = json.RawMessage(`[{"id":"EP-1","phaseId":"PH-1","name":"E"}]`)
	in.WBS.Stories = json.RawMessage(`[{"id":"ST-1","epicId":"EP-1","name":"S"}]`)
	in.WBS.Tasks = json.RawMessage(`[
	  {"id":"T-1","storyId":"ST-1","name":"Выгрузка в Excel","estimatedHours":12},
	  {"id":"T-2","storyId":"ST-1","name":"выгрузка  в   EXCEL","estimatedHours":12},
	  {"id":"T-3","storyId":"ST-1","name":"Парсинг","estimatedHours":103.19999999999999}
	]`)
	return in
}

func hasFinding(rep ConsistencyReport, cat, sev, substr string) bool {
	for _, f := range rep.Findings {
		if f.Category == cat && f.Severity == sev && strings.Contains(f.Message+f.Location, substr) {
			return true
		}
	}
	return false
}

func TestCheckConsistency_Findings(t *testing.T) {
	rep := CheckConsistency(arbayseInput())
	cases := []struct{ cat, sev, sub string }{
		{"security", "blocker", "напрямую"},
		{"stack", "blocker", "AWS"},
		{"api", "major", "/api/motherboards/670"},
		{"data", "major", "memory"},
		{"data", "blocker", "user_id"},
		{"estimate", "major", "Дублирующиеся"},
		{"estimate", "minor", "float"},
		{"structure", "major", "svc"},
	}
	for _, c := range cases {
		if !hasFinding(rep, c.cat, c.sev, c.sub) {
			t.Errorf("missing finding %s/%s ~ %q (got %d findings)", c.cat, c.sev, c.sub, len(rep.Findings))
		}
	}
	if rep.Verdict != "fail" {
		t.Errorf("verdict = %s, want fail", rep.Verdict)
	}
	if rep.Score >= 85 {
		t.Errorf("score = %d, want < 85 for this broken fixture", rep.Score)
	}
}

func TestScoreReport_Pass(t *testing.T) {
	rep := ScoreReport(nil)
	if rep.Verdict != "pass" || rep.Score != 100 {
		t.Errorf("empty findings should pass with 100, got %+v", rep)
	}
	rep2 := ScoreReport([]ConsistencyFinding{
		{Category: "api", Severity: "minor", Message: "m"},
	})
	if rep2.Verdict != "pass" || rep2.Score != 99 {
		t.Errorf("single minor should score 99, got %+v", rep2)
	}
}
