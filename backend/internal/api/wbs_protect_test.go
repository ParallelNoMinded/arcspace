package api

import (
	"testing"

	"arcspace/backend/internal/wbsplan"
)

func genTask(id, story, name string, hours float64) WBSTask {
	t := WBSTask{ID: id, StoryID: story, Name: name, EstimatedHours: hours}
	t.GenHash = taskContentHash(t)
	return t
}

func ids(tasks []WBSTask) []string {
	out := make([]string, len(tasks))
	for i, t := range tasks {
		out[i] = t.ID + ":" + t.Name
	}
	return out
}

func TestReplaceTrackTasksKeepsDSAndEditedTasks(t *testing.T) {
	plain := genTask("TSK-0001", "S1", "Экран ответа", 8)
	edited := genTask("TSK-0002", "S1", "Интеграция с почтой", 8)
	edited.EstimatedHours = 20 // DS поправил часы вручную после генерации
	ds := genTask("TSK-0003", "S2", "Оценочный набор вопросов", 16)
	ds.MLRef, ds.GenHash = "05 §3", ""
	ai := genTask("AIT-0001", "S1", "AI: экран ответа", 2)
	ai.Track = TrackAI
	existing := []WBSTask{plain, edited, ds, ai}

	generated := map[string][]WBSTask{TrackFull: {
		genTask("TSK-0001", "S1", "Экран ответа и истории", 9),
		genTask("TSK-0002", "S1", "Интеграция с почтой", 8), // дубль правленной задачи
		genTask("TSK-0003", "S3", "Журнал диалогов", 12),
	}}
	got, removed := replaceTrackTasks(existing, generated)

	if len(removed) != 1 || !removed["TSK-0001"] {
		t.Fatalf("only the untouched generated task may be removed: %v", removed)
	}
	want := []string{"TSK-0002:Интеграция с почтой", "TSK-0003:Оценочный набор вопросов", "AIT-0001:AI: экран ответа", "TSK-0004:Экран ответа и истории", "TSK-0005:Журнал диалогов"}
	if g := ids(got); len(g) != len(want) {
		t.Fatalf("got %v, want %v", g, want)
	} else {
		for i := range want {
			if g[i] != want[i] {
				t.Fatalf("got %v, want %v", g, want)
			}
		}
	}
	if got[0].EstimatedHours != 20 {
		t.Error("manual hours were lost")
	}
}

func TestReplaceTrackTasksWithoutProtectedKeepsGeneratorIDs(t *testing.T) {
	existing := []WBSTask{genTask("TSK-0001", "S1", "Старая", 8)}
	generated := map[string][]WBSTask{TrackFull: {genTask("TSK-0001", "S1", "Новая", 8), genTask("TSK-0002", "S1", "Ещё", 4)}}
	got, removed := replaceTrackTasks(existing, generated)
	if len(got) != 2 || got[0].ID != "TSK-0001" || got[0].Name != "Новая" || got[1].ID != "TSK-0002" || !removed["TSK-0001"] {
		t.Fatalf("%v %v", ids(got), removed)
	}
}

func TestReplaceScopedTasksKeepsProtected(t *testing.T) {
	inScope := genTask("TSK-0001", "S1", "В истории", 8)
	ds := genTask("TSK-0002", "S1", "DS-задача", 8)
	ds.MLRef = "02 §1"
	other := genTask("TSK-0003", "S2", "Другая история", 8)
	generated := map[string][]WBSTask{TrackFull: {genTask("TSK-0001", "S1", "Пересозданная", 6)}}
	got, removed := replaceScopedTasks([]WBSTask{inScope, ds, other}, generated, map[string]bool{"S1": true})
	if len(removed) != 1 || !removed["TSK-0001"] {
		t.Fatalf("removed %v", removed)
	}
	want := []string{"TSK-0002:DS-задача", "TSK-0003:Другая история", "TSK-0004:Пересозданная"}
	for i, g := range ids(got) {
		if g != want[i] {
			t.Fatalf("got %v, want %v", ids(got), want)
		}
	}
}

func TestEditedTaskDetectionIgnoresRoleAndLegacyTasks(t *testing.T) {
	task := genTask("TSK-0001", "S1", "Задача", 8)
	task.RoleID, task.RoleName = "r1", "Бэкенд" // редактор дописывает роль при любом сохранении
	if isProtectedTask(task) {
		t.Error("role normalization must not look like a manual edit")
	}
	task.Name = "Задача (уточнено)"
	if !isProtectedTask(task) {
		t.Error("renamed task must be protected")
	}
	legacy := WBSTask{ID: "TSK-0009", StoryID: "S1", Name: "Старая задача без GenHash", EstimatedHours: 5}
	if isProtectedTask(legacy) {
		t.Error("tasks without GenHash are replaced as before")
	}
}

func TestCarryServerTaskFields(t *testing.T) {
	old := genTask("TSK-0001", "S1", "Задача", 8)
	old.MLRef, old.MLHash, old.MLTwin, old.MLBasis = "04 §2", "abc", "AIT-0001", "approved"
	edited := WBSTask{ID: "TSK-0001", StoryID: "S1", Name: "Задача", EstimatedHours: 30} // клиент прислал без служебных полей
	fresh := WBSTask{ID: "TSK-0099", Name: "Новая"}
	tasks := []WBSTask{edited, fresh}
	carryServerTaskFields([]WBSTask{old}, tasks)
	if tasks[0].GenHash != old.GenHash || tasks[0].MLHash != "abc" || tasks[0].MLTwin != "AIT-0001" || tasks[0].MLRef != "04 §2" || tasks[0].MLBasis != "approved" {
		t.Fatalf("server fields lost: %+v", tasks[0])
	}
	if !isProtectedTask(tasks[0]) || tasks[1].GenHash != "" {
		t.Fatalf("carry must keep the edit visible and leave new tasks alone: %+v %+v", tasks[0], tasks[1])
	}
}

func TestRegenerationKeepsWorkPlanTasks(t *testing.T) {
	_, _, stories, tasks := addPlanTasks(nil, nil, []WBSStory{{ID: "S1", Name: "История"}}, nil, []wbsplan.Item{{Area: "Пайплайны", Work: "CI: сборка и проверки"}})
	tasks = append(tasks, genTask("TSK-0001", "S1", "Обычная", 8))

	got, removed := replaceTrackTasks(tasks, map[string][]WBSTask{TrackFull: {genTask("TSK-0001", "S1", "Новая", 6)}})
	if len(removed) != 1 || !removed["TSK-0001"] || len(got) != 2 || got[0].ID != "T-PLAT-1" || got[1].Name != "Новая" {
		t.Fatalf("plan task must survive full regeneration: %v, removed %v", ids(got), removed)
	}
	if left := withoutPlanStories(stories); len(left) != 1 || left[0].ID != "S1" {
		t.Fatalf("plan stories must not be generated: %+v", left)
	}
}
