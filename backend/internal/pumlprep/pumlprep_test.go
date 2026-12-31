package pumlprep

import (
	"strings"
	"testing"
)

// Код без @startuml оборачивается в @startuml/@enduml.
func TestPrepareWrapsBareCode(t *testing.T) {
	got := Prepare("Container(a, \"API\", \"Go\", \"Сервис\")")
	if !strings.HasPrefix(got, "@startuml") {
		t.Errorf("must start with @startuml:\n%s", got)
	}
	if !strings.HasSuffix(got, "@enduml") {
		t.Errorf("must end with @enduml:\n%s", got)
	}
}

// skinparam linetype ortho добавляется после @startuml.
func TestPrepareAddsOrtho(t *testing.T) {
	got := Prepare("@startuml\nContainer(a)\n@enduml")
	if !strings.Contains(got, "skinparam linetype ortho") {
		t.Errorf("must add ortho:\n%s", got)
	}
}

// Незакрытый @startuml — добавляется @enduml.
func TestPrepareClosesUnclosed(t *testing.T) {
	got := Prepare("@startuml\nContainer(a)")
	if !strings.HasSuffix(got, "@enduml") {
		t.Errorf("must close unclosed:\n%s", got)
	}
}

// Sequence-диаграмма: LAYOUT_TOP_DOWN убирается.
func TestPrepareSequence(t *testing.T) {
	code := "@startuml\n!include <C4/C4_Sequence>\nLAYOUT_TOP_DOWN()\nactor user\nparticipant api\nuser -> api: запрос\n@enduml"
	got := Prepare(code)
	if strings.Contains(got, "LAYOUT_TOP_DOWN()") {
		t.Errorf("sequence must not contain LAYOUT_TOP_DOWN:\n%s", got)
	}
	if !strings.Contains(got, "actor user") {
		t.Errorf("sequence content lost:\n%s", got)
	}
}

// Deploy-диаграмма: hidden-связи между верхними узлами и Rel_D.
func TestPrepareDeploy(t *testing.T) {
	code := `@startuml
!include <C4/C4_Deployment>
Deployment_Node(dn_cloud, "Cloud.ru", "Облако") {
  Deployment_Node(dn_app, "Приложение", "Go")
}
Deployment_Node(dn_ext, "Внешняя", "Банк")
Rel(dn_cloud, dn_ext, "Вызов")
@enduml`
	got := Prepare(code)
	if !strings.Contains(got, "-[hidden]D->") {
		t.Errorf("deploy must add hidden links:\n%s", got)
	}
	if !strings.Contains(got, "Rel_D(") {
		t.Errorf("deploy must normalize Rel to Rel_D:\n%s", got)
	}
}

// System_Ext справа — Rel_R, слева — Rel_L.
func TestPrepareRelDirections(t *testing.T) {
	code := `@startuml
!include <C4/C4_Deployment>
Deployment_Node(dn_cloud, "Cloud.ru", "Облако") {
  Container(api, "API", "Go", "Сервис")
}
System_Ext(bank, "Банк", "Внешняя")
Rel(api, bank, "Вызов")
Rel(bank, api, "Ответ")
@enduml`
	got := Prepare(code)
	if !strings.Contains(got, "Rel_R(api, bank") {
		t.Errorf("System_Ext on right must be Rel_R:\n%s", got)
	}
	if !strings.Contains(got, "Rel_L(bank, api") {
		t.Errorf("System_Ext on left must be Rel_L:\n%s", got)
	}
}

// Сокращение подписей: «port 6379» → «:6379», « — » → «:».
func TestPrepareShortensLabels(t *testing.T) {
	code := `@startuml
!include <C4/C4_Deployment>
Deployment_Node(dn_cloud, "Cloud.ru", "Облако") {
  Container(api, "API", "Go", "Сервис")
  ContainerDb(db, "БД", "PostgreSQL", "Данные")
}
Rel(api, db, "Redis — port 6379")
@enduml`
	got := Prepare(code)
	if !strings.Contains(got, ":6379") {
		t.Errorf("port label must be shortened:\n%s", got)
	}
	if strings.Contains(got, " — port ") {
		t.Errorf("long port label must be gone:\n%s", got)
	}
}

// Обычная C4-схема не ломается.
func TestPreparePlainC4(t *testing.T) {
	code := "@startuml\n!include <C4/C4_Container>\nPerson(user, \"Пользователь\", \"Клиент\")\nSystem(platform, \"Платформа\", \"Описание\")\nRel(user, platform, \"Использует\")\n@enduml"
	got := Prepare(code)
	if !strings.Contains(got, "Person(user") || !strings.Contains(got, "Rel(user, platform") {
		t.Errorf("plain C4 content lost:\n%s", got)
	}
	if !strings.Contains(got, "skinparam linetype ortho") {
		t.Errorf("plain C4 must get ortho:\n%s", got)
	}
}

// Детерминизм.
func TestPrepareDeterministic(t *testing.T) {
	code := "@startuml\n!include <C4/C4_Deployment>\nDeployment_Node(a, \"A\", \"x\")\nDeployment_Node(b, \"B\", \"y\")\nRel(a, b, \"Связь\")\n@enduml"
	if a, b := Prepare(code), Prepare(code); a != b {
		t.Error("Prepare not deterministic")
	}
}

// Пустой код не паникует.
func TestPrepareEmpty(t *testing.T) {
	got := Prepare("")
	if !strings.Contains(got, "@startuml") {
		t.Errorf("empty code must be wrapped:\n%s", got)
	}
}
