package api

import (
	"fmt"
	"log/slog"
	"strings"

	"arcspace/backend/internal/wbsapi"
)

// Нормализация WBS из ответов реальных моделей. Модели часто отдают id и
// orderIndex числами или строками ("id": 1, "orderIndex": "1"), ссылаются на
// фазу по имени или вовсе не присылают фаз. Строгий json.Unmarshal в
// WBSPhase/WBSEpic/WBSStory в таких случаях отбрасывал весь массив, а эпики
// без существующей фазы не попадали в дерево редактора — WBS выглядела пустой.

// coerceWBSJSON и flex* вынесены в internal/wbsapi (ADR-068, MR-4); здесь — обёртки.

func coerceWBSJSON(raw string) string { return wbsapi.CoerceWBSJSON(raw) }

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
