package gpucalc

import (
	"testing"
)

func TestCalculateReserveN1(t *testing.T) {
	baseReplicas := 2
	gpuPerReplica := 2
	pricePerGPUHour := 450.0

	reserve := CalculateReserveN1(baseReplicas, gpuPerReplica, pricePerGPUHour)

	if reserve.BaseReplicas != baseReplicas {
		t.Errorf("expected base replicas %d, got %d", baseReplicas, reserve.BaseReplicas)
	}
	if reserve.ReserveReplicas != 1 {
		t.Errorf("expected 1 reserve replica, got %d", reserve.ReserveReplicas)
	}
	if reserve.TotalReplicas != baseReplicas+1 {
		t.Errorf("expected %d total replicas, got %d", baseReplicas+1, reserve.TotalReplicas)
	}
	if reserve.AdditionalGPUs != gpuPerReplica {
		t.Errorf("expected %d additional GPUs, got %d", gpuPerReplica, reserve.AdditionalGPUs)
	}
	if reserve.AdditionalCost <= 0 {
		t.Errorf("expected positive additional cost, got %f", reserve.AdditionalCost)
	}
	if reserve.Verdict == "" {
		t.Error("expected non-empty verdict")
	}

	t.Logf("Reserve N+1: %s", reserve.Verdict)
}

func TestCalculateReserveN1ZeroReplicas(t *testing.T) {
	reserve := CalculateReserveN1(0, 2, 450.0)

	if reserve.Verdict == "" {
		t.Error("expected non-empty verdict for zero replicas")
	}
}

func TestCalculateSensitivity(t *testing.T) {
	baseRPS := 10.0
	baseReplicas := 2
	pricePerMonth := 1314900.0

	analysis := CalculateSensitivity(baseRPS, baseReplicas, pricePerMonth)

	if analysis.BaseRPS != baseRPS {
		t.Errorf("expected base RPS %f, got %f", baseRPS, analysis.BaseRPS)
	}
	if len(analysis.Scenarios) != 3 {
		t.Errorf("expected 3 scenarios, got %d", len(analysis.Scenarios))
	}
	if analysis.MaxLoadRPS <= 0 {
		t.Errorf("expected positive max load RPS, got %f", analysis.MaxLoadRPS)
	}
	if analysis.Bottleneck == "" {
		t.Error("expected non-empty bottleneck")
	}

	// Проверяем сценарии
	for _, scenario := range analysis.Scenarios {
		if scenario.Name == "" {
			t.Error("expected non-empty scenario name")
		}
		if scenario.ReplicasNeeded <= 0 {
			t.Errorf("expected positive replicas needed, got %d", scenario.ReplicasNeeded)
		}
		if scenario.PricePerMonth <= 0 {
			t.Errorf("expected positive price, got %f", scenario.PricePerMonth)
		}
	}

	t.Logf("Sensitivity analysis:\n%s", FormatSensitivityAnalysis(analysis))
}

func TestCalculateSensitivityZeroRPS(t *testing.T) {
	analysis := CalculateSensitivity(0, 2, 1000.0)

	if analysis.Bottleneck == "" {
		t.Error("expected non-empty bottleneck for zero RPS")
	}
}

func TestCheckFeasibility(t *testing.T) {
	tests := []struct {
		name     string
		result   SizingResult
		expected FeasibilityStatus
	}{
		{
			name: "feasible",
			result: SizingResult{
				Feasible:     true,
				WorkingBatch: 8,
			},
			expected: StatusFeasible,
		},
		{
			name: "no memory",
			result: SizingResult{
				Feasible: false,
				Reason:   "Не хватает VRAM",
			},
			expected: StatusNoMemory,
		},
		{
			name: "reduce batch",
			result: SizingResult{
				Feasible:     true,
				WorkingBatch: 2,
			},
			expected: StatusReduceBatch,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CheckFeasibility(tt.result)
			if got != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, got)
			}
		})
	}
}

func TestFormatReserveN1(t *testing.T) {
	reserve := ReserveN1{
		BaseReplicas:    2,
		ReserveReplicas: 1,
		TotalReplicas:   3,
		AdditionalGPUs:  2,
		AdditionalCost:  657450.0,
		Verdict:         "Резерв N+1: 2 базовых + 1 резервная = 3 реплик (+2 GPU, +657450.00 ₽/мес)",
	}

	formatted := FormatReserveN1(reserve)

	if formatted == "" {
		t.Error("expected non-empty formatted string")
	}
	if formatted != reserve.Verdict {
		t.Errorf("expected verdict %s, got %s", reserve.Verdict, formatted)
	}
}

func TestFormatSensitivityAnalysis(t *testing.T) {
	analysis := SensitivityAnalysis{
		BaseRPS: 10.0,
		Scenarios: []SensitivityScenario{
			{
				Name:           "0.75×",
				Multiplier:     0.75,
				RequiredRPS:    7.5,
				ActualRPS:      7.5,
				ReplicasNeeded: 2,
				Feasible:       true,
				PricePerMonth:  1314900.0,
			},
			{
				Name:           "1× (базовый)",
				Multiplier:     1.0,
				RequiredRPS:    10.0,
				ActualRPS:      10.0,
				ReplicasNeeded: 2,
				Feasible:       true,
				PricePerMonth:  1314900.0,
			},
			{
				Name:           "1.25×",
				Multiplier:     1.25,
				RequiredRPS:    12.5,
				ActualRPS:      12.5,
				ReplicasNeeded: 3,
				Feasible:       true,
				PricePerMonth:  1972350.0,
			},
		},
		MaxLoadRPS: 12.5,
		Bottleneck: "VRAM",
	}

	formatted := FormatSensitivityAnalysis(analysis)

	if formatted == "" {
		t.Error("expected non-empty formatted string")
	}

	t.Logf("Formatted sensitivity:\n%s", formatted)
}