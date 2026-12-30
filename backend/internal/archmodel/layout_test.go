package archmodel

import "testing"

func TestValidateLayoutOK(t *testing.T) {
	puml := `@startuml
!include <C4/C4_Deployment>
Deployment_Node(dn_cloud, "Cloud.ru", "Регион") {
    Deployment_Node(dn_k8s, "Kubernetes", "Кластер") {
        Container(api, "API", "Go")
        ContainerDb(db, "БД", "PostgreSQL")
    }
}
Rel_D(api, db, "SQL", "TCP")
@enduml`
	rep := ValidateLayout(puml)
	if !rep.OK {
		t.Errorf("expected OK, got issues: %+v", rep.Issues)
	}
}

func TestValidateLayoutEmpty(t *testing.T) {
	rep := ValidateLayout("   ")
	if rep.OK {
		t.Error("empty schema must not be OK")
	}
	if len(rep.Issues) == 0 || rep.Issues[0].Code != "empty" {
		t.Errorf("issues = %+v, want code=empty", rep.Issues)
	}
}

func TestValidateLayoutUnbalanced(t *testing.T) {
	puml := `@startuml
Deployment_Node(dn_cloud, "Cloud.ru", "Регион") {
    Container(api, "API", "Go")
@enduml`
	rep := ValidateLayout(puml)
	if rep.OK {
		t.Error("unbalanced braces must not be OK")
	}
	found := false
	for _, is := range rep.Issues {
		if is.Code == "unbalanced" {
			found = true
		}
	}
	if !found {
		t.Errorf("issues = %+v, want code=unbalanced", rep.Issues)
	}
}

// Скобки внутри подписей не ломают баланс блоков.
func TestValidateLayoutBracesInLabels(t *testing.T) {
	puml := `@startuml
Deployment_Node(dn_cloud, "Cloud.ru {prod}", "Регион") {
    Container(api, "API {v2}", "Go")
}
@enduml`
	rep := ValidateLayout(puml)
	if !rep.OK {
		t.Errorf("braces in labels must not break balance: %+v", rep.Issues)
	}
}

func TestValidateLayoutDuplicateID(t *testing.T) {
	puml := `@startuml
Container(api, "API", "Go")
Container(api, "API v2", "Go")
@enduml`
	rep := ValidateLayout(puml)
	if rep.OK {
		t.Error("duplicate id must not be OK")
	}
	found := false
	for _, is := range rep.Issues {
		if is.Code == "duplicate-id" {
			found = true
		}
	}
	if !found {
		t.Errorf("issues = %+v, want code=duplicate-id", rep.Issues)
	}
}

func TestValidateLayoutDanglingRel(t *testing.T) {
	puml := `@startuml
Container(api, "API", "Go")
Rel_D(api, ghost, "вызов", "HTTP")
@enduml`
	rep := ValidateLayout(puml)
	if rep.OK {
		t.Error("dangling relation must not be OK")
	}
	found := false
	for _, is := range rep.Issues {
		if is.Code == "dangling-rel" {
			found = true
		}
	}
	if !found {
		t.Errorf("issues = %+v, want code=dangling-rel", rep.Issues)
	}
}

// Реальная схема из модели проходит валидацию.
func TestValidateLayoutModelDeploy(t *testing.T) {
	m := &Model{
		System: Node{ID: "system", Name: "Система"},
		Containers: []Container{
			{ID: "api", Name: "API", Tech: "Go", Kind: KindService},
			{ID: "db", Name: "БД", Tech: "PostgreSQL", Kind: KindDB},
		},
		Relations: []Rel{{From: "api", To: "db", Label: "SQL"}},
	}
	code, _ := renderDeploy(m)
	rep := ValidateLayout(code)
	if !rep.OK {
		t.Errorf("deploy schema must pass layout validation: %+v\n%s", rep.Issues, code)
	}
}
