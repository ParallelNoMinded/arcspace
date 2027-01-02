package archmodel

import (
	"strings"
	"testing"
)

func TestAbsorbSequenceEditsUnchanged(t *testing.T) {
	m := mermaidModel()
	m.Normalize()
	d := RenderTab(m, "sequence")
	if d == nil {
		t.Fatal("sequence must render")
	}
	if AbsorbSequenceEdits(m, d.PumlCode) {
		t.Error("код, совпадающий с отрисовкой, не должен менять модель")
	}
}

func TestAbsorbSequenceEditsAddedStep(t *testing.T) {
	m := mermaidModel()
	m.Normalize()
	code := RenderTab(m, "sequence").PumlCode
	// Архитектор добавил шаг в сценарий.
	edited := strings.Replace(code, "api -> db: Сохраняет", "api -> db: Сохраняет\napi -> bank: Запрос авторизации", 1)
	if edited == code {
		t.Fatal("шаг не найден в отрисовке")
	}
	if !AbsorbSequenceEdits(m, edited) {
		t.Fatal("ручная правка Sequence должна втянуться в модель")
	}
	found := false
	for _, sc := range m.Scenarios {
		for _, st := range sc.Steps {
			if st.From == "api" && st.To == "bank" && st.Label == "Запрос авторизации" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("добавленный шаг не попал в модель: %+v", m.Scenarios)
	}
}

func TestAbsorbSequenceEditsAddedScenario(t *testing.T) {
	m := mermaidModel()
	m.Normalize()
	code := RenderTab(m, "sequence").PumlCode
	edited := code + "\n== Сценарий 2: Возврат (ST-7) ==\nuser -> api: Запрос возврата\napi -> bank: Возврат средств\n"
	if !AbsorbSequenceEdits(m, edited) {
		t.Fatal("новый сценарий должен втянуться")
	}
	if len(m.Scenarios) != 2 {
		t.Fatalf("сценариев = %d, want 2", len(m.Scenarios))
	}
	sc := m.Scenarios[1]
	if sc.Name != "Возврат" {
		t.Errorf("имя сценария = %q, want Возврат", sc.Name)
	}
	if sc.StoryID != "ST-7" {
		t.Errorf("StoryID = %q, want ST-7", sc.StoryID)
	}
	if len(sc.Steps) != 2 {
		t.Errorf("шагов = %d, want 2", len(sc.Steps))
	}
}

func TestAbsorbSequenceEditsOperationID(t *testing.T) {
	m := mermaidModel()
	m.Operations = []Operation{{ID: "pay_order", Method: "POST", Path: "/pay", ContainerID: "api"}}
	m.Normalize()
	code := "@startuml\nautonumber\nparticipant user as user\nparticipant api as api\n== Сценарий 1: Оплата ==\nuser -> api: POST /pay (Отправляет)\napi -> api: x\n@enduml"
	// Шаг с операцией: подпись начинается с «POST /pay».
	edited := strings.Replace(code, "api -> api: x", "api -> user: POST /pay (Ответ)", 1)
	if !AbsorbSequenceEdits(m, edited) {
		t.Fatal("правка должна втянуться")
	}
	found := false
	for _, sc := range m.Scenarios {
		for _, st := range sc.Steps {
			if st.OperationID == "pay_order" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("operationId не восстановлен: %+v", m.Scenarios)
	}
}

func TestAbsorbSequenceEditsEmpty(t *testing.T) {
	m := mermaidModel()
	m.Normalize()
	if AbsorbSequenceEdits(m, "") {
		t.Error("пустой код не должен менять модель")
	}
	if AbsorbSequenceEdits(m, "   \n  ") {
		t.Error("пробельный код не должен менять модель")
	}
}

func TestAbsorbSequenceEditsNoScenarios(t *testing.T) {
	m := mermaidModel()
	m.Normalize()
	// Код без разделов сценариев — модель не меняется.
	if AbsorbSequenceEdits(m, "@startuml\nparticipant a as a\n@enduml") {
		t.Error("код без сценариев не должен менять модель")
	}
}

func TestAbsorbDiagramEditsSequence(t *testing.T) {
	m := mermaidModel()
	m.Normalize()
	diagrams := map[string]string{}
	for tab, d := range RenderAll(m) {
		diagrams[tab] = d.PumlCode
	}
	if AbsorbDiagramEdits(m, diagrams) {
		t.Fatal("неизменённые схемы не должны менять модель")
	}
	diagrams["sequence"] = strings.Replace(diagrams["sequence"], "api -> db: Сохраняет", "api -> db: Сохраняет\nuser -> bank: Уведомление", 1)
	if !AbsorbDiagramEdits(m, diagrams) {
		t.Fatal("правка Sequence должна втянуться через AbsorbDiagramEdits")
	}
	found := false
	for _, sc := range m.Scenarios {
		for _, st := range sc.Steps {
			if st.From == "user" && st.To == "bank" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("шаг Sequence не втянут: %+v", m.Scenarios)
	}
}
