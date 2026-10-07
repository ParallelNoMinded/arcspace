package api

import (
	"strings"
	"testing"
)

func TestParseStructuredRationaleLenient(t *testing.T) {
	raw := `{"tasks":[{"name":"API заявки","storyId":"US-1","estimatedHours":6,"normId":"API-01","normScale":"1.5",
		"estimateRationale":"Ресурс с 3 связями",
		"estimateBreakdown":[{"work":"Контракт и модель","hours":"2"},{"item":"CRUD и фильтры","hours":8},{"name":"Тесты","h":4},{"work":"","hours":3},{"work":"Пусто","hours":0}],
		"estimateDrivers":"+ 3 связанные сущности\n− без UI",
		"estimateAssumptions":["Включены тесты","Не включены нагрузочные"],
		"aiRationale":"CRUD генерируется",
		"estimateConfidence":"Средняя"}]}`
	parsed := parseArrayResponse[AIGeneratedTask](raw, "tasks")
	if len(parsed) != 1 {
		t.Fatalf("task dropped: %d", len(parsed))
	}
	d := parsed[0].estimateDetails()
	if d == nil {
		t.Fatal("details nil")
	}
	if len(d.Breakdown) != 3 || d.Breakdown[0].Hours != 2 || d.Breakdown[1].Work != "CRUD и фильтры" || d.Breakdown[2].Hours != 4 {
		t.Errorf("breakdown = %+v", d.Breakdown)
	}
	if len(d.Drivers) != 2 || d.Drivers[0] != "+ 3 связанные сущности" || d.Drivers[1] != "− без UI" {
		t.Errorf("drivers = %q", d.Drivers)
	}
	if d.Assumptions != "Включены тесты\nНе включены нагрузочные" || d.AIRationale != "CRUD генерируется" || d.Confidence != "medium" {
		t.Errorf("details = %+v", d)
	}
	if (AIGeneratedTask{}).estimateDetails() != nil {
		t.Error("empty details must be nil")
	}
}

func TestNormalizeConfidence(t *testing.T) {
	for in, want := range map[string]string{"high": "high", "Высокая": "high", "MEDIUM": "medium", "низкая": "low", "": "", "непонятно": ""} {
		if got := normalizeConfidence(in); got != want {
			t.Errorf("normalizeConfidence(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFitBreakdownToNormHours(t *testing.T) {
	idx := testNormIndex()
	// Норматив API-01: 16 ч × 1.5 = 24 ч, а модель расписала 14 ч — разбивка приводится к 24.
	tasks := []WBSTask{{ID: "t1", NormID: "API-01", NormScale: 1.5, EstimatedHours: 14, EstimateDetails: &EstimateDetails{
		Breakdown: []EstimateItem{{Work: "Контракт", Hours: 2}, {Work: "CRUD", Hours: 8}, {Work: "Тесты", Hours: 4}},
	}}}
	got := applyNormEstimates(tasks, idx)[0]
	sum := 0.0
	for _, it := range got.EstimateDetails.Breakdown {
		sum += it.Hours
		if it.Hours < 0.5 {
			t.Errorf("item below 0.5h: %+v", it)
		}
	}
	if got.EstimatedHours != 24 || sum != 24 || !got.EstimateDetails.BreakdownAdjusted {
		t.Errorf("hours=%v sum=%v adjusted=%v breakdown=%+v", got.EstimatedHours, sum, got.EstimateDetails.BreakdownAdjusted, got.EstimateDetails.Breakdown)
	}
	// Пропорции сохраняются: самая крупная работа — по-прежнему CRUD.
	if got.EstimateDetails.Breakdown[1].Hours <= got.EstimateDetails.Breakdown[2].Hours {
		t.Errorf("proportions lost: %+v", got.EstimateDetails.Breakdown)
	}
	// Идемпотентность: повторный расчёт не трогает уже сходящуюся разбивку.
	before := append([]EstimateItem(nil), got.EstimateDetails.Breakdown...)
	again := applyNormEstimates([]WBSTask{got}, idx)[0]
	for i := range before {
		if again.EstimateDetails.Breakdown[i] != before[i] {
			t.Errorf("not idempotent: %+v vs %+v", again.EstimateDetails.Breakdown, before)
		}
	}
}

func TestFitBreakdownKeepsMatchingSum(t *testing.T) {
	d := &EstimateDetails{Breakdown: []EstimateItem{{Work: "A", Hours: 2}, {Work: "B", Hours: 4}}}
	fitBreakdown(d, 6)
	if d.BreakdownAdjusted || d.Breakdown[0].Hours != 2 || d.Breakdown[1].Hours != 4 {
		t.Errorf("matching breakdown changed: %+v", d)
	}
	fitBreakdown(nil, 6) // не паникует
}

func TestTasksPromptRequiresStructuredRationale(t *testing.T) {
	p := buildTasksPromptWithNorms("Стек: Go + PostgreSQL, интеграция с 1С", `[{"id":"US-1"}]`, buildNormsCatalogContext(testNormIndex()))
	for _, want := range []string{
		"Контекст проекта", "интеграция с 1С",
		"ОБОСНОВАНИЕ ОЦЕНКИ", "estimateBreakdown", "estimateDrivers", "estimateAssumptions", "aiRationale", "estimateConfidence",
		"Плохо:", "Хорошо:",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
	// Требования к обоснованию действуют и без каталога нормативов.
	if plain := buildTasksPromptWithNorms("", `[{"id":"US-1"}]`, ""); !strings.Contains(plain, "estimateBreakdown") {
		t.Error("justification block must not depend on the norms catalog")
	}
}

func TestTaskProjectContext(t *testing.T) {
	if got := taskProjectContext("  Сводка  ", "требования"); got != "Сводка" {
		t.Errorf("summary preferred: %q", got)
	}
	if got := taskProjectContext("", "требования"); got != "требования" {
		t.Errorf("fallback to requirements: %q", got)
	}
	long := strings.Repeat("я", 2000)
	if got := taskProjectContext(long, ""); len([]rune(got)) != 1501 {
		t.Errorf("context not truncated: %d runes", len([]rune(got)))
	}
}
