// Package platforms — единый справочник платформ размещения ArcSpace.
//
// Используется и GPU-калькулятором (тарифы, смета), и Deploy-схемой
// (группировка узлов). Вендоры ArchFlow (AWS, Azure, GCP) в справочник не
// входят: продукт работает только с Cloud.ru, Yandex Cloud и on-prem.
package platforms

import "strings"

// Kind — класс платформы.
type Kind string

const (
	KindCloudRu Kind = "cloudru" // Cloud.ru
	KindYandex  Kind = "yandex"  // Yandex Cloud
	KindOnPrem  Kind = "onprem"  // свои мощности заказчика
	KindUnknown Kind = "unknown" // не задано в PRD
)

// Platform — платформа размещения.
type Platform struct {
	ID   Kind   `json:"id"`
	Name string `json:"name"`
	// Cloud — аренда у облачного провайдера (есть НДС облака).
	// false — свои мощности: стоимость ВМ/стоек без НДС облаков.
	Cloud bool `json:"cloud"`
	// VatRate — ставка НДС облачного провайдера (0.20); у on-prem 0.
	VatRate float64 `json:"vatRate"`
	// Aliases — как платформа называется в PRD и в ответах LLM.
	Aliases []string `json:"-"`
}

// Registry — справочник платформ. Порядок фиксирован: он же порядок
// группировки в Deploy-схеме.
var Registry = []Platform{
	{
		ID: KindCloudRu, Name: "Cloud.ru", Cloud: true, VatRate: 0.20,
		Aliases: []string{"cloud.ru", "cloudru", "sbercloud", "сберклауд", "cloud ru"},
	},
	{
		ID: KindYandex, Name: "Yandex Cloud", Cloud: true, VatRate: 0.20,
		Aliases: []string{"yandex cloud", "yandexcloud", "яндекс облако", "яндекс.облако"},
	},
	{
		ID: KindOnPrem, Name: "On-prem", Cloud: false, VatRate: 0,
		Aliases: []string{"on-prem", "onprem", "on prem", "on-premise", "on premise",
			"свои мощности", "собственные мощности", "свой ЦОД", "цод заказчика", "локальный ЦОД"},
	},
}

// Unknown — платформа не задана в PRD: явный пробел, а не выдуманное облако.
var Unknown = Platform{ID: KindUnknown, Name: "Размещение не задано в PRD"}

// Resolve — платформа по названию из PRD или ответа LLM.
// Второй результат false — платформа не распознана.
func Resolve(name string) (Platform, bool) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return Unknown, false
	}
	for _, p := range Registry {
		for _, a := range p.Aliases {
			if s == a || strings.Contains(s, a) {
				return p, true
			}
		}
	}
	return Unknown, false
}

// ResolveOrUnknown — платформа или Unknown, если не распознана.
func ResolveOrUnknown(name string) Platform {
	if p, ok := Resolve(name); ok {
		return p
	}
	return Unknown
}

// ByID — платформа по идентификатору класса.
func ByID(id Kind) (Platform, bool) {
	for _, p := range Registry {
		if p.ID == id {
			return p, true
		}
	}
	return Unknown, false
}

// CostNote — как считать стоимость на этой платформе.
func (p Platform) CostNote() string {
	if p.Cloud {
		return "аренда облачных ресурсов, НДС " + vatPercent(p.VatRate)
	}
	if p.ID == KindOnPrem {
		return "свои ВМ и стойки, без НДС облаков"
	}
	return "стоимость не определена: платформа не задана в PRD"
}

func vatPercent(rate float64) string {
	switch rate {
	case 0.20:
		return "20%"
	case 0.10:
		return "10%"
	case 0:
		return "0%"
	}
	return "—"
}
