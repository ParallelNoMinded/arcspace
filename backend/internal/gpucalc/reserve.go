package gpucalc

import (
	"fmt"
	"math"
)

// ReserveN1 — резерв N+1: одна лишняя реплика на случай отказа.
type ReserveN1 struct {
	BaseReplicas     int     `json:"baseReplicas"`     // базовое количество реплик
	ReserveReplicas  int     `json:"reserveReplicas"`  // резервные реплики (обычно 1)
	TotalReplicas    int     `json:"totalReplicas"`    // общее количество реплик
	AdditionalGPUs   int     `json:"additionalGpus"`   // дополнительные GPU для резерва
	AdditionalCost   float64 `json:"additionalCost"`   // дополнительная стоимость ₽/мес
	Verdict          string  `json:"verdict"`          // текстовый вердикт
}

// SensitivityScenario — сценарий анализа чувствительности.
type SensitivityScenario struct {
	Name           string  `json:"name"`            // название сценария (0.75×, 1×, 1.25×)
	Multiplier     float64 `json:"multiplier"`      // множитель нагрузки
	RequiredRPS    float64 `json:"requiredRps"`     // требуемый RPS
	ActualRPS      float64 `json:"actualRps"`       // фактический RPS при данной конфигурации
	ReplicasNeeded int     `json:"replicasNeeded"`  // необходимое количество реплик
	Feasible       bool    `json:"feasible"`        // выполнимо ли
	PricePerMonth  float64 `json:"pricePerMonth"`   // стоимость ₽/мес
}

// SensitivityAnalysis — анализ чувствительности к изменению нагрузки.
type SensitivityAnalysis struct {
	BaseRPS       float64               `json:"baseRps"`        // базовый RPS
	Scenarios     []SensitivityScenario `json:"scenarios"`      // сценарии 0.75×, 1×, 1.25×
	MaxLoadRPS    float64               `json:"maxLoadRps"`     // максимальный RPS при данной конфигурации
	Bottleneck    string                `json:"bottleneck"`     // узкое место (VRAM, latency, batch)
}

// FeasibilityStatus — статус допустимости конфигурации.
type FeasibilityStatus string

const (
	StatusFeasible      FeasibilityStatus = "Годен"
	StatusReduceBatch   FeasibilityStatus = "Снизить B"
	StatusNoMemory      FeasibilityStatus = "Нет памяти"
	StatusDivisibility  FeasibilityStatus = "Делимость"
	StatusTwoNodes      FeasibilityStatus = "Два узла"
)

// CalculateReserveN1 рассчитывает резерв N+1 для заданного результата сайзинга.
// baseReplicas — базовое количество реплик.
// gpuPerReplica — количество GPU на реплику.
// pricePerGPUHour — цена за GPU в час.
func CalculateReserveN1(baseReplicas int, gpuPerReplica int, pricePerGPUHour float64) ReserveN1 {
	if baseReplicas <= 0 {
		return ReserveN1{
			BaseReplicas:    baseReplicas,
			ReserveReplicas: 0,
			TotalReplicas:   baseReplicas,
			Verdict:         "Базовое количество реплик <= 0, расчёт невозможен",
		}
	}

	// Резерв: одна лишняя реплика
	reserveReplicas := 1
	totalReplicas := baseReplicas + reserveReplicas

	// Дополнительные GPU = резервные реплики × GPU на реплику
	additionalGPUs := reserveReplicas * gpuPerReplica

	// Дополнительная стоимость = дополнительные GPU × цена × часов в месяце
	hoursPerMonth := 730.5
	additionalCost := float64(additionalGPUs) * pricePerGPUHour * hoursPerMonth

	verdict := fmt.Sprintf("Резерв N+1: %d базовых + %d резервная = %d реплик (+%d GPU, +%.2f ₽/мес)",
		baseReplicas, reserveReplicas, totalReplicas, additionalGPUs, additionalCost)

	return ReserveN1{
		BaseReplicas:    baseReplicas,
		ReserveReplicas: reserveReplicas,
		TotalReplicas:   totalReplicas,
		AdditionalGPUs:  additionalGPUs,
		AdditionalCost:  additionalCost,
		Verdict:         verdict,
	}
}

// CalculateSensitivity рассчитывает анализ чувствительности для заданного результата сайзинга.
// baseRPS — базовый RPS при данной конфигурации.
// baseReplicas — базовое количество реплик.
// pricePerMonth — стоимость базовой конфигурации ₽/мес.
func CalculateSensitivity(baseRPS float64, baseReplicas int, pricePerMonth float64) SensitivityAnalysis {
	if baseRPS <= 0 || baseReplicas <= 0 {
		return SensitivityAnalysis{
			BaseRPS: baseRPS,
			Bottleneck: "Недостаточно данных для расчёта",
		}
	}

	// Сценарии: 0.75×, 1×, 1.25×
	multipliers := []float64{0.75, 1.0, 1.25}
	scenarios := make([]SensitivityScenario, 0, len(multipliers))

	maxLoadRPS := baseRPS
	bottleneck := "VRAM" // по умолчанию

	for _, mult := range multipliers {
		requiredRPS := baseRPS * mult

		// При увеличении нагрузки нужно больше реплик
		// Реплики пропорциональны RPS (линейная аппроксимация)
		replicasNeeded := int(math.Ceil(float64(baseReplicas) * mult))

		// Фактический RPS при данной конфигурации
		actualRPS := float64(replicasNeeded) * (baseRPS / float64(baseReplicas))

		// Выполнимо ли (при 1.25× может не хватить VRAM)
		feasible := true
		if mult > 1.0 && replicasNeeded > baseReplicas*2 {
			feasible = false
			bottleneck = "VRAM или лимит реплик"
		}

		// Стоимость пропорциональна репликам
		scaledPrice := pricePerMonth * (float64(replicasNeeded) / float64(baseReplicas))

		scenarioName := fmt.Sprintf("%.2f×", mult)
		if mult == 1.0 {
			scenarioName = "1× (базовый)"
		}

		scenarios = append(scenarios, SensitivityScenario{
			Name:           scenarioName,
			Multiplier:     mult,
			RequiredRPS:    requiredRPS,
			ActualRPS:      actualRPS,
			ReplicasNeeded: replicasNeeded,
			Feasible:       feasible,
			PricePerMonth:  scaledPrice,
		})

		if actualRPS > maxLoadRPS {
			maxLoadRPS = actualRPS
		}
	}

	return SensitivityAnalysis{
		BaseRPS:    baseRPS,
		Scenarios:  scenarios,
		MaxLoadRPS: maxLoadRPS,
		Bottleneck: bottleneck,
	}
}

// CheckFeasibility проверяет допустимость конфигурации и возвращает статус.
// result — результат сайзинга.
func CheckFeasibility(result SizingResult) FeasibilityStatus {
	if !result.Feasible {
		if result.Reason != "" {
			// Пытаемся определить причину из текста
			if contains(result.Reason, "VRAM") || contains(result.Reason, "память") {
				return StatusNoMemory
			}
			if contains(result.Reason, "делимость") || contains(result.Reason, "divisibility") {
				return StatusDivisibility
			}
			if contains(result.Reason, "узел") || contains(result.Reason, "node") {
				return StatusTwoNodes
			}
		}
		return StatusNoMemory
	}

	// Если feasible, но batch маленький — возможно, стоит снизить
	if result.WorkingBatch > 0 && result.WorkingBatch < 4 {
		return StatusReduceBatch
	}

	return StatusFeasible
}

// contains проверяет, содержит ли строка подстроку (регистронезависимо).
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && findSubstring(s, substr))
}

// findSubstring ищет подстроку в строке (простая реализация).
func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if equalFold(s[i:i+len(substr)], substr) {
			return true
		}
	}
	return false
}

// equalFold сравнивает строки без учёта регистра (упрощённая реализация).
func equalFold(s1, s2 string) bool {
	if len(s1) != len(s2) {
		return false
	}
	for i := 0; i < len(s1); i++ {
		c1 := s1[i]
		c2 := s2[i]
		// Простое сравнение с приведением к нижнему регистру для ASCII
		if c1 >= 'A' && c1 <= 'Z' {
			c1 += 32
		}
		if c2 >= 'A' && c2 <= 'Z' {
			c2 += 32
		}
		if c1 != c2 {
			return false
		}
	}
	return true
}

// FormatReserveN1 возвращает текстовое представление резерва N+1.
func FormatReserveN1(reserve ReserveN1) string {
	return reserve.Verdict
}

// FormatSensitivityAnalysis возвращает текстовое представление анализа чувствительности.
func FormatSensitivityAnalysis(analysis SensitivityAnalysis) string {
	lines := []string{
		fmt.Sprintf("Анализ чувствительности (базовый RPS: %.2f):", analysis.BaseRPS),
		"",
	}

	for _, scenario := range analysis.Scenarios {
		status := "✓"
		if !scenario.Feasible {
			status = "✗"
		}
		lines = append(lines, fmt.Sprintf("%s %s: %.2f RPS, %d реплик, %.2f ₽/мес",
			status, scenario.Name, scenario.ActualRPS, scenario.ReplicasNeeded, scenario.PricePerMonth))
	}

	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("Максимальная нагрузка: %.2f RPS", analysis.MaxLoadRPS))
	lines = append(lines, fmt.Sprintf("Узкое место: %s", analysis.Bottleneck))

	return fmt.Sprintf("%s", lines)
}