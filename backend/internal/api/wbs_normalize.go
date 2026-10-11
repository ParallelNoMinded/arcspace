package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
)

// Нормализация WBS из ответов реальных моделей. Модели часто отдают id и
// orderIndex числами или строками ("id": 1, "orderIndex": "1"), ссылаются на
// фазу по имени или вовсе не присылают фаз. Строгий json.Unmarshal в
// WBSPhase/WBSEpic/WBSStory в таких случаях отбрасывал весь массив, а эпики
// без существующей фазы не попадали в дерево редактора — WBS выглядела пустой.

// wbsIDFields — поля-ссылки, которые приводятся к строке.
var wbsIDFields = []string{"id", "phaseId", "epicId", "storyId", "normId"}

// wbsTextFields — текстовые поля: модели присылают их списком строк
// (["критерий 1", "критерий 2"]), а в структурах это строка.
var wbsTextFields = []string{"name", "description", "acceptanceCriteria", "constraints", "businessValue", "assumptions", "roleName", "complexityLabel"}

// wbsFloatFields — числовые поля задач, которые модели присылают строкой.
var wbsFloatFields = []string{"estimatedHours", "riskMultiplier", "dailyHours", "customRate"}

// coerceWBSJSON приводит в массивах phases/epics/stories/tasks ответа модели
// поля-ссылки к строкам, orderIndex к целому, числовые поля задач к числу,
// а текстовые поля-списки склеивает в строку. Если ответ не
// разбирается как JSON-объект, возвращается без изменений (дальше сработают
// фолбэки parseArrayResponse).
func coerceWBSJSON(raw string) string {
	cleaned := cleanAIJSON(raw)
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(cleaned), &obj); err != nil {
		return raw
	}
	changed := false
	for _, key := range []string{"phases", "epics", "stories", "tasks"} {
		arrRaw, ok := obj[key]
		if !ok {
			continue
		}
		var items []map[string]any
		if err := json.Unmarshal(arrRaw, &items); err != nil {
			continue
		}
		for _, it := range items {
			for _, f := range wbsIDFields {
				if v, ok := it[f]; ok {
					it[f] = flexString(v)
				}
			}
			if v, ok := it["orderIndex"]; ok {
				it["orderIndex"] = flexInt(v)
			}
			for _, f := range wbsTextFields {
				if v, ok := it[f]; ok {
					it[f] = flexTextJoin(v)
				}
			}
			for _, f := range wbsFloatFields {
				if v, ok := it[f]; ok && v != nil {
					it[f] = flexFloat(v)
				}
			}
		}
		b, err := json.Marshal(items)
		if err != nil {
			continue
		}
		obj[key] = b
		changed = true
	}
	if !changed {
		return raw
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return string(out)
}

func flexString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		if x == math.Trunc(x) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return strings.TrimSpace(fmt.Sprint(x))
	}
}

func flexTextJoin(v any) string {
	if arr, ok := v.([]any); ok {
		parts := make([]string, 0, len(arr))
		for _, x := range arr {
			if t := flexString(x); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "\n")
	}
	return flexString(v)
}

func flexFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		t := strings.TrimSpace(strings.ReplaceAll(x, ",", "."))
		// "8h", "8 ч" — берём числовой префикс.
		end := 0
		for end < len(t) && (t[end] >= '0' && t[end] <= '9' || t[end] == '.') {
			end++
		}
		if f, err := strconv.ParseFloat(t[:end], 64); err == nil {
			return f
		}
	}
	return 0
}

func flexInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
			return int(f)
		}
	}
	return 0
}

// parseWBSStructure разбирает фазы/эпики/истории из ответа модели (с приведением
// типов) и чинит иерархию через validateWBSStructure.
func parseWBSStructure(raw string) ([]WBSPhase, []WBSEpic, []WBSStory) {
	coerced := coerceWBSJSON(raw)
	phases := parseArrayResponse[WBSPhase](coerced, "phases")
	epics := parseArrayResponse[WBSEpic](coerced, "epics")
	stories := parseArrayResponse[WBSStory](coerced, "stories")
	return validateWBSStructure(phases, epics, stories)
}

// defaultWBSPhaseName — фаза, создаваемая, когда модель прислала эпики без фаз.
const defaultWBSPhaseName = "Основная фаза"

// ensureWBSIDs проставляет недостающие id (модели иногда их опускают).
func ensureWBSIDs(phases []WBSPhase, epics []WBSEpic, stories []WBSStory) {
	used := map[string]bool{}
	for _, p := range phases {
		used[p.ID] = true
	}
	for _, e := range epics {
		used[e.ID] = true
	}
	for _, s := range stories {
		used[s.ID] = true
	}
	next := func(prefix string) string {
		for n := 1; ; n++ {
			id := fmt.Sprintf("%s-%d", prefix, n)
			if !used[id] {
				used[id] = true
				return id
			}
		}
	}
	for i := range phases {
		if phases[i].ID == "" {
			phases[i].ID = next("PH")
		}
	}
	for i := range epics {
		if epics[i].ID == "" {
			epics[i].ID = next("EP")
		}
	}
	for i := range stories {
		if stories[i].ID == "" {
			stories[i].ID = next("ST")
		}
	}
}

// attachEpicsToPhases привязывает эпики с несуществующей фазой: сначала по имени
// фазы (модели часто пишут phaseId = название), иначе к первой фазе; если фаз нет
// вовсе — создаёт фазу по умолчанию. Без этого такие эпики не видны в дереве WBS.
func attachEpicsToPhases(phases []WBSPhase, epics []WBSEpic) []WBSPhase {
	if len(epics) == 0 {
		return phases
	}
	phaseIDs := make(map[string]bool, len(phases))
	phaseByName := make(map[string]string, len(phases))
	for _, p := range phases {
		phaseIDs[p.ID] = true
		phaseByName[strings.ToLower(strings.TrimSpace(p.Name))] = p.ID
	}
	for i := range epics {
		if phaseIDs[epics[i].PhaseID] {
			continue
		}
		if id, ok := phaseByName[strings.ToLower(strings.TrimSpace(epics[i].PhaseID))]; ok && epics[i].PhaseID != "" {
			epics[i].PhaseID = id
			continue
		}
		if len(phases) == 0 {
			phases = append(phases, WBSPhase{ID: "PH-1", Name: defaultWBSPhaseName, OrderIndex: 0})
			phaseIDs["PH-1"] = true
			slog.Warn("WBS validation: no phases, created default phase", "phaseID", "PH-1")
		}
		slog.Warn("WBS validation: epic references unknown phase, reassigning", "epicID", epics[i].ID, "phaseID", epics[i].PhaseID, "targetPhase", phases[0].ID)
		epics[i].PhaseID = phases[0].ID
	}
	return phases
}

// repairWBSHierarchy чинит уже сохранённую WBS при чтении: эпики без фазы и
// истории без эпика иначе не видны в редакторе (дерево строится от фаз).
// Задачи с несуществующей историей привязываются к первой истории.
func repairWBSHierarchy(phases []WBSPhase, epics []WBSEpic, stories []WBSStory, tasks []WBSTask) ([]WBSPhase, []WBSStory, []WBSTask) {
	phases = attachEpicsToPhases(phases, epics)
	if len(epics) > 0 {
		epicIDs := make(map[string]bool, len(epics))
		for _, e := range epics {
			epicIDs[e.ID] = true
		}
		for i := range stories {
			if !epicIDs[stories[i].EpicID] {
				stories[i].EpicID = epics[0].ID
			}
		}
	}
	if len(stories) > 0 {
		storyIDs := make(map[string]bool, len(stories))
		for _, s := range stories {
			storyIDs[s.ID] = true
		}
		for i := range tasks {
			if !storyIDs[tasks[i].StoryID] {
				tasks[i].StoryID = stories[0].ID
			}
		}
	}
	return phases, stories, tasks
}

// parseAITasks разбирает задачи из ответа модели с приведением типов.
func parseAITasks(raw string) []AIGeneratedTask {
	return parseArrayResponse[AIGeneratedTask](coerceWBSJSON(raw), "tasks")
}
