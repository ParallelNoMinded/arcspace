package passport

import (
	"regexp"
	"sort"
	"strings"
)

// Platform is where the system runs, as stated by the PRD. Empty fields mean
// the PRD says nothing: callers show a gap instead of inventing a value.
type Platform struct {
	Provider     string              `json:"provider,omitempty"`
	Region       string              `json:"region,omitempty"`
	Kubernetes   bool                `json:"kubernetes,omitempty"`
	Environments []string            `json:"environments,omitempty"` // ordered dev → test → stage → demo → prod
	AutoShutdown bool                `json:"autoShutdown,omitempty"`
	Sandbox      bool                `json:"sandbox,omitempty"` // untrusted code runs isolated, without network
	Secrets      string              `json:"secrets,omitempty"`
	Sources      map[string]Citation `json:"sources,omitempty"` // field → where the PRD says it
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
	providerRowRe  = regexp.MustCompile(`(?i)облачн\S* провайдер|cloud provider|хостинг|hosting|размещени`)
	negationRe     = regexp.MustCompile(`(?i)не применимо|not applicable|запрещ|не использ|без \S+ ?(?:облак|провайдер)`)
	regionRe       = regexp.MustCompile(`(?i)\b(ru-central1(?:-[abd])?|ru-moscow-1|ru-msk-\d|ru-spb-\d|ru-[a-z]+-\d)\b`)
	k8sRe          = regexp.MustCompile(`(?i)kubernetes|\bk8s\b|кубернетес`)
	envLineRe      = regexp.MustCompile(`(?i)сред|environment|стенд|\benv\b`)
	shutdownRe     = regexp.MustCompile(`(?i)авто-?тушени|тушени\S* .*ночь|auto-?shutdown|выключ\S* на ночь`)
	isolationRe    = regexp.MustCompile(`(?i)без (?:доступа в )?сет|без выхода в сеть|without network|no network|network isolation|изолированн`)
	untrustedRe    = regexp.MustCompile(`(?i)код|sql|sandbox|песочниц|запуск|исполн`)
	secretsLineRe  = regexp.MustCompile(`(?i)секрет|secret`)
	managedSecRe   = regexp.MustCompile(`(?i)сервис\S* управлени\S* секрет|secret ?manager|lockbox|key vault`)
	vaultRe        = regexp.MustCompile(`(?i)\bvault\b`)
	vaultNegatedRe = regexp.MustCompile(`(?i)vault (?:не |not )|(?:не|без|no|without) \S*\s?(?:hashicorp )?vault`)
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
	p := Platform{Sources: map[string]Citation{}}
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
