package wbsapi

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"arcspace/backend/internal/db"
)

// Оценка задач WBS по нормированию (вынесено из internal/api, ADR-068, B1 MR-16).
//
// У каждой задачи две оценки: полная разработка (estimatedHours) и
// AI-разработка через вайбкодинг (aiHours), плюс обоснование (estimateRationale).
// Если ИИ сопоставил задаче норматив из каталога, часы НЕ берутся у модели на
// веру, а пересчитываются в коде: норматив × коэффициент масштабирования
// (из коэффициентов норматива, иначе в допустимом диапазоне). Задача без
// норматива помечается риском (normRisk = "pending"): она остаётся в WBS, но не
// входит в итоги, пока риск не подтвердят во вкладке «Риски».

const (
	// NormRiskPending — работа без норматива, решение по риску ещё не принято.
	NormRiskPending = "pending"
	// NormRiskConfirmed — риск подтверждён: задача считается обычной.
	NormRiskConfirmed = "confirmed"

	// Допустимый диапазон коэффициента для норматива без своих коэффициентов.
	minFreeNormScale = 0.25
	maxFreeNormScale = 4.0

	// VibecodingCoefficient — доля часов AI-разработки от полной оценки.
	VibecodingCoefficient = 0.125
)

// NormIndex — каталог нормативов по id.
type NormIndex map[string]db.NormTask

// NewNormIndex строит индекс каталога по id.
func NewNormIndex(tasks []db.NormTask) NormIndex {
	idx := make(NormIndex, len(tasks))
	for _, t := range tasks {
		if t.ID != "" {
			idx[t.ID] = t
		}
	}
	return idx
}

// Titles — id → название (для resolveNorm).
func (idx NormIndex) Titles() map[string]string {
	if len(idx) == 0 {
		return nil
	}
	m := make(map[string]string, len(idx))
	for id, t := range idx {
		m[id] = t.Title
	}
	return m
}

// RoundHours округляет часы до 0.1.
func RoundHours(h float64) float64 {
	return math.Round(h*10) / 10
}

// SnapNormScale — коэффициент масштабирования, который реально применяется:
// у норматива есть коэффициенты → ближайший из них (или 1); нет → в диапазоне
// [0.25, 4] с шагом 0.05. Пустой/некорректный коэффициент модели = 1.
func SnapNormScale(requested float64, norm db.NormTask) float64 {
	if requested <= 0 || math.IsNaN(requested) || math.IsInf(requested, 0) {
		requested = 1
	}
	if len(norm.ScalingCoefficients) > 0 {
		best, bestDiff := 1.0, math.Abs(requested-1)
		for _, c := range norm.ScalingCoefficients {
			if c.Multiplier <= 0 {
				continue
			}
			if d := math.Abs(requested - c.Multiplier); d < bestDiff {
				best, bestDiff = c.Multiplier, d
			}
		}
		return best
	}
	s := math.Min(math.Max(requested, minFreeNormScale), maxFreeNormScale)
	return math.Round(s*20) / 20
}

// ApplyNormEstimates проставляет задачам две оценки и статус по нормированию.
// Идемпотентна: повторный вызов даёт тот же результат.
//   - норматив найден (и с часами > 0): estimatedHours = baseHours × k,
//     aiHours = vibecodingHours × k, normRisk очищается (кроме подтверждённого);
//   - норматива нет: оценка модели остаётся полной, aiHours = полная ×
//     коэффициент вайбкодинга, normRisk = "pending" (если ещё не подтверждён).
func ApplyNormEstimates(tasks []Task, idx NormIndex) []Task {
	for i := range tasks {
		t := &tasks[i]
		norm, ok := idx[t.NormID]
		if ok && norm.BaseHours > 0 {
			k := SnapNormScale(t.NormScale, norm)
			vibe := norm.VibecodingHours
			if vibe <= 0 {
				vibe = norm.BaseHours * VibecodingCoefficient
			}
			t.NormScale = k
			t.NormTitle = norm.Title
			t.EstimatedHours = RoundHours(norm.BaseHours * k)
			t.AIHours = RoundHours(vibe * k)
			if t.NormRisk == NormRiskPending {
				t.NormRisk = ""
			}
			if strings.TrimSpace(t.EstimateRationale) == "" {
				t.EstimateRationale = fmt.Sprintf("Оценка по нормативу «%s» (%s) с коэффициентом %s.", norm.Title, norm.ID, FormatScale(k))
			}
			FitBreakdown(t.EstimateDetails, t.EstimatedHours)
			continue
		}
		// Норматива нет (или ИИ указал несуществующий id).
		t.NormID, t.NormTitle, t.NormScale = "", "", 0
		if t.EstimatedHours <= 0 {
			t.EstimatedHours = 1
		}
		t.EstimatedHours = RoundHours(t.EstimatedHours)
		t.AIHours = RoundHours(t.EstimatedHours * VibecodingCoefficient)
		if t.NormRisk != NormRiskConfirmed {
			t.NormRisk = NormRiskPending
		}
		if strings.TrimSpace(t.EstimateRationale) == "" {
			t.EstimateRationale = "Подходящего норматива в каталоге нет — экспертная оценка ИИ, требует подтверждения во вкладке «Риски»."
		}
		FitBreakdown(t.EstimateDetails, t.EstimatedHours)
	}
	return tasks
}

// FormatScale — коэффициент без лишних нулей.
func FormatScale(k float64) string {
	return strconv.FormatFloat(k, 'f', -1, 64)
}

// CountableTask — задача входит в итоги (часы/стоимость, экспорт, push в Долю):
// работа без норматива не учитывается, пока риск не подтверждён.
func CountableTask(t Task) bool {
	return t.NormRisk != NormRiskPending
}

// FitBreakdown приводит сумму декомпозиции к итоговым часам задачи: пропорционально,
// с шагом 0.5 ч (не меньше 0.5), остаток — на самую крупную работу. Идемпотентна:
// уже сходящаяся разбивка не меняется.
func FitBreakdown(d *EstimateDetails, total float64) {
	if d == nil || len(d.Breakdown) == 0 || total <= 0 {
		return
	}
	sum := 0.0
	for _, it := range d.Breakdown {
		sum += it.Hours
	}
	if sum <= 0 || math.Abs(sum-total) < 0.05 {
		return
	}
	k := total / sum
	biggest, acc := 0, 0.0
	for i := range d.Breakdown {
		h := math.Max(0.5, math.Round(d.Breakdown[i].Hours*k*2)/2)
		d.Breakdown[i].Hours = h
		acc += h
		if h > d.Breakdown[biggest].Hours {
			biggest = i
		}
	}
	rest := RoundHours(d.Breakdown[biggest].Hours + total - acc)
	if rest > 0 {
		d.Breakdown[biggest].Hours = rest
	}
	d.BreakdownAdjusted = true
}
