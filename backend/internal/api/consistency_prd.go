package api

// Проверки соответствия PRD и связности схем между собой, которых не было в
// CheckConsistency: облако и среды Deploy против паспорта PRD, таблицы из
// Sequence против ERD, покрытие историй операциями OpenAPI (x-stories).

import (
	"encoding/json"
	"regexp"
	"strings"

	"arcspace/backend/internal/passport"
)

var (
	seqSQLTableRe = regexp.MustCompile(`(?i)\b(?:insert\s+into|delete\s+from)\s+([a-z_][a-z0-9_]*)|\bselect\b[^\n]*?\bfrom\s+([a-z_][a-z0-9_]*)|\bupdate\s+([a-z_][a-z0-9_]*)\s+set\b`)
	xStoriesRe    = regexp.MustCompile(`(?m)x-stories:\s*\[([^\]]*)\]|x-stories:\s*\n((?:\s*-\s*[^\n]+\n?)+)`)
	sandboxPoolRe = regexp.MustCompile(`(?i)изолированн|sandbox|песочниц`)
)

func prdConformanceFindings(in CheckInput) []ConsistencyFinding {
	var out []ConsistencyFinding
	deploy := in.Diagrams["deploy"]
	if strings.TrimSpace(in.PRD) == "" || strings.TrimSpace(deploy) == "" {
		return nil
	}
	p := passport.DetectPlatform(in.PRD)
	cite := func(field string) string {
		if c, ok := p.Sources[field]; ok && c.Section != "" {
			return " (PRD " + c.Section + ")"
		}
		return ""
	}
	if p.Provider != "" {
		for _, other := range passport.ProvidersIn(deploy) {
			if other != p.Provider {
				out = append(out, ConsistencyFinding{
					Category: "stack", Severity: string(SevBlocker),
					Message:    "Облако в Deploy не совпадает с PRD: " + other + " вместо " + p.Provider + cite("provider"),
					Location:   "deploy: " + other,
					Suggestion: "Разместите систему в " + p.Provider + ".",
				})
			}
		}
	}
	low := strings.ToLower(deploy)
	for _, e := range p.Environments {
		if !strings.Contains(low, e) {
			out = append(out, ConsistencyFinding{
				Category: "structure", Severity: string(SevMajor),
				Message:    "Среда " + e + " из PRD отсутствует в Deploy" + cite("env."+e),
				Location:   "deploy: среда " + e,
				Suggestion: "Покажите все среды из PRD.",
			})
		}
	}
	if p.Sandbox && !sandboxPoolRe.MatchString(deploy) {
		out = append(out, ConsistencyFinding{
			Category: "security", Severity: string(SevBlocker),
			Message:    "PRD требует исполнять код пользователей изолированно без сети, а в Deploy нет изолированного контура" + cite("sandbox"),
			Location:   "deploy: песочница",
			Suggestion: "Вынесите исполнение кода в отдельный пул узлов без доступа в сеть.",
		})
	}
	// Семантический линтер Deploy: обязательные элементы появляются только
	// когда соответствующий факт подтверждён PRD. Каждая находка несёт ссылку
	// на раздел PRD через cite, поэтому её можно проверить, а не гадать.
	require := func(enabled bool, field, needle, title, suggestion string, severity ConsistencySeverity) {
		if enabled && !strings.Contains(low, strings.ToLower(needle)) {
			out = append(out, ConsistencyFinding{Category: "security", Severity: string(severity),
				Message: title + " отсутствует в Deploy" + cite(field), Location: "deploy: " + needle, Suggestion: suggestion})
		}
	}
	require(p.LoadBalancer, "loadBalancer", "балансиров", "Балансировщик из PRD", "Добавьте edge/LB перед runtime.", SevMajor)
	require(p.Registry != "", "registry", "registry", "Container Registry из PRD", "Покажите registry и путь образа до runtime.", SevMajor)
	require(p.CICD != "", "cicd", "ci/cd", "CI/CD из PRD", "Покажите CI/CD → registry → runtime.", SevMajor)
	require(p.Monitoring != "", "monitoring", "мониторинг", "Мониторинг из PRD", "Добавьте метрики, логи и алерты.", SevMajor)
	require(p.Backups != "", "backups", "бэкап", "Политика бэкапов из PRD", "Укажите резервное копирование у хранилищ.", SevMajor)
	require(p.Access != "" || p.CustomerSecurity, "access", "доступ", "Разграничение доступа из PRD", "Покажите RBAC/IAM и границу доступа.", SevMajor)
	if p.Certificates != "" && !strings.Contains(low, "сертификат") && !strings.Contains(low, "tls") {
		out = append(out, ConsistencyFinding{Category: "security", Severity: string(SevMajor), Message: "TLS-сертификаты из PRD отсутствуют в Deploy" + cite("certificates"), Location: "deploy: TLS", Suggestion: "Покажите выпуск сертификатов и точку TLS-терминации."})
	}
	return out
}

func crossArtifactFindings(in CheckInput) []ConsistencyFinding {
	var out []ConsistencyFinding
	// Sequence пишет и читает только таблицы ERD.
	if seq, erd := in.Diagrams["sequence"], in.Diagrams["er"]; strings.TrimSpace(seq) != "" && strings.TrimSpace(erd) != "" {
		tables := map[string]bool{}
		for _, t := range parseER(erd).Tables {
			tables[strings.ToLower(t.ID)] = true
			tables[strings.ToLower(t.Label)] = true
		}
		seen := map[string]bool{}
		for _, m := range seqSQLTableRe.FindAllStringSubmatch(seq, -1) {
			t := strings.ToLower(m[1] + m[2] + m[3])
			if t == "" || seen[t] || tables[t] || tables[strings.TrimSuffix(t, "s")] || tables[t+"s"] {
				continue
			}
			seen[t] = true
			out = append(out, ConsistencyFinding{
				Category: "data", Severity: string(SevMajor),
				Message:    "Таблица из Sequence отсутствует в ERD: " + t,
				Location:   "sequence: таблица " + t,
				Suggestion: "Используйте таблицы ERD или добавьте таблицу в модель.",
			})
		}
	}
	// Каждая история WBS обслужена операцией OpenAPI (x-stories). Спеки без
	// x-stories (до ADR о покрытии) не проверяются.
	if strings.TrimSpace(in.Spec) != "" {
		var stories []WBSStory
		_ = json.Unmarshal(in.WBS.Stories, &stories)
		covered, any := specStoryRefs(in.Spec)
		if any && len(stories) > 0 {
			var miss []string
			for _, s := range stories {
				if !covered[strings.ToLower(s.ID)] {
					miss = append(miss, s.ID+" «"+s.Name+"»")
				}
			}
			if len(miss) > 0 {
				out = append(out, ConsistencyFinding{
					Category: "api", Severity: string(SevMajor),
					Message:    "Истории без операций API: " + strings.Join(capMisses(miss), ", "),
					Location:   "api: покрытие историй",
					Suggestion: "Добавьте операции с x-stories для этих историй.",
				})
			}
		}
	}
	return out
}

// specStoryRefs — id историй из x-stories спеки (в нижнем регистре); any —
// в спеке есть хотя бы одна разметка x-stories.
func specStoryRefs(spec string) (map[string]bool, bool) {
	refs := map[string]bool{}
	ms := xStoriesRe.FindAllStringSubmatch(spec, -1)
	for _, m := range ms {
		var ids []string
		if m[1] != "" {
			ids = strings.Split(m[1], ",")
		} else {
			for _, line := range strings.Split(m[2], "\n") {
				ids = append(ids, strings.TrimPrefix(strings.TrimSpace(line), "-"))
			}
		}
		for _, id := range ids {
			if id = strings.Trim(strings.TrimSpace(id), `"'`); id != "" {
				refs[strings.ToLower(id)] = true
			}
		}
	}
	return refs, len(ms) > 0
}
