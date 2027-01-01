package api

// Проверки соответствия PRD и связности схем между собой, которых не было в
// CheckConsistency: облако и среды Deploy против паспорта PRD, таблицы из
// Sequence против ERD, покрытие историй операциями OpenAPI (x-stories).

import (
	"encoding/json"
	"regexp"
	"strings"

	"arcspace/backend/internal/passport"

	"go.yaml.in/yaml/v3"
)

var (
	seqSQLTableRe = regexp.MustCompile(`(?i)\b(?:insert\s+into|delete\s+from)\s+([a-z_][a-z0-9_]*)|\bselect\b[^\n]*?\bfrom\s+([a-z_][a-z0-9_]*)|\bupdate\s+([a-z_][a-z0-9_]*)\s+set\b`)
	xStoriesRe    = regexp.MustCompile(`(?m)x-stories:\s*\[([^\]]*)\]|x-stories:\s*\n((?:\s*-\s*[^\n]+\n?)+)`)
	sandboxPoolRe = regexp.MustCompile(`(?i)изолированн|sandbox|песочниц`)
	deployAliasRe = regexp.MustCompile(`(?m)(?:Deployment_Node|Container(?:Db|Queue|Boundary)?|System(?:_Ext)?|Person)\s*\(\s*([A-Za-z][A-Za-z0-9_]*)`)
	deployRelRe   = regexp.MustCompile(`(?m)Rel_[A-Z]+\s*\(\s*([A-Za-z][A-Za-z0-9_]*)\s*,\s*([A-Za-z][A-Za-z0-9_]*)`)
)

func prdConformanceFindings(in CheckInput) []ConsistencyFinding {
	var out []ConsistencyFinding
	deploy := in.Diagrams["deploy"]
	if strings.TrimSpace(in.PRD) == "" {
		return nil
	}
	// Привязка к PRD исключает автоисправление API по упоминанию стороннего сервиса.
	if endpointsDisjoint(in.PRD, in.Spec) {
		out = append(out, ConsistencyFinding{
			Category: "api", Severity: string(SevMajor), Location: "PRD: операции OpenAPI",
			Message:    "Ни одна указанная в PRD пара HTTP-метод и путь не найдена в OpenAPI",
			Suggestion: "Сверьте операции сервиса с PRD и отделите вызовы внешних систем.",
		})
	}
	if strings.TrimSpace(deploy) == "" {
		return out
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
	if p.Sandbox {
		out = append(out, sandboxStorageFindings(parseC4(deploy))...)
	}
	// Semantic Deploy checks use stable node aliases, not translated text. The
	// same capability registry supplies the renderer and the linter contract.
	nodes := map[string]bool{}
	for _, m := range deployAliasRe.FindAllStringSubmatch(deploy, -1) {
		nodes[strings.ToLower(m[1])] = true
	}
	rels := map[string]bool{}
	for _, m := range deployRelRe.FindAllStringSubmatch(deploy, -1) {
		rels[strings.ToLower(m[1])+">"+strings.ToLower(m[2])] = true
	}
	for _, cap := range passport.DeployCapabilities(p) {
		if !nodes["dn_"+cap.ID] && !nodes[cap.ID] {
			out = append(out, ConsistencyFinding{Category: cap.Category, Severity: string(SevMajor),
				Message: cap.Title + " отсутствует в Deploy" + cite(cap.Source), Location: "deploy: " + cap.ID, Suggestion: cap.Suggestion})
		}
	}
	runtime := nodes["dn_runtime"] || nodes["dn_k8s"] || nodes["runtime"]
	requireRel := func(enabled bool, from, to, field, title, suggestion string) {
		if enabled && !rels[from+">"+to] {
			out = append(out, ConsistencyFinding{Category: "pipelines", Severity: string(SevMajor), Message: title + cite(field), Location: "deploy: " + from + " → " + to, Suggestion: suggestion})
		}
	}
	requireRel(p.CICD != "" && p.Registry != "", "dn_cicd", "dn_registry", "cicd", "Нет связи CI/CD → registry в Deploy", "Свяжите сборку с публикацией образа.")
	requireRel(p.Registry != "" && runtime, "dn_registry", "dn_k8s", "registry", "Нет связи registry → runtime в Deploy", "Покажите получение образа runtime-ом.")
	requireRel(p.LoadBalancer && runtime, "dn_lb", "dn_k8s", "loadBalancer", "Нет связи балансировщик → runtime в Deploy", "Направьте входной трафик в runtime.")
	requireRel(p.Certificates != "" && p.LoadBalancer, "dn_certificates", "dn_lb", "certificates", "Нет связи сертификат → TLS-терминация в Deploy", "Свяжите сертификат с балансировщиком или proxy.")
	requireRel(p.Monitoring != "" && runtime, "dn_k8s", "dn_monitoring", "monitoring", "Нет связи runtime → мониторинг в Deploy", "Покажите экспорт телеметрии из runtime.")
	if p.NetworkProfile.Ingress == "public" {
		for edge := range rels {
			if strings.HasPrefix(edge, "dn_lb>dn_") && (strings.Contains(edge, "db") || strings.Contains(edge, "store") || strings.Contains(edge, "cache")) {
				out = append(out, ConsistencyFinding{Category: "security", Severity: string(SevBlocker), Message: "Публичный ingress направлен непосредственно в хранилище" + cite("network.ingress"), Location: "deploy: " + edge, Suggestion: "Направляйте внешний трафик только через edge в runtime; хранилища оставьте во внутреннем сегменте."})
			}
		}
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
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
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

// В PRD могут упоминаться сторонние API. Отмечаем только полное отсутствие
// совпадений, не требуя добавлять в контракт каждый встреченный URL.
func endpointsDisjoint(prd, spec string) bool {
	if spec == "" {
		return false
	}
	mentioned := httpVerbRe.FindAllStringSubmatch(prd, -1)
	if len(mentioned) == 0 {
		return false
	}
	var doc struct {
		Paths map[string]map[string]yaml.Node
	}
	if yaml.Unmarshal([]byte(spec), &doc) != nil {
		return false
	}
	known := make(map[apiEndpoint]bool)
	for path, methods := range doc.Paths {
		if _, ref := methods["$ref"]; ref {
			return false
		}
		for method := range methods {
			switch method {
			case "get", "post", "put", "patch", "delete":
				known[apiEndpoint{Method: strings.ToUpper(method), Path: normEndpointPath(path)}] = true
			}
		}
	}
	for _, m := range mentioned {
		if known[apiEndpoint{Method: m[1], Path: normEndpointPath(m[2])}] {
			return false
		}
	}
	return len(known) > 0
}

// Для пула без сети прямой доступ к отдельному хранилищу противоречит
// изоляции. Связи с оркестратором и локальными компонентами не затрагиваем.
func sandboxStorageFindings(d pumlDiagram) []ConsistencyFinding {
	isolated, storage := map[string]bool{}, map[string]bool{}
	for _, e := range d.Elems {
		if e.Parent == "dn_sandbox_pool" {
			isolated[e.ID] = true
		} else if e.DB || e.Queue {
			storage[e.ID] = true
		}
	}
	var out []ConsistencyFinding
	for _, rel := range d.Rels {
		if isolated[rel[0]] && storage[rel[1]] {
			out = append(out, ConsistencyFinding{
				Category: "security", Severity: string(SevBlocker), Location: "deploy: " + rel[0] + " → " + rel[1],
				Message:    "Исполнитель из пула без сети напрямую обращается к внешнему хранилищу или очереди",
				Suggestion: "Перенесите доступ к данным в сервис вне изолированного пула.",
			})
		}
	}
	return out
}
