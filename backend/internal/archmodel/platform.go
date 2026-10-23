package archmodel

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"regexp"

	"arcspace/backend/internal/passport"
)

// ArchPlatform — где работает система (по PRD). Sources — поле → пункт PRD.
type Platform struct {
	RequirementsHash string                  `json:"requirementsHash,omitempty"`
	Provider         string                  `json:"provider,omitempty"`
	Region           string                  `json:"region,omitempty"`
	Kubernetes       bool                    `json:"kubernetes,omitempty"`
	Environments     []string                `json:"environments,omitempty"`
	AutoShutdown     bool                    `json:"autoShutdown,omitempty"`
	Sandbox          bool                    `json:"sandbox,omitempty"`
	Secrets          string                  `json:"secrets,omitempty"`
	Registry         string                  `json:"registry,omitempty"`
	CICD             string                  `json:"cicd,omitempty"`
	Monitoring       string                  `json:"monitoring,omitempty"`
	CustomerSecurity bool                    `json:"customerSecurity,omitempty"`
	LoadBalancer     bool                    `json:"loadBalancer,omitempty"`
	Certificates     string                  `json:"certificates,omitempty"`
	CertificateState passport.DecisionState  `json:"certificateState,omitempty"`
	VMs              bool                    `json:"vms,omitempty"`
	Sizing           string                  `json:"sizing,omitempty"`
	Network          string                  `json:"network,omitempty"`
	NetworkProfile   passport.NetworkProfile `json:"networkProfile,omitempty"`
	Access           string                  `json:"access,omitempty"`
	Domains          []string                `json:"domains,omitempty"`
	Backups          string                  `json:"backups,omitempty"`
	BackupState      passport.DecisionState  `json:"backupState,omitempty"`
	Sources          map[string]string       `json:"sources,omitempty"`
}

func platformFromPRD(prd string) *Platform {
	p := passport.DetectPlatform(prd)
	if len(p.Sources) == 0 {
		return nil
	}
	out := &Platform{
		RequirementsHash: requirementsHash(prd),
		Provider:         p.Provider, Region: p.Region, Kubernetes: p.Kubernetes,
		Environments: p.Environments, AutoShutdown: p.AutoShutdown, Sandbox: p.Sandbox, Secrets: p.Secrets,
		Registry: p.Registry, CICD: p.CICD, Monitoring: p.Monitoring, CustomerSecurity: p.CustomerSecurity,
		LoadBalancer: p.LoadBalancer, Certificates: p.Certificates, CertificateState: p.CertificateState, VMs: p.VMs, Sizing: p.Sizing,
		Network: p.Network, NetworkProfile: p.NetworkProfile, Access: p.Access, Domains: p.Domains, Backups: p.Backups, BackupState: p.BackupState,
	}
	if len(p.Sources) > 0 {
		out.Sources = map[string]string{}
		for k, c := range p.Sources {
			out.Sources[k] = c.Section
		}
	}
	return out
}

// AttachPlatform refreshes facts when the source PRD changes. A hash, rather
// than a count of found phrases, lets an edited PRD explicitly remove a fact.
func AttachPlatform(m *Model, requirements string) bool {
	p := platformFromPRD(requirements)
	if p == nil {
		if m.Platform != nil && m.Platform.RequirementsHash != requirementsHash(requirements) {
			m.Platform = nil
			return true
		}
		return false
	}
	if reflect.DeepEqual(p, m.Platform) {
		return false
	}
	m.Platform = p
	return true
}

func requirementsHash(requirements string) string {
	sum := sha256.Sum256([]byte(requirements))
	return hex.EncodeToString(sum[:])
}

// sandboxRe — контейнер исполняет недоверенный код (уходит в изолированный пул).
var sandboxRe = regexp.MustCompile(`(?i)sandbox|песочниц|runner|gvisor|kata|firecracker|изолированн|code ?exec|исполнени\S* кода`)
