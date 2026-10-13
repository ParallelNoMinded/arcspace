// Package wbsplan derives the mandatory engineering work of a project from its
// graph (internal/archgraph): every container, store, integration,
// environment and every control of the security, observability and delivery
// views needs work in the WBS. Each work item gets a norm from the catalog
// and is matched against the tasks already in the WBS, so the architect sees
// what the WBS misses and how many hours it is worth. Deterministic, no LLM.
package wbsplan

import (
	"math"
	"sort"
	"strings"

	"arcspace/backend/internal/archgraph"
	"arcspace/backend/internal/views"
)

// Norm is one entry of the estimation catalog.
type Norm struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Category  string  `json:"category,omitempty"`
	BaseHours float64 `json:"baseHours"`
}

// Item is one piece of mandatory work.
type Item struct {
	ID          string   `json:"id"`
	Area        string   `json:"area"`
	Target      string   `json:"target"` // graph node id or view control id
	TargetLabel string   `json:"targetLabel"`
	Work        string   `json:"work"`
	Basis       string   `json:"basis,omitempty"` // PRD section, decision id or "norm"
	Decided     bool     `json:"decided"`         // false: the view marks the control as a gap
	NormID      string   `json:"normId,omitempty"`
	NormTitle   string   `json:"normTitle,omitempty"`
	Hours       float64  `json:"hours"`
	CoveredBy   []string `json:"coveredBy,omitempty"` // task node ids
	keys        []string
	query       string
}

// Covered reports whether a WBS task already does the work.
func (it Item) Covered() bool { return len(it.CoveredBy) > 0 }

// AreaTotal sums one area of the plan.
type AreaTotal struct {
	Area         string  `json:"area"`
	Items        int     `json:"items"`
	Covered      int     `json:"covered"`
	MissingHours float64 `json:"missingHours"`
}

// Plan is the mandatory work of a project.
type Plan struct {
	Items        []Item      `json:"items"`
	Covered      int         `json:"covered"`
	Missing      int         `json:"missing"`
	Undecided    int         `json:"undecided"` // missing items whose control is not decided yet
	MissingHours float64     `json:"missingHours"`
	Areas        []AreaTotal `json:"areas"`
}

// Areas in display order.
const (
	AreaContainers    = "Контейнеры"
	AreaStores        = "Хранилища"
	AreaIntegrations  = "Интеграции"
	AreaEnvironments  = "Среды"
	AreaSecurity      = "Безопасность"
	AreaObservability = "Наблюдаемость"
	AreaPipelines     = "Пайплайны"
	AreaFeatures      = "Функциональность"
)

var areaOrder = []string{AreaContainers, AreaStores, AreaIntegrations, AreaEnvironments, AreaSecurity, AreaObservability, AreaPipelines, AreaFeatures}

// controlWork: view control id → work wording, norm query and task keywords.
var controlWork = map[string]struct{ work, query, keys string }{
	"tls":           {"Настройка TLS на внешних и внутренних связях", "tls сертификат шифрование https", "tls ssl https сертификат"},
	"waf":           {"Защита периметра: WAF, rate limiting", "waf защита периметр ingress", "waf периметр rate"},
	"auth":          {"Аутентификация и авторизация", "аутентификация авторизация sso oauth роли", "аутентифик авториз sso oauth keycloak ролев"},
	"secrets":       {"Хранилище секретов и выдача секретов сервисам", "секреты vault хранилище секретов", "секрет vault"},
	"at_rest":       {"Шифрование данных на диске и бэкапов", "шифрование дисков бэкап", "шифрован бэкап резервн"},
	"isolation":     {"Изолированный контур исполнения кода", "песочница изоляция контейнер sandbox", "песочниц sandbox изоляц изолирован"},
	"guardrails":    {"Guardrails LLM на входе и выходе", "guardrails фильтрация промптов llm", "guardrail фильтрац модерац"},
	"audit":         {"Журнал аудита действий", "аудит журнал действий", "аудит журнал"},
	"pii":           {"Обработка персональных данных (152-ФЗ)", "персональные данные 152-фз", "персональн 152-фз"},
	"collector":     {"Сбор телеметрии OpenTelemetry", "opentelemetry телеметрия мониторинг", "opentelemetry otel телеметр"},
	"correlation":   {"Сквозной Correlation ID", "трассировка correlation логирование", "correlation"},
	"logs":          {"Централизованные логи", "логирование логи elk loki", "логирован логи loki"},
	"traces":        {"Системные трейсы", "трассировка трейсы tempo jaeger", "трейс трассиров tempo jaeger"},
	"metrics":       {"Метрики сервисов", "метрики мониторинг prometheus", "метрик prometheus мониторинг"},
	"alerts":        {"Алерты и дежурство", "алерты оповещения мониторинг", "алерт оповещен"},
	"dashboards":    {"Дашборды и витрины", "дашборды grafana витрины", "дашборд grafana витрин"},
	"llm_traces":    {"LLM-трейсы: промпты, токены, стоимость", "llm трейсы langfuse phoenix наблюдаемость", "langfuse phoenix llm-трейс"},
	"ci":            {"CI: сборка и проверки", "ci/cd пайплайн сборка", "ci/cd пайплайн gitlab"},
	"tests":         {"Автотесты в пайплайне", "автотесты тестирование", "автотест тестирован"},
	"registry":      {"Реестр образов", "реестр образов registry docker", "registry реестр"},
	"iac":           {"IaC и развёртывание сред", "terraform iac инфраструктура развертывание", "terraform iac helm инфраструктур"},
	"security_scan": {"Проверки безопасности и лицензий в CI", "сканирование уязвимостей sast лицензии", "sast уязвим лиценз"},
	"eval":          {"Eval-контур LLM: набор, метрики качества", "оценка качества llm eval", "eval качеств"},
}

// genericWords do not identify a target by themselves.
var genericWords = map[string]bool{"серви": true, "servi": true, "систе": true, "модул": true, "прило": true, "backe": true, "front": true}

// Build derives the plan from the graph, matches norms and WBS tasks.
func Build(g archgraph.Graph, norms []Norm) Plan {
	items := designItems(g)
	for _, kind := range views.Kinds {
		v, err := views.Render(kind, g)
		if err != nil {
			continue
		}
		area := map[string]string{"security": AreaSecurity, "observability": AreaObservability, "pipelines": AreaPipelines}[kind]
		for _, c := range v.Controls {
			w, ok := controlWork[c.ID]
			if !ok {
				w.work, w.query, w.keys = c.Name, c.Name, c.Name
			}
			basis := c.Source
			if basis == "" {
				basis = "norm"
			}
			items = append(items, Item{ID: "ctl:" + c.ID, Area: area, Target: c.ID, TargetLabel: c.Name, Work: w.work,
				Basis: basis, Decided: c.Present, query: w.query, keys: stems(w.keys)})
		}
	}
	tasks := g.OfKind(archgraph.KindTask)
	ix := g.Index()
	for i := range items {
		it := &items[i]
		if n, ok := matchNorm(it.query, norms); ok {
			it.NormID, it.NormTitle, it.Hours = n.ID, n.Title, n.BaseHours
		}
		for _, t := range tasks {
			if covers(t, *it, ix) {
				it.CoveredBy = append(it.CoveredBy, t.ID)
			}
		}
	}
	return summarize(items)
}

// designItems — work for elements of the system layer.
func designItems(g archgraph.Graph) []Item {
	var out []Item
	add := func(n archgraph.Node, area, work, query string) {
		out = append(out, Item{ID: "node:" + n.ID, Area: area, Target: n.ID, TargetLabel: n.Label, Work: work,
			Basis: basisOf(n.Provenance), Decided: true, query: query, keys: nameKeys(n.Label)})
	}
	for _, n := range sorted(g.OfKind(archgraph.KindContainer)) {
		add(n, AreaContainers, "Каркас и развёртывание сервиса «"+n.Label+"»", "микросервис каркас сервиса backend "+n.Props["tech"])
	}
	for _, n := range sorted(g.OfKind(archgraph.KindStore)) {
		q := map[string]string{"queue": "очередь брокер сообщений", "cache": "кэш redis"}[n.Props["role"]]
		if q == "" {
			q = "база данных схема миграции"
		}
		add(n, AreaStores, "Развёртывание и настройка хранилища «"+n.Label+"»", q+" "+n.Props["tech"])
	}
	for _, n := range sorted(g.OfKind(archgraph.KindExternal)) {
		add(n, AreaIntegrations, "Интеграция с «"+n.Label+"»", "интеграция внешней системой api")
	}
	for _, n := range sorted(g.OfKind(archgraph.KindEnv)) {
		out = append(out, Item{ID: "node:" + n.ID, Area: AreaEnvironments, Target: n.ID, TargetLabel: n.Label,
			Work: "Подготовка среды " + n.Label, Basis: basisOf(n.Provenance), Decided: true,
			query: "стенд окружение инфраструктура kubernetes", keys: []string{strings.ToLower(n.Label)}})
	}
	return out
}

func basisOf(p archgraph.Provenance) string {
	switch p.Source {
	case archgraph.SourcePRD, archgraph.SourceDecision, archgraph.SourceArchitect:
		if p.Ref != "" {
			return p.Ref
		}
		return string(p.Source)
	}
	return string(p.Source)
}

func sorted(ns []archgraph.Node) []archgraph.Node {
	sort.Slice(ns, func(i, j int) bool { return ns[i].ID < ns[j].ID })
	return ns
}

// covers: the task realizes the target in the graph, or names it.
func covers(t archgraph.Node, it Item, ix archgraph.Index) bool {
	for _, e := range ix.Out[t.ID] {
		if e.Kind == archgraph.EdgeRealizes && e.To == it.Target {
			return true
		}
	}
	if len(it.keys) == 0 {
		return false
	}
	label := strings.ToLower(t.Label + " " + t.Props["description"])
	for _, k := range it.keys {
		if strings.Contains(label, k) {
			return true
		}
	}
	return false
}

// matchNorm — the norm whose title and category share the most stems with
// the query; ties go to the shorter title (the more specific norm). Fewer
// than two shared stems (one for a one-word query) is no norm: hours stay 0
// and the architect sees it, instead of a guessed estimate.
func matchNorm(query string, norms []Norm) (Norm, bool) {
	q := stems(query)
	if len(q) == 0 {
		return Norm{}, false
	}
	best, bestHits := Norm{}, 0
	for _, n := range norms {
		text := strings.ToLower(n.Title + " " + n.Category)
		hits := 0
		for _, s := range q {
			if strings.Contains(text, s) {
				hits++
			}
		}
		if hits > bestHits || (hits == bestHits && hits > 0 && len(n.Title) < len(best.Title)) {
			best, bestHits = n, hits
		}
	}
	need := 2
	if len(q) == 1 {
		need = 1
	}
	if bestHits < need {
		return Norm{}, false
	}
	return best, true
}

// stems — lower-case word prefixes (5 runes) of words of 3+ runes: a crude
// stemmer good enough for Russian inflection in task and norm titles.
func stems(s string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r == '-' || r == '/' || r == '.' || isLetterOrDigit(r))
	}) {
		r := []rune(strings.Trim(w, "-/."))
		if len(r) < 3 {
			continue
		}
		if len(r) > 5 {
			r = r[:5]
		}
		k := string(r)
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// nameKeys — stems of a target name that identify it in a task title.
func nameKeys(name string) []string {
	var out []string
	for _, s := range stems(name) {
		if !genericWords[s] && len([]rune(s)) >= 4 {
			out = append(out, s)
		}
	}
	return out
}

func isLetterOrDigit(r rune) bool {
	return r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'а' && r <= 'я') || r == 'ё'
}

func summarize(items []Item) Plan {
	p := Plan{Items: items}
	byArea := map[string]*AreaTotal{}
	for _, it := range items {
		a := byArea[it.Area]
		if a == nil {
			a = &AreaTotal{Area: it.Area}
			byArea[it.Area] = a
		}
		a.Items++
		if it.Covered() {
			a.Covered++
			p.Covered++
			continue
		}
		p.Missing++
		if !it.Decided {
			p.Undecided++
		}
		a.MissingHours += it.Hours
		p.MissingHours += it.Hours
	}
	for _, name := range areaOrder {
		if a := byArea[name]; a != nil {
			a.MissingHours = round1(a.MissingHours)
			p.Areas = append(p.Areas, *a)
		}
	}
	p.MissingHours = round1(p.MissingHours)
	return p
}

func round1(h float64) float64 { return math.Round(h*10) / 10 }
