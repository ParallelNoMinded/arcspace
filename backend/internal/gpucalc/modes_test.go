package gpucalc

import (
	"testing"
)

func TestCompareModes(t *testing.T) {
	baseResult := SizingResult{
		ModelName:      "Llama 3 70B",
		Replicas:       2,
		TotalGPUs:      4,
		GPUType:        "A100",
		RPSCapacity:    10.0,
		AvgLatencySec:  2.5,
	}

	offers := []VmOffer{
		{
			ID:           "test-offer",
			Provider:     "Cloud.ru",
			Platform:     "CI2",
			PricePerHour: 450.0,
			Currency:     "RUB",
			IsActive:     true,
		},
	}

	reqsPerMonth := int64(43200000) // 1000 req/min × 60 × 24 × 30

	result := CompareModes(baseResult, reqsPerMonth, offers)

	if result.ModelName != "Llama 3 70B" {
		t.Errorf("expected model name 'Llama 3 70B', got %s", result.ModelName)
	}
	if result.BaselineMode != ModeNoBatching {
		t.Errorf("expected baseline mode A, got %s", result.BaselineMode)
	}
	if len(result.ComparisonModes) != 3 {
		t.Errorf("expected 3 comparison modes, got %d", len(result.ComparisonModes))
	}
	if result.BestMode == "" {
		t.Error("expected best mode to be set")
	}
	if result.SavingsPercent < 0 {
		t.Errorf("expected non-negative savings percent, got %f", result.SavingsPercent)
	}

	t.Logf("Best mode: %s, Savings: %.2f%% (%.2f ₽/мес)",
		getModeName(result.BestMode), result.SavingsPercent, result.SavingsRub)
}

// Эффективный режим берёт меньше реплик — экономия ненулевая.
func TestCompareModesSavingsNonZero(t *testing.T) {
	baseResult := SizingResult{
		ModelName:     "Llama 3 70B",
		Replicas:      2,
		TotalGPUs:     4,
		GPUType:       "A100",
		RPSCapacity:   10.0,
		AvgLatencySec: 2.5,
	}
	offers := []VmOffer{{
		ID: "test-offer", Provider: "Cloud.ru", Platform: "CI2",
		PricePerHour: 450.0, Currency: "RUB", IsActive: true,
	}}
	result := CompareModes(baseResult, 43200000, offers)

	if result.SavingsPercent <= 0 {
		t.Errorf("savingsPercent = %.2f, want > 0 (эффективный режим дешевле)", result.SavingsPercent)
	}
	if result.SavingsRub <= 0 {
		t.Errorf("savingsRub = %.2f, want > 0", result.SavingsRub)
	}
	if result.BestMode != ModeContinuousBatching {
		t.Errorf("bestMode = %s, want C (continuous batching)", result.BestMode)
	}

	// Реплик у C меньше, чем у A; GPU на реплику сохраняется.
	var modeA, modeC ModeComparison
	for _, m := range result.ComparisonModes {
		switch m.Mode {
		case ModeNoBatching:
			modeA = m
		case ModeContinuousBatching:
			modeC = m
		}
	}
	if modeC.Replicas >= modeA.Replicas {
		t.Errorf("C replicas = %d, want < A replicas = %d", modeC.Replicas, modeA.Replicas)
	}
	if modeC.TotalGPUs >= modeA.TotalGPUs {
		t.Errorf("C GPUs = %d, want < A GPUs = %d", modeC.TotalGPUs, modeA.TotalGPUs)
	}
	if modeC.PricePerMonth >= modeA.PricePerMonth {
		t.Errorf("C price = %.2f, want < A price = %.2f", modeC.PricePerMonth, modeA.PricePerMonth)
	}
	// Поток запросов покрывается: throughput не падает ниже базового.
	if modeC.ThroughputRPS < modeA.ThroughputRPS {
		t.Errorf("C throughput = %.2f, want >= A throughput = %.2f", modeC.ThroughputRPS, modeA.ThroughputRPS)
	}
}

func TestCompareModesNoOffers(t *testing.T) {
	baseResult := SizingResult{
		ModelName: "Test",
		Replicas:  1,
	}

	offers := []VmOffer{} // пустой список

	reqsPerMonth := int64(1000)

	result := CompareModes(baseResult, reqsPerMonth, offers)

	if len(result.ComparisonModes) == 0 {
		t.Error("expected at least one comparison mode")
	}
}

func TestGetModeName(t *testing.T) {
	tests := []struct {
		mode     ProcessingMode
		expected string
	}{
		{ModeNoBatching, "Без батчинга (A)"},
		{ModeStaticBatch, "Статический батч (B)"},
		{ModeContinuousBatching, "Continuous batching (C, vLLM)"},
		{ProcessingMode("unknown"), "unknown"},
	}

	for _, tt := range tests {
		t.Run(string(tt.mode), func(t *testing.T) {
			got := getModeName(tt.mode)
			if got != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, got)
			}
		})
	}
}

func TestFormatModeComparison(t *testing.T) {
	result := ModeComparisonResult{
		ModelName:    "Llama 3 70B",
		BaselineMode: ModeNoBatching,
		BestMode:     ModeContinuousBatching,
		SavingsPercent: 66.7,
		SavingsRub:   876600.0,
		ComparisonModes: []ModeComparison{
			{
				Mode:             ModeNoBatching,
				ModeName:         "Без батчинга (A)",
				Replicas:         2,
				TotalGPUs:        4,
				PricePerMonth:    1314900.0,
				PricePer1000Reqs: 30.44,
				ThroughputRPS:    10.0,
				Efficiency:       1.0,
			},
			{
				Mode:             ModeContinuousBatching,
				ModeName:         "Continuous batching (C, vLLM)",
				Replicas:         2,
				TotalGPUs:        4,
				PricePerMonth:    438300.0,
				PricePer1000Reqs: 10.15,
				ThroughputRPS:    30.0,
				Efficiency:       3.0,
			},
		},
	}

	formatted := FormatModeComparison(result)

	if formatted == "" {
		t.Error("expected non-empty formatted string")
	}

	t.Logf("Formatted comparison:\n%s", formatted)
}