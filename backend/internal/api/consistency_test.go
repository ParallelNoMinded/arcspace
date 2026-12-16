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

func TestCheckConsistency_RollupMultipartJDBC(t *testing.T) {
	in := CheckInput{Diagrams: map[string]string{}}
	in.Diagrams["c2"] = "@startuml\nContainer(api, \"API\", \"Python / FastAPI\", \"d\")\n@enduml"
	in.Spec = "openapi: 3.0.3\ninfo:\n  title: T\n  version: 1.0.0\npaths:\n  /chat:\n    post:\n      summary: Chat\n      requestBody:\n        content:\n          application/json:\n            schema:\n              type: object\n              properties:\n                files:\n                  type: array\n                  items:\n                    type: string\n                    format: binary\n"
	in.WBS.Stories = json.RawMessage(`[{"id":"ST-1","epicId":"EP-1","name":"S","estimatedHours":4}]`)
	in.WBS.Epics = json.RawMessage(`[{"id":"EP-1","phaseId":"PH-1","name":"E"}]`)
	in.WBS.Phases = json.RawMessage(`[{"id":"PH-1","name":"P"}]`)
	in.WBS.Tasks = json.RawMessage(`[
	  {"id":"T-1","storyId":"ST-1","name":"A","estimatedHours":12,"roleName":"Бэкенд-разработчик"},
	  {"id":"T-2","storyId":"ST-1","name":"B","estimatedHours":4,"roleName":"Бэкенд-разработчик"}
	]`)
	rep := CheckConsistency(in)
	for _, want := range []struct{ cat, sev, sub string }{
		{"estimate", "major", "не сходится"},
		{"api", "major", "multipart"},
	} {
		if !hasFinding(rep, want.cat, want.sev, want.sub) {
			t.Errorf("missing %s/%s ~ %q", want.cat, want.sev, want.sub)
		}
	}
	// JDBC-case отдельно: нужен JDBC в тексте диаграмм
	in2 := CheckInput{Diagrams: map[string]string{
		"c3": "@startuml\nComponent(a, \"A\", \"Python\")\nRel(a, b, \"x\", \"JDBC\")\n@enduml",
	}}
	rep2 := CheckConsistency(in2)
	if !hasFinding(rep2, "stack", "major", "JDBC") {
		t.Error("missing stack/major JDBC finding")
	}
	// UI без фронтендера
	in3 := CheckInput{Diagrams: map[string]string{
		"c2": "@startuml\nContainer(web_ui, \"Web\", \"React\", \"d\")\n@enduml",
	}}
	in3.WBS.Tasks = json.RawMessage(`[{"id":"T-9","storyId":"ST-9","name":"API","estimatedHours":5,"roleName":"Бэкенд-разработчик"}]`)
	in3.WBS.Stories = json.RawMessage(`[{"id":"ST-9","epicId":"EP-9","name":"S"}]`)
	rep3 := CheckConsistency(in3)
	if !hasFinding(rep3, "estimate", "major", "фронтендера") {
		t.Error("missing estimate/major frontend-hours finding")
	}
}

func TestPRDSandboxStorage(t *testing.T) {
	const deploy = `Deployment_Node(dn_sandbox_pool, "Изолированный пул", "Без доступа в сеть") {
 Container(runner, "Исполнитель", "gVisor")
}
ContainerDb(db, "Данные", "PostgreSQL")
Container(api, "API", "Go")
`
	for _, tc := range []struct {
		rel     string
		blocked bool
	}{
		{"Rel_D(runner, db, \"Запись\", \"SQL\")", true},
		{"Rel_D(api, db, \"Запись\", \"SQL\")", false},
		{"Rel_D(api, runner, \"Запуск\", \"\")", false},
	} {
		in := CheckInput{PRD: "Код студента выполняется в изолированной среде без доступа в сеть.", Diagrams: map[string]string{"deploy": deploy + tc.rel}}
		rep := CheckConsistency(in)
		if (rep.Verdict == "fail") != tc.blocked {
			t.Errorf("%s: %+v", tc.rel, rep.Findings)
		}
	}
}

func TestPRDOperations(t *testing.T) {
	const spec = "openapi: 3.0.3\npaths:\n  /items/{itemId}:\n    get:\n      summary: Read\n  /jobs/{id}:cancel:\n    post: {summary: Cancel}\n"
	for _, tc := range []struct {
		prd      string
		mismatch bool
	}{
		{"Получить GET /api/v1/items/{id}.", false},
		{"GET /other, GET /items/{id}", false},
		{"POST /items/{id}", true},
		{"GET /orders", true},
		{"POST /jobs/{id}:cancel", false},
		{"Каталог", false},
	} {
		findings := prdConformanceFindings(CheckInput{PRD: tc.prd, Spec: spec})
		if (len(findings) > 0) != tc.mismatch {
			t.Errorf("%s: %+v", tc.prd, findings)
		}
	}
}

func TestPRDPartnerAPIDoesNotTriggerRepair(t *testing.T) {
	findings := prdConformanceFindings(CheckInput{PRD: "Вызвать у партнёра POST /notify", Spec: "paths:\n  /items:\n    get: {}"})
	tabs, _, _, _ := consistencyFeedback(nil, ConsistencyReport{Findings: findings})
	if len(findings) != 1 || len(tabs) != 0 {
		t.Fatalf("findings=%v repair=%v", findings, tabs)
	}
}

func TestCheckConsistency_C1ExternalSystems(t *testing.T) {
	const c1 = `System_Ext(crm, "CRM")`
	const c2 = `Container(api, "API", "Go")`
	const deploy = `Deployment_Node(runtime, "Runtime", "VM")`
	for _, tc := range []struct {
		name, c2, deploy string
		missing          bool
	}{
		{"C1 only", "", "", false},
		{"empty lower levels", " ", "\n", false},
		{"missing in C2", c2, "", true},
		{"missing in Deploy", "", deploy, true},
		{"present in C2", consC2, deploy, false},
		{"present in Deploy", c2, deploy + "\n" + c1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rep := CheckConsistency(CheckInput{Diagrams: map[string]string{"c1": c1, "c2": tc.c2, "deploy": tc.deploy}})
			if hasFinding(rep, "structure", "major", "c1: crm") != tc.missing {
				t.Errorf("findings: %+v", rep.Findings)
			}
		})
	}
}
