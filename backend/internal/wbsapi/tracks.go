package wbsapi

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"arcspace/backend/internal/mldelivery"
)

// Треки задач WBS (ADR-029): у полной разработки и у AI-разработки (вайбкодинг)
// свои наборы задач под общими фазами, эпиками и историями. Вынесено из
// internal/api (ADR-068, MR-4).

// PlanTaskPrefix — префикс id задач из «Плана работ»: перегенерация их не трогает.
const PlanTaskPrefix = "T-PLAT-"

const (
	TrackFull = "full"
	TrackAI   = "ai"
	TrackBoth = "both"
)

// normalizeTrack приводит запрос генерации к full | ai | both (пусто — full,
// как раньше генерировалась полная разработка).
func NormalizeTrack(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case TrackAI:
		return TrackAI
	case TrackBoth:
		return TrackBoth
	default:
		return TrackFull
	}
}

func IsAITask(t Task) bool { return t.Track == TrackAI }

// taskTrack — трек задачи (full | ai).
func TaskTrack(t Task) string {
	if IsAITask(t) {
		return TrackAI
	}
	return TrackFull
}

func HasAITrack(tasks []Task) bool {
	for _, t := range tasks {
		if IsAITask(t) {
			return true
		}
	}
	return false
}

// tasksOfTrack — задачи одного трека.
func TasksOfTrack(tasks []Task, track string) []Task {
	out := make([]Task, 0, len(tasks))
	for _, t := range tasks {
		if TaskTrack(t) == track {
			out = append(out, t)
		}
	}
	return out
}

// taskIDPrefix — префикс id задач трека: id уникальны в проекте для обоих треков.
func TaskIDPrefix(track string) string {
	if track == TrackAI {
		return "AIT"
	}
	return "TSK"
}

// replaceTrackTasks заменяет задачи указанных треков новыми, задачи остальных
// треков сохраняет. Возвращает итоговый список и id удалённых задач.
func ReplaceTrackTasks(existing []Task, generated map[string][]Task) ([]Task, map[string]bool) {
	removed := make(map[string]bool)
	out := make([]Task, 0, len(existing))
	for _, t := range existing {
		if _, replaced := generated[TaskTrack(t)]; replaced && !IsProtectedTask(t) {
			removed[t.ID] = true
			continue
		}
		out = append(out, t)
	}
	return AppendGenerated(out, generated), removed
}

// taskContentHash — хеш полей, которые правит человек; Генерация кладёт его в GenHash.
// Роль не входит: редактор сам дописывает roleId, и любое сохранение выглядело бы правкой.
func TaskContentHash(t Task) string {
	return mldelivery.TaskHash(t.StoryID, t.Name, t.Description, t.EstimatedHours, "", t.AcceptanceCriteria)
}

// isProtectedTask — DS-задача из документов ML Delivery, задача из «Плана работ» или задача, которую
// правили после генерации (у задач, созданных до появления GenHash, правки не видны: такие заменяются как раньше).
func IsProtectedTask(t Task) bool {
	return t.MLRef != "" || strings.HasPrefix(t.ID, PlanTaskPrefix) || (t.GenHash != "" && t.GenHash != TaskContentHash(t))
}

func TaskNumber(id string) int {
	if i := strings.LastIndex(id, "-"); i >= 0 {
		if n, err := strconv.Atoi(id[i+1:]); err == nil {
			return n
		}
	}
	return 0
}

// appendGenerated добавляет новые задачи треков к сохранённым: дубли сохранённых (та же история,
// почти те же слова названия) отбрасываются, а при наличии сохранённых задач трека id новых идут
// после максимального, чтобы не совпасть с ними.
func AppendGenerated(out []Task, generated map[string][]Task) []Task {
	tracks := make([]string, 0, len(generated))
	for tr := range generated {
		tracks = append(tracks, tr)
	}
	sort.Strings(tracks) // full, затем ai — стабильный порядок
	for _, tr := range tracks {
		var kept []Task
		maxNum := 0
		for _, t := range out {
			if TaskTrack(t) == tr {
				kept = append(kept, t)
				if n := TaskNumber(t.ID); n > maxNum {
					maxNum = n
				}
			}
		}
		next := maxNum + 1
		for _, t := range generated[tr] {
			if DuplicatesKept(t, kept) {
				continue
			}
			if len(kept) > 0 {
				t.ID = fmt.Sprintf("%s-%04d", TaskIDPrefix(tr), next)
				next++
			}
			out = append(out, t)
		}
	}
	return out
}

func DuplicatesKept(t Task, kept []Task) bool {
	for _, k := range kept {
		if k.StoryID == t.StoryID && mldelivery.SimilarTitles(k.Name, t.Name) {
			return true
		}
	}
	return false
}

// dropRisksOfTasks убирает риски уровня задачи, привязанные к удалённым
// задачам: новые задачи получают те же id, и старый риск иначе «прилип» бы
// к чужой задаче.
func DropRisksOfTasks(risks []Risk, removed map[string]bool) []Risk {
	if len(removed) == 0 {
		return risks
	}
	out := risks[:0:0]
	for _, r := range risks {
		if r.TaskID != "" && removed[r.TaskID] {
			continue
		}
		out = append(out, r)
	}
	return out
}

// tasksForTotals — задачи, по которым считаются итоги отчётов (GitLab, проверка
// консистентности): полная разработка.
func TasksForTotals(tasks []Task) []Task {
	return TasksOfTrack(tasks, TrackFull)
}

// withoutAITasksJSON — то же для сырого JSON wbsTasks (проверка консистентности).
func WithoutAITasksJSON(raw json.RawMessage) json.RawMessage {
	var tasks []map[string]any
	if err := json.Unmarshal(raw, &tasks); err != nil {
		return raw
	}
	out := tasks[:0]
	for _, t := range tasks {
		if tr, _ := t["track"].(string); tr == TrackAI {
			continue
		}
		out = append(out, t)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return raw
	}
	return b
}


