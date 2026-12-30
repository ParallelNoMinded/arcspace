package gpucalc

import (
	"testing"
	"time"
)

func TestEstimateSizing(t *testing.T) {
	result := SizingResult{
		ModelName:  "Llama 3 70B",
		Replicas:   2,
		TotalGPUs:  4,
		GPUType:    "A100",
	}

	offer := VmOffer{
		Provider:     "Cloud.ru",
		Platform:     "CI2",
		PricePerHour: 450.0,
		Currency:     "RUB",
	}

	reqsPerMonth := int64(43200000) // 1000 req/min × 60 × 24 × 30

	estimate := EstimateSizing(result, offer, reqsPerMonth)

	if estimate.ModelName != "Llama 3 70B" {
		t.Errorf("expected model name 'Llama 3 70B', got %s", estimate.ModelName)
	}
	if estimate.Replicas != 2 {
		t.Errorf("expected 2 replicas, got %d", estimate.Replicas)
	}
	if estimate.TotalGPUs != 4 {
		t.Errorf("expected 4 total GPUs, got %d", estimate.TotalGPUs)
	}
	if estimate.PricePerMonth <= 0 {
		t.Errorf("expected positive price per month, got %f", estimate.PricePerMonth)
	}
	if estimate.PricePer1000Reqs <= 0 {
		t.Errorf("expected positive price per 1000 reqs, got %f", estimate.PricePer1000Reqs)
	}

	t.Logf("Estimate: %s, %d replicas, %d GPUs, %.2f ₽/мес, %.2f ₽/1000 reqs",
		estimate.Configuration, estimate.Replicas, estimate.TotalGPUs,
		estimate.PricePerMonth, estimate.PricePer1000Reqs)
}

func TestEstimateSizingZeroReplicas(t *testing.T) {
	result := SizingResult{
		ModelName: "Test",
		Replicas:  0,
	}

	offer := VmOffer{
		PricePerHour: 100.0,
	}

	estimate := EstimateSizing(result, offer, 1000)

	// При нулевых репликах цена должна быть нулевой
	if estimate.PricePerMonth != 0 {
		t.Errorf("expected zero price for zero replicas, got %f", estimate.PricePerMonth)
	}
}

func TestDefaultOffers(t *testing.T) {
	offers := DefaultOffers()

	if len(offers) == 0 {
		t.Error("expected non-empty offers")
	}

	for _, offer := range offers {
		if offer.ID == "" {
			t.Error("expected non-empty offer ID")
		}
		if offer.Provider == "" {
			t.Error("expected non-empty provider")
		}
		if offer.PricePerHour < 0 {
			t.Errorf("expected non-negative price, got %f", offer.PricePerHour)
		}
		if !offer.IsActive {
			t.Errorf("expected offer %s to be active", offer.ID)
		}
	}

	t.Logf("Loaded %d default offers", len(offers))
}

func TestVmOfferValidation(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name  string
		offer VmOffer
		valid bool
	}{
		{
			name: "valid offer",
			offer: VmOffer{
				ID:           "test",
				Provider:     "Cloud.ru",
				PricePerHour: 100.0,
				ValidFrom:    now.Add(-24 * time.Hour),
				ValidTo:      now.Add(24 * time.Hour),
				IsActive:     true,
			},
			valid: true,
		},
		{
			name: "expired offer",
			offer: VmOffer{
				ID:           "expired",
				Provider:     "Cloud.ru",
				PricePerHour: 100.0,
				ValidFrom:    now.Add(-48 * time.Hour),
				ValidTo:      now.Add(-24 * time.Hour),
				IsActive:     true,
			},
			valid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isValid := tt.offer.ValidFrom.Before(time.Now()) &&
				tt.offer.ValidTo.After(time.Now()) &&
				tt.offer.IsActive

			if isValid != tt.valid {
				t.Errorf("expected valid=%v, got %v", tt.valid, isValid)
			}
		})
	}
}

// Свои мощности (on-prem): аренды нет — считается амортизация ВМ без НДС.
func TestEstimateSizingOnPremAmortization(t *testing.T) {
	result := SizingResult{ModelName: "Llama 3 70B", Replicas: 2, TotalGPUs: 4, GPUType: "A100"}
	offer := VmOffer{
		Provider:     "On-prem",
		Platform:     "own",
		PricePerHour: 0, // аренды нет
		OwnHardware:  true,
		HardwareCost: 1200000,
		AmortMonths:  36,
		Currency:     "RUB",
	}
	est := EstimateSizing(result, offer, 43200000)
	// 1 200 000 × 4 GPU / 36 мес = 133 333.33 ₽/мес
	want := 1200000.0 * 4 / 36
	if diff := est.PricePerMonth - want; diff > 0.01 || diff < -0.01 {
		t.Errorf("pricePerMonth = %.2f, want %.2f", est.PricePerMonth, want)
	}
	if est.PricePer1000Reqs <= 0 {
		t.Errorf("pricePer1000Reqs = %f, want positive", est.PricePer1000Reqs)
	}
}

// Без срока амортизации берётся 36 месяцев.
func TestEstimateSizingOnPremDefaultAmort(t *testing.T) {
	result := SizingResult{ModelName: "M", Replicas: 1, TotalGPUs: 1, GPUType: "A100"}
	offer := VmOffer{Provider: "On-prem", OwnHardware: true, HardwareCost: 360000, Currency: "RUB"}
	est := EstimateSizing(result, offer, 0)
	if diff := est.PricePerMonth - 10000; diff > 0.01 || diff < -0.01 {
		t.Errorf("pricePerMonth = %.2f, want 10000", est.PricePerMonth)
	}
}

// Облачный тариф считает по часам, а не по амортизации.
func TestEstimateSizingCloudIgnoresAmortization(t *testing.T) {
	result := SizingResult{ModelName: "M", Replicas: 1, TotalGPUs: 2, GPUType: "A100"}
	offer := VmOffer{Provider: "Cloud.ru", PricePerHour: 100, Currency: "RUB"}
	est := EstimateSizing(result, offer, 0)
	// 100 × 2 GPU × 730.5 ч = 146 100 ₽/мес
	if diff := est.PricePerMonth - 146100; diff > 0.01 || diff < -0.01 {
		t.Errorf("pricePerMonth = %.2f, want 146100", est.PricePerMonth)
	}
}