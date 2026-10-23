package passport

import (
	"regexp"
	"sort"
	"strings"
)

// Platform is where the system runs, as stated by the PRD. Empty fields mean
// the PRD says nothing: callers show a gap instead of inventing a value.
type Platform struct {
	Provider         string              `json:"provider,omitempty"`
	Region           string              `json:"region,omitempty"`
	Kubernetes       bool                `json:"kubernetes,omitempty"`
	Environments     []string            `json:"environments,omitempty"` // ordered dev → test → stage → demo → prod
	AutoShutdown     bool                `json:"autoShutdown,omitempty"`
	Sandbox          bool                `json:"sandbox,omitempty"` // untrusted code runs isolated, without network
	Secrets          string              `json:"secrets,omitempty"`
	Registry         string              `json:"registry,omitempty"`
	CICD             string              `json:"cicd,omitempty"`
	Monitoring       string              `json:"monitoring,omitempty"`
	CustomerSecurity bool                `json:"customerSecurity,omitempty"`
	LoadBalancer     bool                `json:"loadBalancer,omitempty"`
	Certificates     string              `json:"certificates,omitempty"`
	CertificateState DecisionState       `json:"certificateState,omitempty"`
	VMs              bool                `json:"vms,omitempty"`
	Sizing           string              `json:"sizing,omitempty"`
	Network          string              `json:"network,omitempty"`
	NetworkProfile   NetworkProfile      `json:"networkProfile,omitempty"`
	Access           string              `json:"access,omitempty"`
	Domains          []string            `json:"domains,omitempty"`
	Backups          string              `json:"backups,omitempty"`
	BackupState      DecisionState       `json:"backupState,omitempty"`
	Sources          map[string]Citation `json:"sources,omitempty"` // field → where the PRD says it
}

// DecisionState records an explicit answer without conflating a missing PRD
// requirement with a negative one.
type DecisionState string

const (
	DecisionUnknown DecisionState = "unknown"
	DecisionYes     DecisionState = "yes"
	DecisionNo      DecisionState = "no"
)

// NetworkProfile keeps independent network properties. Network is retained as
// a short, backwards-compatible label for existing diagrams and clients.
type NetworkProfile struct {
	Ingress string `json:"ingress,omitempty"` // public|private|unknown
	Egress  string `json:"egress,omitempty"`  // open|proxy|none|unknown
	Segment string `json:"segment,omitempty"` // internal|isolated|unknown
	TLS     string `json:"tls,omitempty"`     // terminated|unknown
}

type provider struct {
	name    string
	re      *regexp.Regexp
	secrets string
}

var providers = []provider{
	{"Cloud.ru", regexp.MustCompile(`(?i)cloud\.ru|sbercloud|сберклауд`), "Cloud.ru Secret Manager"},
	{"Yandex Cloud", regexp.MustCompile(`(?i)yandex[ .]?cloud|яндекс[ .]облак`), "Yandex Lockbox"},
	{"VK Cloud", regexp.MustCompile(`(?i)vk[ .]?cloud`), "VK Cloud Secret Manager"},
	{"Selectel", regexp.MustCompile(`(?i)selectel|селектел`), "Selectel Secrets Manager"},
	{"MWS Cloud", regexp.MustCompile(`(?i)mws[ .]?cloud|mts[ .]?cloud|мтс[ .]облак`), "MWS Secret Manager"},
	{"AWS", regexp.MustCompile(`(?i)\baws\b|amazon web services`), "AWS Secrets Manager"},
	{"Google Cloud", regexp.MustCompile(`(?i)google cloud|\bgcp\b`), "Google Secret Manager"},
	{"Azure", regexp.MustCompile(`(?i)\bazure\b`), "Azure Key Vault"},
}

var (
	providerRowRe    = regexp.MustCompile(`(?i)облачн\S* провайдер|cloud provider|хостинг|hosting|размещени`)
	negationRe       = regexp.MustCompile(`(?i)не применимо|not applicable|запрещ|не использ|без \S+ ?(?:облак|провайдер)`)
	regionRe         = regexp.MustCompile(`(?i)\b(ru-central1(?:-[abd])?|ru-moscow-1|ru-msk-\d|ru-spb-\d|ru-[a-z]+-\d)\b`)
	k8sRe            = regexp.MustCompile(`(?i)kubernetes|\bk8s\b|кубернетес`)
	envLineRe        = regexp.MustCompile(`(?i)сред|environment|стенд|\benv\b`)
	shutdownRe       = regexp.MustCompile(`(?i)авто-?тушени|тушени\S* .*ночь|auto-?shutdown|выключ\S* на ночь`)
	isolationRe      = regexp.MustCompile(`(?i)без (?:доступа в )?сет|без выхода в сеть|without network|no network|network isolation|изолированн`)
	untrustedRe      = regexp.MustCompile(`(?i)код|sql|sandbox|песочниц|запуск|исполн`)
	secretsLineRe    = regexp.MustCompile(`(?i)секрет|secret`)
	managedSecRe     = regexp.MustCompile(`(?i)сервис\S* управлени\S* секрет|secret ?manager|lockbox|key vault`)
	vaultRe          = regexp.MustCompile(`(?i)\bvault\b`)
	vaultNegatedRe   = regexp.MustCompile(`(?i)vault (?:не |not )|(?:не|без|no|without) \S*\s?(?:hashicorp )?vault`)
	registryRe       = regexp.MustCompile(`(?i)container registry|реестр (?:контейнерных )?образ|\bharbor\b|gitlab registry|\becr\b|artifact registry`)
	cicdRe           = regexp.MustCompile(`(?i)\bci/cd\b|\bci\b.*\bcd\b|пайплайн.*(?:сборк|поставк|депло)|gitlab ci|github actions|jenkins`)
	monitoringRe     = regexp.MustCompile(`(?i)мониторинг|observability|prometheus|grafana|zabbix|datadog`)
	customerSecRe    = regexp.MustCompile(`(?i)безопасност\S* заказчик|customer security|служб\S* иб|\bиб\b.*(?:заказчик|согласован)`)
	balancerRe       = regexp.MustCompile(`(?i)балансировщик|load balancer|\balb\b|\bnlb\b|ingress`)
	certificateRe    = regexp.MustCompile(`(?i)(?:выпуск\S*|выда\S*|получ\S*|renew\S*|issu\S*|acme|cert-manager).{0,80}(?:сертификат|\btls\b)|(?:сертификат|\btls\b).{0,80}(?:выпуск\S*|выда\S*|получ\S*|renew\S*|issu\S*|acme|cert-manager)`)
	certificateNoRe  = regexp.MustCompile(`(?i)без (?:tls|сертификат)|(?:tls|сертификат).{0,40}(?:не (?:нуж|использ)|отсутств)`)
	vmRe             = regexp.MustCompile(`(?i)виртуальн\S* машин|\bvm\b|\bвм\b|virtual machine`)
	sizingRe         = regexp.MustCompile(`(?i)\b\d+\s*(?:v?cpu|ядер|core)\b[^\n,;]{0,60}\b\d+\s*(?:гб|gb|gi|гиб|ram)\b|\b\d+\s*(?:гб|gb|gi|гиб|ram)\b[^\n,;]{0,60}\b\d+\s*(?:v?cpu|ядер|core)\b`)
	closedNetRe      = regexp.MustCompile(`(?i)закрыт\S* сет|изолирован\S* сет|без выхода в интернет|без доступа в интернет|private network`)
	externalNetRe    = regexp.MustCompile(`(?i)выход в интернет|доступ из интернет|внешн\S* сет|public network|internet`)
	internalNetRe    = regexp.MustCompile(`(?i)внутренн\S* сет|internal network|корпоративн\S* сет`)
	publicIngressRe  = regexp.MustCompile(`(?i)доступ из интернет|public ingress|публичн\S* вход|внешн\S* вход`)
	proxyEgressRe    = regexp.MustCompile(`(?i)(?:egress|исходящ\S*|выход).{0,60}(?:proxy|прокси)`)
	isolationNetRe   = regexp.MustCompile(`(?i)изолирован\S* сет`)
	tlsTerminationRe = regexp.MustCompile(`(?i)tls[- ]?терминац|termination`)
	accessRe         = regexp.MustCompile(`(?i)\brbac\b|разграничени\S* доступ|\biam\b|\bvpn\b|\bldap\b|\bsso\b|роль.*доступ`)
	backupNoRe       = regexp.MustCompile(`(?i)без резервн\S* копир|бэкап\S* (?:нет|не предусмотр|не требует)|backup\s+(?:is\s+)?(?:not\s+(?:required|available)|none)\b`)
	backupYesRe      = regexp.MustCompile(`(?i)резервн\S* копир|\bбэкап\b|\bbackup\b|snapshot`)
	domainRe         = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:ru|com|рф|net|org|io|dev|local)\b`)
)

type envRule struct {
	name string
	re   *regexp.Regexp
}

var envRules = []envRule{
	{"dev", regexp.MustCompile(`(?i)\bdev\b|development|разработк`)},
	{"test", regexp.MustCompile(`(?i)\btest\b|тестов\S* сред|тестов\S* стенд`)},
	{"stage", regexp.MustCompile(`(?i)\bstag(?:e|ing)\b|препрод|предпрод`)},
	{"demo", regexp.MustCompile(`(?i)\bdemo\b|демо`)},
	{"prod", regexp.MustCompile(`(?i)\bprod\b|production|продуктив|промышленн`)},
}

// excludedRe — начало исключённой части строки PRD.
var excludedRe = regexp.MustCompile(`(?i)не\s+входит|не\s+входят|вне\s+scope|out\s+of\s+scope|не\s+делаем|не\s+включ`)

// includedPart — строка до исключённой части ("Входит: … Не входит: …").
func includedPart(line string) string {
	if loc := excludedRe.FindStringIndex(line); loc != nil {
		return line[:loc[0]]
	}
	return line
}

// DetectPlatform extracts platform facts from a Markdown PRD by rules. It is
// deterministic: the same PRD always yields the same platform.
func DetectPlatform(md string) Platform {
	sections := ParseSections(md)
	lines := strings.Split(md, "\n")
	p := Platform{Sources: map[string]Citation{}, CertificateState: DecisionUnknown, BackupState: DecisionUnknown}
	cite := func(field string, i int) {
		if _, ok := p.Sources[field]; ok {
			return
		}
		c := Citation{Line: i + 1, Quote: quote(lines[i])}
		if s, ok := SectionAt(sections, i+1); ok {
			c.Section = s.ID
		}
		p.Sources[field] = c
	}

	counts := map[string]int{}
	firstLine := map[string]int{}
	explicit, explicitLine := "", -1
	envSeen := map[string]bool{}
	domainSeen := map[string]bool{}
	for i, raw := range lines {
		line := plain(raw)
		if line == "" {
			continue
		}
		for _, pr := range providers {
			if !pr.re.MatchString(line) {
				continue
			}
			if negationRe.MatchString(line) && !providerRowRe.MatchString(line) {
				// "AWS запрещён": a provider mentioned to be excluded is not a vote.
				continue
			}
			counts[pr.name]++
			if _, ok := firstLine[pr.name]; !ok {
				firstLine[pr.name] = i
			}
			if explicit == "" && providerRowRe.MatchString(line) {
				explicit, explicitLine = pr.name, i
			}
		}
		if p.Region == "" {
			if m := regionRe.FindString(line); m != "" {
				p.Region = strings.ToLower(m)
				cite("region", i)
			}
		}
		if !p.Kubernetes && k8sRe.MatchString(line) {
			p.Kubernetes = true
			cite("kubernetes", i)
		}
		// Shutdown lines name environments generically ("тестовых сред ночью").
		// "Входит: среды … Не входит: промышленная эксплуатация" — исключённое
		// в той же строке средой не считается.
		if envLine := includedPart(line); envLineRe.MatchString(envLine) && !shutdownRe.MatchString(envLine) {
			matched := map[string]bool{}
			for _, r := range envRules {
				if r.re.MatchString(envLine) {
					matched[r.name] = true
				}
			}
			// "две (Dev, Prod) — вторая среда в пилоте — демо-стенд": demo stands in for prod.
			if matched["demo"] && matched["prod"] {
				delete(matched, "prod")
			}
			for name := range matched {
				if !envSeen[name] {
					envSeen[name] = true
					cite("env."+name, i)
				}
			}
		}
		if !p.AutoShutdown && shutdownRe.MatchString(line) {
			p.AutoShutdown = true
			cite("autoShutdown", i)
		}
		if !p.Sandbox && isolationRe.MatchString(line) && untrustedRe.MatchString(line) {
			p.Sandbox = true
			cite("sandbox", i)
		}
		if secretsLineRe.MatchString(line) {
			switch {
			case managedSecRe.MatchString(line) && p.Secrets == "":
				p.Secrets = "managed"
				cite("secrets", i)
			case vaultRe.MatchString(line) && !vaultNegatedRe.MatchString(line) && p.Secrets == "":
				p.Secrets = "HashiCorp Vault"
				cite("secrets", i)
			}
		}
		set := func(field string, dst *string, value string) {
			if *dst == "" {
				*dst = value
				cite(field, i)
			}
		}
		if registryRe.MatchString(line) {
			set("registry", &p.Registry, "Container Registry")
		}
		if cicdRe.MatchString(line) {
			set("cicd", &p.CICD, "CI/CD pipeline")
		}
		if monitoringRe.MatchString(line) {
			set("monitoring", &p.Monitoring, "Мониторинг")
		}
		if customerSecRe.MatchString(line) && !p.CustomerSecurity {
			p.CustomerSecurity = true
			cite("customerSecurity", i)
		}
		if balancerRe.MatchString(line) && !p.LoadBalancer {
			p.LoadBalancer = true
			cite("loadBalancer", i)
		}
		if certificateNoRe.MatchString(line) {
			p.CertificateState = DecisionNo
			cite("certificates", i)
		} else if certificateRe.MatchString(line) {
			set("certificates", &p.Certificates, "TLS-сертификаты")
			p.CertificateState = DecisionYes
		}
		if vmRe.MatchString(line) && !p.VMs {
			p.VMs = true
			cite("vms", i)
		}
		if p.Sizing == "" {
			if size := sizingRe.FindString(line); size != "" {
				set("sizing", &p.Sizing, size)
			}
		}
		if p.Network == "" {
			switch {
			case closedNetRe.MatchString(line):
				set("network", &p.Network, "Закрытая сеть")
			case externalNetRe.MatchString(line):
				set("network", &p.Network, "Внешняя сеть / интернет")
			case internalNetRe.MatchString(line):
				set("network", &p.Network, "Внутренняя сеть")
			}
		}
		// Network properties are independent: a private segment may still have
		// controlled outbound access through a proxy.
		if p.NetworkProfile.Ingress == "" {
			switch {
			case publicIngressRe.MatchString(line) && !negationRe.MatchString(line):
				p.NetworkProfile.Ingress = "public"
				cite("network.ingress", i)
			case closedNetRe.MatchString(line) || internalNetRe.MatchString(line):
				p.NetworkProfile.Ingress = "private"
				cite("network.ingress", i)
			}
		}
		if p.NetworkProfile.Egress == "" {
			switch {
			case proxyEgressRe.MatchString(line):
				p.NetworkProfile.Egress = "proxy"
				cite("network.egress", i)
			case closedNetRe.MatchString(line):
				p.NetworkProfile.Egress = "none"
				cite("network.egress", i)
			case externalNetRe.MatchString(line):
				p.NetworkProfile.Egress = "open"
				cite("network.egress", i)
			}
		}
		if p.NetworkProfile.Segment == "" {
			switch {
			case isolationNetRe.MatchString(line):
				p.NetworkProfile.Segment = "isolated"
				cite("network.segment", i)
			case internalNetRe.MatchString(line):
				p.NetworkProfile.Segment = "internal"
				cite("network.segment", i)
			}
		}
		if p.NetworkProfile.TLS == "" && (p.LoadBalancer || tlsTerminationRe.MatchString(line)) {
			p.NetworkProfile.TLS = "terminated"
			cite("network.tls", i)
		}
		if accessRe.MatchString(line) {
			set("access", &p.Access, "Разграничение доступа")
		}
		if p.Backups == "" {
			switch {
			case backupNoRe.MatchString(line):
				set("backups", &p.Backups, "Бэкапы не предусмотрены")
				p.BackupState = DecisionNo
			case backupYesRe.MatchString(line):
				set("backups", &p.Backups, "Резервное копирование")
				p.BackupState = DecisionYes
			}
		}
		for _, domain := range domainRe.FindAllString(strings.ToLower(line), -1) {
			if !domainSeen[domain] {
				domainSeen[domain] = true
				p.Domains = append(p.Domains, domain)
				cite("domain."+domain, i)
			}
		}
	}

	switch {
	case explicit != "":
		p.Provider = explicit
		cite("provider", explicitLine)
	case len(counts) > 0:
		names := make([]string, 0, len(counts))
		for n := range counts {
			names = append(names, n)
		}
		sort.Slice(names, func(i, j int) bool {
			if counts[names[i]] != counts[names[j]] {
				return counts[names[i]] > counts[names[j]]
			}
			return firstLine[names[i]] < firstLine[names[j]]
		})
		p.Provider = names[0]
		cite("provider", firstLine[names[0]])
	}
	if p.Secrets == "managed" {
		p.Secrets = "Secret Manager"
		for _, pr := range providers {
			if pr.name == p.Provider {
				p.Secrets = pr.secrets
			}
		}
	}
	for _, r := range envRules {
		if envSeen[r.name] {
			p.Environments = append(p.Environments, r.name)
		}
	}
	if len(p.Sources) == 0 {
		p.Sources = nil
	}
	return p
}

// ProvidersIn lists the cloud providers a text (a diagram, a spec) names.
func ProvidersIn(text string) []string {
	var out []string
	for _, pr := range providers {
		if pr.re.MatchString(text) {
			out = append(out, pr.name)
		}
	}
	return out
}

func quote(s string) string {
	s = plain(s)
	if r := []rune(s); len(r) > 160 {
		return string(r[:160]) + "…"
	}
	return s
}
