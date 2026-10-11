package api

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// Связь генерации WBS агентом Hermes с проверкой консистентности (ADR-033).
// Hermes получает архитектуру проекта (контейнеры, внешние системы, ресурсы API,
// таблицы ERD) в задании, проверяет черновик WBS инструментом check_wbs и при
// сдаче получает отчёт; отчёт сохраняется в историю консистентности проекта.
// Для WBS от Hermes к детерминированным проверкам добавляются формулировка
// задач (правила навыка оценки) и покрытие архитектуры задачами.

// ArchContext — архитектура проекта для формулировки задач WBS.
type ArchContext struct {
	Containers      []string `json:"containers,omitempty" jsonschema:"контейнеры C2 (идентификаторы на схеме)"`
	ExternalSystems []string `json:"external_systems,omitempty" jsonschema:"внешние системы C1/C2"`
	APIPaths        []string `json:"api_paths,omitempty" jsonschema:"пути OpenAPI-спеки"`
	Tables          []string `json:"tables,omitempty" jsonschema:"таблицы ERD"`
	HasUI           bool     `json:"has_ui" jsonschema:"в схемах есть пользовательский интерфейс — нужны задачи фронтенда"`
}

func (a ArchContext) empty() bool {
	return len(a.Containers)+len(a.ExternalSystems)+len(a.APIPaths)+len(a.Tables) == 0 && !a.HasUI
}

const archListLimit = 80

func sortedCapped(m map[string]bool, n int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return capList(out, n)
}

// archContextFrom — архитектура из артефактов проекта (те же разборы, что у
// проверок консистентности).
func archContextFrom(in CheckInput) ArchContext {
	var a ArchContext
	collect := func(re interface {
		FindAllStringSubmatch(string, int) [][]string
	}, codes ...string) map[string]bool {
		m := map[string]bool{}
		for _, code := range codes {
			for _, x := range re.FindAllStringSubmatch(code, -1) {
				m[x[1]] = true
			}
		}
		return m
	}
	a.Containers = sortedCapped(collect(c4ContRe, in.Diagrams["c2"]), archListLimit)
	a.ExternalSystems = sortedCapped(collect(c4ExtRe, in.Diagrams["c1"], in.Diagrams["c2"]), archListLimit)
	// Таблицы — по alias (id на схеме): label бывает русским, а FK и archRefs пишут по id.
	tables := map[string]bool{}
	for _, x := range tableDeclRe.FindAllStringSubmatch(in.Diagrams["er"], -1) {
		tables[x[2]] = true
	}
	a.Tables = sortedCapped(tables, archListLimit)
	paths := map[string]bool{}
	for _, m := range specPathRe.FindAllStringSubmatch(in.Spec, -1) {
		if p := strings.TrimSpace(m[1]); strings.HasPrefix(p, "/") && len(p) > 1 {
			paths[p] = true
		}
	}
	a.APIPaths = sortedCapped(paths, archListLimit)
	all := strings.ToLower(in.Diagrams["c1"] + "\n" + in.Diagrams["c2"] + "\n" + in.Diagrams["c3"] + "\n" + in.Diagrams["deploy"])
	a.HasUI = uiHintRe.MatchString(all)
	return a
}

var vagueTaskVerbs = map[string]bool{"реализовать": true, "уточнить": true, "сделать": true, "доработать": true, "разработать": true, "настроить": true}

func hasCyrillic(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}
	return false
}

func taskLocation(t WBSTask) string {
	tr := "full"
	if taskTrack(t) == TrackAI {
		tr = "ai"
	}
	return fmt.Sprintf("wbs task: %s (%s) «%s»", t.ID, tr, truncate(t.Name, 60))
}

// wbsFormulationFindings — формулировка задач по правилам навыка оценки:
// конкретное название на русском, обоснование, часы без норматива в диапазоне.
func wbsFormulationFindings(tasks []WBSTask) []ConsistencyFinding {
	var out []ConsistencyFinding
	count := map[string]int{}
	add := func(kind string, f ConsistencyFinding) {
		if count[kind]++; count[kind] <= 5 {
			out = append(out, f)
		}
	}
	for _, t := range tasks {
		name := strings.TrimSpace(t.Name)
		words := strings.Fields(strings.ToLower(name))
		if name != "" && (len([]rune(name)) < 15 || (len(words) <= 2 && vagueTaskVerbs[words[0]])) {
			add("vague", ConsistencyFinding{Category: "estimate", Severity: string(SevMinor),
				Message: "Неконкретное название задачи", Location: taskLocation(t),
				Suggestion: "Назовите, что именно сделать: компонент, эндпоинт, таблица, экран."})
		}
		if name != "" && !hasCyrillic(name) {
			add("lang", ConsistencyFinding{Category: "estimate", Severity: string(SevMinor),
				Message: "Название задачи не на русском", Location: taskLocation(t)})
		}
		if strings.TrimSpace(t.EstimateRationale) == "" {
			add("rationale", ConsistencyFinding{Category: "estimate", Severity: string(SevMinor),
				Message: "Нет обоснования оценки", Location: taskLocation(t),
				Suggestion: "Объясните, чем определяется объём задачи и выбор норматива."})
		}
		if t.NormID == "" && t.EstimatedHours > 0 {
			lo, hi := 2.0, 12.0
			if taskTrack(t) == TrackAI {
				lo, hi = 0.5, 6
			}
			if t.EstimatedHours < lo || t.EstimatedHours > hi {
				add("hours", ConsistencyFinding{Category: "estimate", Severity: string(SevMinor),
					Message:    fmt.Sprintf("Часы без норматива вне диапазона %s–%s ч", formatScale(lo), formatScale(hi)),
					Location:   taskLocation(t) + fmt.Sprintf(": %s ч", formatScale(t.EstimatedHours)),
					Suggestion: "Разбейте задачу или подберите норматив."})
			}
		}
	}
	return out
}

// apiResource — значимый сегмент пути OpenAPI: /api/v1/documents/{id} → documents.
func apiResource(path string) string {
	for _, seg := range strings.Split(strings.ToLower(path), "/") {
		if seg == "" || seg == "api" || strings.HasPrefix(seg, "{") || (len(seg) <= 3 && seg[0] == 'v' && strings.Trim(seg[1:], "0123456789") == "") {
			continue
		}
		return seg
	}
	return ""
}

// identStem — основа идентификатора для поиска в тексте задач: documents → document.
func identStem(s string) string {
	s = strings.ToLower(strings.Trim(s, `"' `))
	if strings.HasSuffix(s, "ies") && len(s) > 4 {
		return s[:len(s)-3]
	}
	return strings.TrimSuffix(s, "s")
}

// wbsCoverageFindings — ресурсы API и таблицы ERD, которых нет ни в одной
// задаче полной разработки (по идентификатору в названии, описании или критериях).
func wbsCoverageFindings(a ArchContext, tasks []WBSTask) []ConsistencyFinding {
	var text strings.Builder
	n := 0
	for _, t := range tasks {
		if taskTrack(t) == TrackAI {
			continue
		}
		n++
		text.WriteString(strings.ToLower(t.Name + "\n" + t.Description + "\n" + t.AcceptanceCriteria + "\n"))
	}
	if n == 0 {
		return nil
	}
	all := text.String()
	var out []ConsistencyFinding
	seen := map[string]bool{}
	missAPI := 0
	for _, p := range a.APIPaths {
		res := apiResource(p)
		if res == "" || seen[res] {
			continue
		}
		seen[res] = true
		if stem := identStem(res); len(stem) >= 3 && !strings.Contains(all, stem) {
			if missAPI++; missAPI <= 5 {
				out = append(out, ConsistencyFinding{Category: "estimate", Severity: string(SevMinor),
					Message: "Ресурс API не упомянут в задачах WBS", Location: "openapi: /" + res,
					Suggestion: "Добавьте задачу на ресурс или укажите путь в названии существующей."})
			}
		}
	}
	missTable := 0
	for _, tbl := range a.Tables {
		if stem := identStem(tbl); len(stem) >= 3 && !strings.Contains(all, stem) {
			if missTable++; missTable <= 5 {
				out = append(out, ConsistencyFinding{Category: "estimate", Severity: string(SevMinor),
					Message: "Таблица ERD не упомянута в задачах WBS", Location: "erd: " + tbl,
					Suggestion: "Укажите таблицу в задаче миграции или модели данных."})
			}
		}
	}
	return out
}

// consistencyWithWBS — вход проверки: артефакты проекта и WBS (черновик или
// только что сданная), как сохранённая WBS от Hermes.
func consistencyWithWBS(resultJSON []byte, wbs WBSFlatPayload) CheckInput {
	in := consistencyInputFromResult(resultJSON)
	raw := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	in.WBS.Phases, in.WBS.Epics, in.WBS.Stories = raw(wbs.Phases), raw(wbs.Epics), raw(wbs.Stories)
	in.WBS.Tasks = withoutAITasksJSON(raw(wbs.Tasks))
	in.TaskDetails = wbs.Tasks
	in.WBSSource = "hermes"
	return in
}

// WBSConsistency — итог проверки консистентности при сдаче WBS Hermes.
type WBSConsistency struct {
	Score       int                  `json:"score"`
	Verdict     string               `json:"verdict"`
	WBSFindings []ConsistencyFinding `json:"wbsFindings" jsonschema:"замечания к WBS (категория estimate) — их исправляешь ты"`
	OtherCount  int                  `json:"otherFindings" jsonschema:"замечания к схемам и спеке — не зона WBS"`
}

func summarizeConsistency(rep ConsistencyReport) *WBSConsistency {
	c := &WBSConsistency{Score: rep.Score, Verdict: rep.Verdict, WBSFindings: []ConsistencyFinding{}}
	for _, f := range rep.Findings {
		if f.Category == "estimate" {
			c.WBSFindings = append(c.WBSFindings, f)
		} else {
			c.OtherCount++
		}
	}
	return c
}
