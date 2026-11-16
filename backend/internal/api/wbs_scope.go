package api

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Точечная перегенерация задач WBS: пересоздаются задачи только выбранных эпиков, историй и
// задач, остальные не трогаются. Единица перегенерации — история: выбранная задача означает
// «пересоздать задачи её истории» (модель генерирует набор задач истории целиком, и вернуть
// взамен одну задачу нельзя).

// TaskScope — что пересоздать. Пусто — всё, как раньше.
type TaskScope struct {
	Epics   []string `json:"epics,omitempty"`
	Stories []string `json:"stories,omitempty"`
	Tasks   []string `json:"tasks,omitempty"`
}

func (s TaskScope) Empty() bool { return len(s.Epics)+len(s.Stories)+len(s.Tasks) == 0 }

// storyIDs превращает выбор в набор историй. Неизвестный id — ошибка: молча пропустить
// значит пересоздать не то, что просил пользователь.
func (s TaskScope) storyIDs(epics []WBSEpic, stories []WBSStory, tasks []WBSTask) (map[string]bool, error) {
	epicSet, storySet, taskStory := map[string]bool{}, map[string]bool{}, map[string]string{}
	for _, e := range epics {
		epicSet[e.ID] = true
	}
	for _, st := range stories {
		storySet[st.ID] = true
	}
	for _, t := range tasks {
		taskStory[t.ID] = t.StoryID
	}
	out := map[string]bool{}
	for _, id := range s.Epics {
		if !epicSet[id] {
			return nil, fmt.Errorf("unknown epic %q", id)
		}
		for _, st := range stories {
			if st.EpicID == id {
				out[st.ID] = true
			}
		}
	}
	for _, id := range s.Stories {
		if !storySet[id] {
			return nil, fmt.Errorf("unknown story %q", id)
		}
		out[id] = true
	}
	for _, id := range s.Tasks {
		sid, ok := taskStory[id]
		if !ok || !storySet[sid] {
			return nil, fmt.Errorf("unknown task %q", id)
		}
		out[sid] = true
	}
	return out, nil
}

// replaceScopedTasks заменяет задачи указанных историй в указанных треках. Остальные задачи
// остаются с прежними id; новые получают id после наибольшего занятого номера трека.
// Возвращает итог и id удалённых задач.
func replaceScopedTasks(existing []WBSTask, generated map[string][]WBSTask, storyIDs map[string]bool) ([]WBSTask, map[string]bool) {
	removed := map[string]bool{}
	out := make([]WBSTask, 0, len(existing))
	maxNum := map[string]int{}
	for _, t := range existing {
		tr := taskTrack(t)
		if _, regen := generated[tr]; regen && storyIDs[t.StoryID] {
			removed[t.ID] = true
			continue
		}
		out = append(out, t)
		if i := strings.LastIndex(t.ID, "-"); i >= 0 {
			if n, err := strconv.Atoi(t.ID[i+1:]); err == nil && n > maxNum[tr] {
				maxNum[tr] = n
			}
		}
	}
	tracks := make([]string, 0, len(generated))
	for tr := range generated {
		tracks = append(tracks, tr)
	}
	sort.Strings(tracks)
	for _, tr := range tracks {
		next := maxNum[tr] + 1
		for _, t := range generated[tr] {
			t.ID = fmt.Sprintf("%s-%04d", taskIDPrefix(tr), next)
			next++
			out = append(out, t)
		}
	}
	return out, removed
}
