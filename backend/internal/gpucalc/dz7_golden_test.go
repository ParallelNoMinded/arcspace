package gpucalc

import (
	"math"
	"testing"
)

// Эталон ДЗ7 (лист «06 Стоимость»): Llama 3 70B INT4 @ 1000 RPM на Cloud.ru CI2
// (2×A100, vLLM) — 5 797 440 ₽/мес и 134.2 ₽ за 1000 запросов.
const (
	dz7PricePerMonth    = 5797440.0
	dz7PricePer1000Reqs = 134.2
	dz7ReqsPerMonth     = int64(43200000) // 1000 RPM × 60 × 24 × 30
	dz7Tolerance        = 0.10             // ±10 %
)

// Смета для эталонной конфигурации ДЗ7 сопоставима с эталоном ±10 %.
func TestDZ7EstimateMatchesReference(t *testing.T) {
	// 3 ВМ CI2 = 6 GPU (сайзинг даёт TP=2, 3 реплики).
	result := SizingResult{
		ModelName: "Llama 3 70B", Replicas: 3, TotalGPUs: 6, GPUType: "A100",
	}
	offer := VmOffer{
		ID: "cloudru-ci2-a100", Provider: "Cloud.ru", Platform: "CI2",
		GPUModel: "A100", GPUCount: 2, PricePerHour: 2645.0,
		Currency: "RUB", IsActive: true,
	}
	est := EstimateSizing(result, offer, dz7ReqsPerMonth)

	// Цена за месяц: 2645 ₽/ч × 3 ВМ × 730.5 ч = 5 796 517.5 ₽
	if diff := math.Abs(est.PricePerMonth-dz7PricePerMonth) / dz7PricePerMonth; diff > dz7Tolerance {
		t.Errorf("pricePerMonth = %.2f, want %.2f ±10%% (diff %.2f%%)",
			est.PricePerMonth, dz7PricePerMonth, diff*100)
	}
	// Цена за 1000 запросов: 5 796 517.5 / 43 200 = 134.18 ₽
	if diff := math.Abs(est.PricePer1000Reqs-dz7PricePer1000Reqs) / dz7PricePer1000Reqs; diff > dz7Tolerance {
		t.Errorf("pricePer1000Reqs = %.2f, want %.2f ±10%% (diff %.2f%%)",
			est.PricePer1000Reqs, dz7PricePer1000Reqs, diff*100)
	}
	t.Logf("ДЗ7: %.2f ₽/мес, %.2f ₽/1000 запросов (эталон %.0f / %.1f)",
		est.PricePerMonth, est.PricePer1000Reqs, dz7PricePerMonth, dz7PricePer1000Reqs)
}

// Тариф за ВМ, а не за GPU: 6 GPU на CI2 (2 GPU/ВМ) — это 3 ВМ, а не 6.
func TestEstimateCountsVMsNotGPUs(t *testing.T) {
	result := SizingResult{ModelName: "M", Replicas: 3, TotalGPUs: 6, GPUType: "A100"}
	offer := VmOffer{
		Provider: "Cloud.ru", Platform: "CI2", GPUCount: 2,
		PricePerHour: 1000.0, Currency: "RUB", IsActive: true,
	}
	est := EstimateSizing(result, offer, 0)
	// 1000 ₽/ч × 3 ВМ × 730.5 ч = 2 191 500 ₽
	want := 1000.0 * 3 * 730.5
	if diff := math.Abs(est.PricePerMonth - want); diff > 0.01 {
		t.Errorf("pricePerMonth = %.2f, want %.2f (3 ВМ, не 6 GPU)", est.PricePerMonth, want)
	}
}

// Неполная ВМ округляется вверх: 5 GPU на CI2 — это 3 ВМ.
func TestEstimateRoundsVMsUp(t *testing.T) {
	result := SizingResult{ModelName: "M", Replicas: 1, TotalGPUs: 5, GPUType: "A100"}
	offer := VmOffer{Provider: "Cloud.ru", GPUCount: 2, PricePerHour: 100.0, Currency: "RUB", IsActive: true}
	est := EstimateSizing(result, offer, 0)
	want := 100.0 * 3 * 730.5 // ceil(5/2) = 3 ВМ
	if diff := math.Abs(est.PricePerMonth - want); diff > 0.01 {
		t.Errorf("pricePerMonth = %.2f, want %.2f (ceil(5/2)=3 ВМ)", est.PricePerMonth, want)
	}
}

// Тариф без GPUCount (старые данные) считается за GPU — обратная совместимость.
func TestEstimateLegacyPerGPU(t *testing.T) {
	result := SizingResult{ModelName: "M", Replicas: 1, TotalGPUs: 4, GPUType: "A100"}
	offer := VmOffer{Provider: "Cloud.ru", PricePerHour: 100.0, Currency: "RUB", IsActive: true}
	est := EstimateSizing(result, offer, 0)
	want := 100.0 * 4 * 730.5
	if diff := math.Abs(est.PricePerMonth - want); diff > 0.01 {
		t.Errorf("pricePerMonth = %.2f, want %.2f (4 GPU)", est.PricePerMonth, want)
	}
}
