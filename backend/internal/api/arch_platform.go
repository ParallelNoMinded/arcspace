package api

// Платформа развёртывания в ArchModel — из паспорта PRD (internal/passport),
// а не из правил отрисовки: Deploy не придумывает облако, регион и размеры
// узлов. Чего нет в PRD, на схеме помечено «не задано в PRD».

import (
	"reflect"
	"regexp"

	"arcspace/backend/internal/passport"
)

// ArchPlatform — где работает система (по PRD). Sources — поле → пункт PRD.
type ArchPlatform struct {
	Provider     string            `json:"provider,omitempty"`
	Region       string            `json:"region,omitempty"`
	Kubernetes   bool              `json:"kubernetes,omitempty"`
	Environments []string          `json:"environments,omitempty"`
	AutoShutdown bool              `json:"autoShutdown,omitempty"`
	Sandbox      bool              `json:"sandbox,omitempty"`
	Secrets      string            `json:"secrets,omitempty"`
	Sources      map[string]string `json:"sources,omitempty"`
}

func platformFromPRD(prd string) *ArchPlatform {
	p := passport.DetectPlatform(prd)
	if p.Provider == "" && len(p.Environments) == 0 && !p.Sandbox && p.Secrets == "" {
		return nil
	}
	out := &ArchPlatform{
		Provider: p.Provider, Region: p.Region, Kubernetes: p.Kubernetes,
		Environments: p.Environments, AutoShutdown: p.AutoShutdown, Sandbox: p.Sandbox, Secrets: p.Secrets,
	}
	if len(p.Sources) > 0 {
		out.Sources = map[string]string{}
		for k, c := range p.Sources {
			out.Sources[k] = c.Section
		}
	}
	return out
}

// attachPlatform — платформа из PRD в модель. Сжатый пересказ PRD теряет
// факты: платформа с меньшим числом подтверждённых фактов прежнюю не
// заменяет. true — модель изменилась.
func attachPlatform(m *ArchModel, requirements string) bool {
	p := platformFromPRD(requirements)
	if p == nil || reflect.DeepEqual(p, m.Platform) {
		return false
	}
	if m.Platform != nil && len(p.Sources) < len(m.Platform.Sources) {
		return false
	}
	m.Platform = p
	return true
}

// sandboxRe — контейнер исполняет недоверенный код (уходит в изолированный пул).
var sandboxRe = regexp.MustCompile(`(?i)sandbox|песочниц|runner|gvisor|kata|firecracker|изолированн|code ?exec|исполнени\S* кода`)
