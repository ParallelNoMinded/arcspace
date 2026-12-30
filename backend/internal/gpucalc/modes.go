package gpucalc

import (
	"fmt"
	"math"
)

// ProcessingMode — режим обработки запросов.
type ProcessingMode string

const (
	ModeNoBatching         ProcessingMode = "A" // без батчинга (по одному запросу)
	ModeStaticBatch        ProcessingMode = "B" // статический батч
	ModeContinuousBatching ProcessingMode = "C" // continuous batching (vLLM)
)

// ModeComparison — сравнение режимов обработки.
type ModeComparison struct {
	Mode              ProcessingMode `json:"mode"`
	ModeName          string         `json:"modeName"`
	Replicas          int            `json:"replicas"`
	TotalGPUs         int            `json:"totalGpus"`
	PricePerMonth     float64        `json:"pricePerMonth"`
	PricePer1000Reqs  float64        `json:"pricePer1000Reqs"`
	ThroughputRPS     float64        `json:"throughputRps"`
	LatencySec        float64        `json:"latencySec"`
	Efficiency        float64        `json:"efficiency"` // относительная эффективность (0..1)
}

// ModeComparisonResult — результат сравнения режимов.
type ModeComparisonResult struct {
	ModelName       string           `json:"modelName"`
	BaselineMode    ProcessingMode   `json:"baselineMode"`    // базовый режим (обычно A)
	ComparisonModes []ModeComparison `json:"comparisonModes"` // все режимы для сравнения
	BestMode        ProcessingMode   `json:"bestMode"`        // лучший режим по цене/эффективности
	SavingsPercent  float64          `json:"savingsPercent"`  // экономия % относительно базового режима
	SavingsRub      float64          `json:"savingsRub"`      // экономия ₽/мес относительно базового режима
}

// CompareModes сравнивает режимы обработки для заданного результата сайзинга.
// baseResult — результат расчёта в базовом режиме (A).
// reqsPerMonth — количество запросов в месяц.
// offers — тарифные предложения.
func CompareModes(baseResult SizingResult, reqsPerMonth int64, offers []VmOffer) ModeComparisonResult {
	result := ModeComparisonResult{
		ModelName:    baseResult.ModelName,
		BaselineMode: ModeNoBatching,
	}

	// Находим тарифное предложение для базовой конфигурации
	var baseOffer VmOffer
	for _, offer := range offers {
		if offer.IsActive {
			baseOffer = offer
			break
		}
	}

	if baseOffer.ID == "" {
		result.ComparisonModes = append(result.ComparisonModes, ModeComparison{
			Mode:      ModeNoBatching,
			ModeName:  "Без батчинга",
			Efficiency: 0,
		})
		return result
	}

	// Режим A: без батчинга (базовый)
	modeA := calculateMode(baseResult, baseOffer, reqsPerMonth, ModeNoBatching, 1.0)
	result.ComparisonModes = append(result.ComparisonModes, modeA)

	// Режим B: статический батч (эффективность ~1.5x относительно A)
	modeB := calculateMode(baseResult, baseOffer, reqsPerMonth, ModeStaticBatch, 1.5)
	result.ComparisonModes = append(result.ComparisonModes, modeB)

	// Режим C: continuous batching (эффективность ~3x относительно A, как в эталоне ДЗ7)
	modeC := calculateMode(baseResult, baseOffer, reqsPerMonth, ModeContinuousBatching, 3.0)
	result.ComparisonModes = append(result.ComparisonModes, modeC)

	// Находим лучший режим (минимальная цена за 1000 запросов)
	bestMode := ModeNoBatching
	bestPrice := modeA.PricePer1000Reqs
	for _, mode := range result.ComparisonModes {
		if mode.PricePer1000Reqs > 0 && mode.PricePer1000Reqs < bestPrice {
			bestPrice = mode.PricePer1000Reqs
			bestMode = mode.Mode
		}
	}
	result.BestMode = bestMode

	// Рассчитываем экономию относительно базового режима (A)
	if modeA.PricePerMonth > 0 {
		for _, mode := range result.ComparisonModes {
			if mode.Mode == bestMode {
				savings := modeA.PricePerMonth - mode.PricePerMonth
				result.SavingsRub = savings
				if modeA.PricePerMonth > 0 {
					result.SavingsPercent = (savings / modeA.PricePerMonth) * 100.0
				}
				break
			}
		}
	}

	return result
}

// calculateMode рассчитывает параметры режима с учётом эффективности.
// efficiency — во сколько раз одна реплика обрабатывает больше запросов
// относительно базового режима (A=1.0). Поэтому для того же потока запросов
// нужно меньше реплик — и платить меньше.
func calculateMode(result SizingResult, offer VmOffer, reqsPerMonth int64, mode ProcessingMode, efficiency float64) ModeComparison {
	if efficiency <= 0 {
		efficiency = 1.0
	}

	// Реплики: эффективный режим обрабатывает тот же поток меньшим числом
	// реплик. Округление вверх — реплика неделима, поток должен быть покрыт.
	replicas := result.Replicas
	totalGPUs := result.TotalGPUs
	if replicas > 0 && efficiency > 1 {
		need := int(math.Ceil(float64(replicas) / efficiency))
		if need < 1 {
			need = 1
		}
		// Топология реплики сохраняется: режим меняет утилизацию, не GPU на реплику.
		gpusPerReplica := totalGPUs / replicas
		totalGPUs = gpusPerReplica * need
		replicas = need
	}

	pricePerHour := offer.PricePerHour * float64(totalGPUs)
	hoursPerMonth := 730.5
	pricePerMonth := pricePerHour * hoursPerMonth

	// Пропускная способность: реплик меньше, но каждая эффективнее.
	rpsPerReplica := result.RPSCapacity
	if result.Replicas > 0 {
		rpsPerReplica = result.RPSCapacity / float64(result.Replicas)
	}
	throughputRPS := rpsPerReplica * float64(replicas) * efficiency

	// Цена за 1000 запросов — из уже уменьшенной цены за месяц.
	var pricePer1000Reqs float64
	if reqsPerMonth > 0 {
		pricePer1000Reqs = pricePerMonth / (float64(reqsPerMonth) / 1000.0)
	}

	modeName := getModeName(mode)

	return ModeComparison{
		Mode:             mode,
		ModeName:         modeName,
		Replicas:         replicas,
		TotalGPUs:        totalGPUs,
		PricePerMonth:    pricePerMonth,
		PricePer1000Reqs: pricePer1000Reqs,
		ThroughputRPS:    throughputRPS,
		LatencySec:       result.AvgLatencySec,
		Efficiency:       efficiency,
	}
}

// getModeName возвращает человекочитаемое название режима.
func getModeName(mode ProcessingMode) string {
	switch mode {
	case ModeNoBatching:
		return "Без батчинга (A)"
	case ModeStaticBatch:
		return "Статический батч (B)"
	case ModeContinuousBatching:
		return "Continuous batching (C, vLLM)"
	default:
		return string(mode)
	}
}

// FormatModeComparison возвращает текстовое представление сравнения режимов.
func FormatModeComparison(result ModeComparisonResult) string {
	lines := []string{
		fmt.Sprintf("Сравнение режимов для %s:", result.ModelName),
		fmt.Sprintf("Базовый режим: %s", getModeName(result.BaselineMode)),
		"",
	}

	for _, mode := range result.ComparisonModes {
		lines = append(lines, fmt.Sprintf("%s:", mode.ModeName))
		lines = append(lines, fmt.Sprintf("  Реплики: %d, GPU: %d", mode.Replicas, mode.TotalGPUs))
		lines = append(lines, fmt.Sprintf("  Цена: %.2f ₽/мес, %.2f ₽/1000 запросов", mode.PricePerMonth, mode.PricePer1000Reqs))
		lines = append(lines, fmt.Sprintf("  Throughput: %.2f RPS, Эффективность: %.1fx", mode.ThroughputRPS, mode.Efficiency))
		lines = append(lines, "")
	}

	lines = append(lines, fmt.Sprintf("Лучший режим: %s", getModeName(result.BestMode)))
	lines = append(lines, fmt.Sprintf("Экономия: %.2f ₽/мес (%.1f%%)", result.SavingsRub, result.SavingsPercent))

	return fmt.Sprintf("%s", lines)
}