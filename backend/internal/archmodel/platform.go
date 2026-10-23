package archmodel

import (
	"reflect"
	"regexp"

	"arcspace/backend/internal/passport"
)

// ArchPlatform — где работает система (по PRD). Sources — поле → пункт PRD.
type Platform struct {
	Provider         string            `json:"provider,omitempty"`
	Region           string            `json:"region,omitempty"`
	Kubernetes       bool              `json:"kubernetes,omitempty"`
	Environments     []string          `json:"environments,omitempty"`
	AutoShutdown     bool              `json:"autoShutdown,omitempty"`
	Sandbox          bool              `json:"sandbox,omitempty"`
	Secrets          string            `json:"secrets,omitempty"`
	Registry         string            `json:"registry,omitempty"`
	CICD             string            `json:"cicd,omitempty"`
	Monitoring       string            `json:"monitoring,omitempty"`
	CustomerSecurity bool              `json:"customerSecurity,omitempty"`
	LoadBalancer     bool              `json:"loadBalancer,omitempty"`
	Certificates     string            `json:"certificates,omitempty"`
	VMs              bool              `json:"vms,omitempty"`
	Sizing           string            `json:"sizing,omitempty"`
	Network          string            `json:"network,omitempty"`
	Access           string            `json:"access,omitempty"`
	Domains          []string          `json:"domains,omitempty"`
	Backups          string            `json:"backups,omitempty"`
	Sources          map[string]string `json:"sources,omitempty"`
}

func platformFromPRD(prd string) *Platform {
	p := passport.DetectPlatform(prd)
	if p.Provider == "" && len(p.Environments) == 0 && !p.Sandbox && p.Secrets == "" {
		return nil
	}
	out := &Platform{
		Provider: p.Provider, Region: p.Region, Kubernetes: p.Kubernetes,
		Environments: p.Environments, AutoShutdown: p.AutoShutdown, Sandbox: p.Sandbox, Secrets: p.Secrets,
		Registry: p.Registry, CICD: p.CICD, Monitoring: p.Monitoring, CustomerSecurity: p.CustomerSecurity,
		LoadBalancer: p.LoadBalancer, Certificates: p.Certificates, VMs: p.VMs, Sizing: p.Sizing,
		Network: p.Network, Access: p.Access, Domains: p.Domains, Backups: p.Backups,
	}
	if len(p.Sources) > 0 {
		out.Sources = map[string]string{}
		for k, c := range p.Sources {
			out.Sources[k] = c.Section
		}
	}
	return out
}

// AttachPlatform — платформа из PRD в модель. Сжатый пересказ PRD теряет
// факты: платформа с меньшим числом подтверждённых фактов прежнюю не
// заменяет. true — модель изменилась.
func AttachPlatform(m *Model, requirements string) bool {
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
