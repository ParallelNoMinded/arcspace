package api

import (
	"context"
	"strings"
	"testing"
)

func TestWithoutFeedback(t *testing.T) {
	// Блок фидбека отрезается.
	text := "PRD текст\n" + feedbackMarker + "\nфидбек архитектора"
	got := withoutFeedback(text)
	if strings.Contains(got, feedbackMarker) {
		t.Errorf("feedback marker must be stripped: %q", got)
	}
	if !strings.Contains(got, "PRD текст") {
		t.Errorf("PRD must be kept: %q", got)
	}
	// Блок ошибок тоже отрезается.
	text2 := "PRD\n=== ОШИБКИ ТЕКУЩЕЙ СХЕМЫ\nошибка рендера"
	got2 := withoutFeedback(text2)
	if strings.Contains(got2, "ОШИБКИ ТЕКУЩЕЙ СХЕМЫ") {
		t.Errorf("error block must be stripped: %q", got2)
	}
	// Без маркеров текст возвращается как есть (с trim).
	if got3 := withoutFeedback("  просто PRD  "); got3 != "просто PRD" {
		t.Errorf("withoutFeedback = %q, want просто PRD", got3)
	}
	// Пустая строка — пустая.
	if got4 := withoutFeedback(""); got4 != "" {
		t.Errorf("withoutFeedback('') = %q, want empty", got4)
	}
}

func TestModelTabMissing(t *testing.T) {
	// ER — отдельное сообщение про таблицы.
	if err := modelTabMissing("er"); err == nil || !strings.Contains(err.Error(), "таблиц") {
		t.Errorf("er error = %v, want mention of таблиц", err)
	}
	// C3 — про сервис.
	if err := modelTabMissing("c3"); err == nil || !strings.Contains(err.Error(), "сервиса") {
		t.Errorf("c3 error = %v, want mention of сервиса", err)
	}
	// Остальные — общее сообщение с именем вкладки.
	if err := modelTabMissing("c1"); err == nil || !strings.Contains(err.Error(), "c1") {
		t.Errorf("c1 error = %v, want mention of c1", err)
	}
}

func TestProposalsEnabled(t *testing.T) {
	if proposalsEnabled(context.Background()) {
		t.Error("proposals must be disabled by default")
	}
	ctx := withProposals(context.Background())
	if !proposalsEnabled(ctx) {
		t.Error("proposals must be enabled after withProposals")
	}
}

// modelResultPatch: ключи модели и схем, C3 очищается при отсутствии.
func TestModelResultPatch(t *testing.T) {
	m := fixtureModel()
	tabs := map[string]*C4Diagram{
		"c1": {PumlCode: "@startuml\nc1\n@enduml"},
		"c2": {PumlCode: "@startuml\nc2\n@enduml"},
	}
	patch := modelResultPatch(m, tabs)
	if patch["archModel"] != m {
		t.Error("archModel must be in patch")
	}
	if patch["archModelError"] != "" {
		t.Errorf("archModelError = %v, want empty", patch["archModelError"])
	}
	if patch["pumlCode"] != "@startuml\nc2\n@enduml" {
		t.Errorf("pumlCode = %v, want c2 code", patch["pumlCode"])
	}
	// C3 отсутствует — ключ должен быть nil (очистка устаревшей схемы).
	if v, ok := patch[resultDiagramKeys["c3"]]; !ok || v != nil {
		t.Errorf("c3 key = (%v, %v), want (nil, true)", v, ok)
	}
}

// modelResultPatch без c2 не трогает pumlCode.
func TestModelResultPatchNoC2(t *testing.T) {
	m := fixtureModel()
	patch := modelResultPatch(m, map[string]*C4Diagram{})
	if _, ok := patch["pumlCode"]; ok {
		t.Error("pumlCode must not be set when c2 is absent")
	}
}
