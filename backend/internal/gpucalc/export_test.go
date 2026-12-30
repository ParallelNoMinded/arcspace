package gpucalc

import (
	"os"
	"testing"
)

func TestExportEstimateToCSV(t *testing.T) {
	estimates := []Estimate{
		{
			ModelName:        "Llama 3 70B",
			Configuration:    "4 × A100",
			Provider:         "Cloud.ru",
			Platform:         "CI2",
			Replicas:         2,
			TotalGPUs:        4,
			PricePerMonth:    1314900.0,
			PricePer1000Reqs: 30.44,
			RequestsPerMonth: 43200000,
			Currency:         "RUB",
		},
	}

	filename := "test_estimate.csv"
	defer os.Remove(filename)

	err := ExportEstimateToCSV(estimates, filename)
	if err != nil {
		t.Fatalf("export failed: %v", err)
	}

	// Проверяем, что файл создан
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		t.Error("expected file to be created")
	}

	t.Logf("Exported estimate to %s", filename)
}

func TestExportModeComparisonToCSV(t *testing.T) {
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

	filename := "test_modes.csv"
	defer os.Remove(filename)

	err := ExportModeComparisonToCSV(result, filename)
	if err != nil {
		t.Fatalf("export failed: %v", err)
	}

	// Проверяем, что файл создан
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		t.Error("expected file to be created")
	}

	t.Logf("Exported mode comparison to %s", filename)
}

func TestExportSensitivityToCSV(t *testing.T) {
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
		},
		MaxLoadRPS: 10.0,
		Bottleneck: "VRAM",
	}

	filename := "test_sensitivity.csv"
	defer os.Remove(filename)

	err := ExportSensitivityToCSV(analysis, filename)
	if err != nil {
		t.Fatalf("export failed: %v", err)
	}

	// Проверяем, что файл создан
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		t.Error("expected file to be created")
	}

	t.Logf("Exported sensitivity analysis to %s", filename)
}