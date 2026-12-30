package gpucalc

import (
	"fmt"
	"time"

	"arcspace/backend/internal/platforms"
)

// defaultAmortMonths — срок амортизации своего оборудования по умолчанию: 3 года.
const defaultAmortMonths = 36

// VmOffer — тарифное предложение на виртуальную машину с GPU.
// Используется для расчёта сметы в ₽/мес и ₽ за 1000 запросов.
type VmOffer struct {
	ID          string    `json:"id"`          // уникальный идентификатор
	Provider    string    `json:"provider"`    // Cloud.ru, Yandex Cloud, on-prem
	Platform    string    `json:"platform"`    // CI2, CI4, CA2, Y1, Y2 и т.п.
	GPUModel    string    `json:"gpuModel"`    // A100, H100, L40S и т.п.
	GPUCount    int       `json:"gpuCount"`    // количество GPU
	GPUVRAMGB   int       `json:"gpuVramGb"`   // объём VRAM на GPU (GB)
	VCPUCount   int       `json:"vcpu"`        // количество vCPU
	RAMGB       int       `json:"ramGb"`       // объём RAM (GB)
	PricePerHour float64  `json:"pricePerHour"` // цена за час в ₽
	// OwnHardware — свои мощности (on-prem): аренды нет, есть амортизация
	// стоимости ВМ/стойки. Для облачных тарифов не используется.
	OwnHardware bool `json:"ownHardware,omitempty"`
	// HardwareCost — стоимость ВМ/стойки в ₽ (для on-prem).
	HardwareCost float64 `json:"hardwareCost,omitempty"`
	// AmortMonths — срок амортизации в месяцах (для on-prem), по умолчанию 36.
	AmortMonths int `json:"amortMonths,omitempty"`
	Currency    string    `json:"currency"`    // RUB, USD
	ValidFrom   time.Time `json:"validFrom"`   // дата начала действия тарифа
	ValidTo     time.Time `json:"validTo"`     // дата окончания действия тарифа
	IsActive    bool      `json:"isActive"`    // активен ли тариф
}

// Estimate — результат расчёта сметы.
type Estimate struct {
	ModelName         string  `json:"modelName"`
	Configuration     string  `json:"configuration"`      // например "2 × A100 80GB, INT4"
	Replicas          int     `json:"replicas"`           // количество реплик
	TotalGPUs         int     `json:"totalGpus"`          // общее количество GPU
	PricePerMonth     float64 `json:"pricePerMonth"`      // ₽/мес
	PricePer1000Reqs  float64 `json:"pricePer1000Reqs"`   // ₽ за 1000 запросов
	RequestsPerMonth  int64   `json:"requestsPerMonth"`   // запросов в месяц
	Currency          string  `json:"currency"`
	Provider          string  `json:"provider"`
	Platform          string  `json:"platform"`
}

// EstimateSizing рассчитывает смету для результата сайзинга.
// reqsPerMonth — количество запросов в месяц (например, 1000 запросов/мин × 60 мин × 24 ч × 30 дн = 43 200 000).
func EstimateSizing(result SizingResult, offer VmOffer, reqsPerMonth int64) Estimate {
	if result.Replicas <= 0 {
		return Estimate{
			ModelName: result.ModelName,
		}
	}

	// Общее количество GPU из результата
	totalGPUs := result.TotalGPUs

	// Цена за час. В эталоне ДЗ7 тариф — ₽/ч за всю ВМ (GPU+vCPU+RAM),
	// поэтому считаем число ВМ: ceil(GPU / GPU на ВМ). Если GPUCount не задан
	// (старые тарифы) — цена трактуется как за один GPU.
	pricePerHour := offer.PricePerHour * float64(totalGPUs)
	if offer.GPUCount > 0 {
		vms := (totalGPUs + offer.GPUCount - 1) / offer.GPUCount
		pricePerHour = offer.PricePerHour * float64(vms)
	}

	// Часов в месяце (среднее): 365.25 × 24 / 12 = 730.5
	hoursPerMonth := 730.5

	// Цена в месяц
	pricePerMonth := pricePerHour * hoursPerMonth

	// Свои мощности (on-prem): аренды нет — считаем амортизацию ВМ/стойки
	// без НДС облаков. Стоимость на один GPU × количество GPU.
	if offer.OwnHardware && offer.HardwareCost > 0 {
		months := offer.AmortMonths
		if months <= 0 {
			months = defaultAmortMonths
		}
		pricePerMonth = offer.HardwareCost * float64(totalGPUs) / float64(months)
	}

	// Цена за 1000 запросов
	var pricePer1000Reqs float64
	if reqsPerMonth > 0 {
		pricePer1000Reqs = pricePerMonth / (float64(reqsPerMonth) / 1000.0)
	}

	return Estimate{
		ModelName:        result.ModelName,
		Configuration:    fmt.Sprintf("%d × %s", totalGPUs, result.GPUType),
		Replicas:         result.Replicas,
		TotalGPUs:        totalGPUs,
		PricePerMonth:    pricePerMonth,
		PricePer1000Reqs: pricePer1000Reqs,
		RequestsPerMonth: reqsPerMonth,
		Currency:         offer.Currency,
		Provider:         offer.Provider,
		Platform:         offer.Platform,
	}
}

// DefaultOffers возвращает набор тарифных предложений по умолчанию.
// Провайдеры берутся из единого справочника platforms (Cloud.ru, Yandex Cloud,
// on-prem): вендоры ArchFlow в продукт не входят.
func DefaultOffers() []VmOffer {
	now := time.Now()
	cloudru, _ := platforms.ByID(platforms.KindCloudRu)
	yandex, _ := platforms.ByID(platforms.KindYandex)
	onprem, _ := platforms.ByID(platforms.KindOnPrem)
	return []VmOffer{
		{
			ID:           "cloudru-ci2-a100",
			Provider:     cloudru.Name,
			Platform:     "CI2",
			GPUModel:     "A100",
			GPUCount:     2,
			GPUVRAMGB:    80,
			VCPUCount:    16,
			RAMGB:        128,
			PricePerHour: 2645.0, // ₽/час за ВМ CI2 (2×A100), эталон ДЗ7
			Currency:     "RUB",
			ValidFrom:    now.Add(-30 * 24 * time.Hour),
			ValidTo:      now.Add(365 * 24 * time.Hour),
			IsActive:     true,
		},
		{
			ID:           "yandexcloud-y1-a100",
			Provider:     yandex.Name,
			Platform:     "Y1",
			GPUModel:     "A100",
			GPUCount:     1,
			GPUVRAMGB:    80,
			VCPUCount:    8,
			RAMGB:        64,
			PricePerHour: 250.0, // ₽/час (пример)
			Currency:     "RUB",
			ValidFrom:    now.Add(-30 * 24 * time.Hour),
			ValidTo:      now.Add(365 * 24 * time.Hour),
			IsActive:     true,
		},
		{
			ID:           "onprem-a100",
			Provider:     onprem.Name,
			Platform:     "own",
			GPUModel:     "A100",
			GPUCount:     2,
			GPUVRAMGB:    80,
			VCPUCount:    16,
			RAMGB:        128,
			PricePerHour: 0.0, // свои ВМ без НДС облаков
			// Свои мощности: аренды нет, считаем амортизацию ВМ с GPU.
			OwnHardware:  true,
			HardwareCost: 1200000.0, // ₽ за ВМ с A100 (пример)
			AmortMonths:  defaultAmortMonths,
			Currency:     "RUB",
			ValidFrom:    now.Add(-30 * 24 * time.Hour),
			ValidTo:      now.Add(365 * 24 * time.Hour),
			IsActive:     true,
		},
	}
}