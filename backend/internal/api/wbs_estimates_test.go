package api

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"arcspace/backend/internal/db"
)

func testNormIndex() normIndex {
	return newNormIndex([]db.NormTask{
		{ID: "API-01", Title: "REST API ресурса", BaseHours: 16, VibecodingHours: 2,
			ScalingCoefficients: []db.ScalingCoefficient{{Multiplier: 0.5}, {Multiplier: 1.5}, {Multiplier: 2}}},
		{ID: "UI-01", Title: "Экран списка", BaseHours: 8}, // без коэффициентов и vibecodingHours
	})
}

func TestSnapNormScale(t *testing.T) {
	idx := testNormIndex()
	api, ui := idx["API-01"], idx["UI-01"]
	cases := []struct {
		norm db.NormTask
		in   float64
		want float64
	}{
		{api, 1.4, 1.5},  // ближайший из коэффициентов норматива
		{api, 1.1, 1},    // 1 тоже допустим
		{api, 7, 2},      // выше максимума → крупнейший коэффициент
		{api, 0, 1},      // модель не указала → 1
		{ui, 1.33, 1.35}, // без коэффициентов — шаг 0.05
		{ui, 10, 4},      // и не больше 4
		{ui, 0.1, 0.25},  // и не меньше 0.25
	}
	for _, c := range cases {
		if got := snapNormScale(c.in, c.norm); got != c.want {
			t.Errorf("snapNormScale(%v, %s) = %v, want %v", c.in, c.norm.ID, got, c.want)
		}
	}
}

func TestApplyNormEstimates(t *testing.T) {
	idx := testNormIndex()
	tasks := []WBSTask{
		{ID: "t1", NormID: "API-01", NormScale: 1.4, EstimatedHours: 99, EstimateRationale: "Ресурс сложнее базового: 3 связи."},
		{ID: "t2", NormID: "UI-01", NormScale: 0, EstimatedHours: 3},
		{ID: "t3", NormID: "NOPE", EstimatedHours: 6, EstimateRationale: "Интеграция с 1С — норматива нет."},
		{ID: "t4", EstimatedHours: 0},
		{ID: "t5", EstimatedHours: 8, NormRisk: NormRiskConfirmed},
	}
	got := applyNormEstimates(tasks, idx)

	// По нормативу: часы пересчитаны от норматива, а не взяты у модели (99).
	if got[0].EstimatedHours != 24 || got[0].AIHours != 3 || got[0].NormScale != 1.5 || got[0].NormRisk != "" {
		t.Errorf("t1 = %+v", got[0])
	}
	if got[0].NormTitle != "REST API ресурса" || got[0].EstimateRationale != "Ресурс сложнее базового: 3 связи." {
		t.Errorf("t1 title/rationale = %q / %q", got[0].NormTitle, got[0].EstimateRationale)
	}
	// Норматив без vibecodingHours → baseHours × коэффициент вайбкодинга; пустое обоснование заполняется.
	if got[1].EstimatedHours != 8 || got[1].AIHours != 1 || got[1].NormScale != 1 || !strings.Contains(got[1].EstimateRationale, "UI-01") {
		t.Errorf("t2 = %+v", got[1])
	}
	// Несуществующий норматив → риск, normId сброшен, AI = полная × 0.125.
	if got[2].NormID != "" || got[2].NormRisk != NormRiskPending || got[2].EstimatedHours != 6 || got[2].AIHours != 0.8 {
		t.Errorf("t3 = %+v", got[2])
	}
	// Без норматива и без часов → минимум 1 ч, обоснование по умолчанию.
	if got[3].EstimatedHours != 1 || got[3].NormRisk != NormRiskPending || got[3].EstimateRationale == "" {
		t.Errorf("t4 = %+v", got[3])
	}
	// Подтверждённый риск не возвращается в pending.
	if got[4].NormRisk != NormRiskConfirmed {
		t.Errorf("t5 = %+v", got[4])
	}

	// Идемпотентность.
	before := append([]WBSTask(nil), got...)
	again := applyNormEstimates(got, idx)
	for i := range again {
		if !reflect.DeepEqual(again[i], before[i]) {
			t.Errorf("not idempotent at %d: %+v vs %+v", i, again[i], before[i])
		}
	}
}

func TestAIGeneratedTaskLenientEstimateFields(t *testing.T) {
	raw := `{"tasks":[{"name":"API ресурса","storyId":"US-1","estimatedHours":6,"normId":"API-01","normScale":"1,5","estimateRationale":["Больше полей","Есть фильтры"]}]}`
	parsed := parseArrayResponse[AIGeneratedTask](raw, "tasks")
	if len(parsed) != 1 {
		t.Fatalf("task dropped: %d", len(parsed))
	}
	if float64(parsed[0].NormScale) != 1.5 || string(parsed[0].EstimateRationale) != "Больше полей\nЕсть фильтры" {
		t.Errorf("parsed = %+v", parsed[0])
	}
}

func TestTasksForEstimator(t *testing.T) {
	tasks := []WBSTask{
		{ID: "a", EstimatedHours: 16, AIHours: 2},
		{ID: "b", EstimatedHours: 6, AIHours: 0.8, NormRisk: NormRiskPending},
		{ID: "c", EstimatedHours: 8, AIHours: 1, NormRisk: NormRiskConfirmed},
	}
	full := tasksForEstimator(tasks, "")
	if len(full) != 2 || full[0].EstimatedHours != 16 || full[1].ID != "c" {
		t.Errorf("full = %+v", full)
	}
	ai := tasksForEstimator(tasks, "ai")
	if len(ai) != 2 || ai[0].EstimatedHours != 2 || ai[1].EstimatedHours != 1 {
		t.Errorf("ai = %+v", ai)
	}
	if tasks[0].EstimatedHours != 16 {
		t.Error("source tasks mutated")
	}
}

func TestTasksPromptAsksForNormEstimate(t *testing.T) {
	p := buildTasksPromptWithNorms("", `[{"id":"US-1"}]`, buildNormsCatalogContext(testNormIndex()))
	for _, want := range []string{"API-01", "normScale", "estimateRationale", "baseHours × normScale", "риски на подтверждение"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
}

func TestLoadNormCatalogFallsBackWithoutSupabase(t *testing.T) {
	t.Setenv("SUPABASE_URL", "")
	t.Setenv("SUPABASE_SERVICE_ROLE_KEY", "")
	normCatalogCache.Lock()
	normCatalogCache.tasks = nil
	normCatalogCache.Unlock()
	fb := []db.NormTask{{ID: "M-1", Title: "matched", BaseHours: 4}}
	got := loadNormCatalogForGeneration(context.Background(), fb)
	if len(got) != 1 || got[0].ID != "M-1" {
		t.Errorf("fallback not used: %+v", got)
	}
}
