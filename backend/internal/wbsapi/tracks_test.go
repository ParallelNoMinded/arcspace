package wbsapi

import (
	"encoding/json"
	"testing"
)

func TestNormalizeTrack(t *testing.T) {
	cases := map[string]string{
		"ai":    TrackAI,
		"AI":    TrackAI,
		" both ": TrackBoth,
		"full":  TrackFull,
		"":      TrackFull,
		"что-то": TrackFull,
	}
	for in, want := range cases {
		if got := NormalizeTrack(in); got != want {
			t.Errorf("NormalizeTrack(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsAITaskAndTaskTrack(t *testing.T) {
	ai := Task{Track: TrackAI}
	full := Task{}
	if !IsAITask(ai) {
		t.Error("IsAITask(ai) = false, want true")
	}
	if IsAITask(full) {
		t.Error("IsAITask(full) = true, want false")
	}
	if TaskTrack(ai) != TrackAI {
		t.Errorf("TaskTrack(ai) = %q, want ai", TaskTrack(ai))
	}
	if TaskTrack(full) != TrackFull {
		t.Errorf("TaskTrack(full) = %q, want full", TaskTrack(full))
	}
}

func TestHasAITrack(t *testing.T) {
	if HasAITrack([]Task{{}, {}}) {
		t.Error("HasAITrack(full only) = true, want false")
	}
	if !HasAITrack([]Task{{}, {Track: TrackAI}}) {
		t.Error("HasAITrack(with ai) = false, want true")
	}
}

func TestTasksOfTrack(t *testing.T) {
	tasks := []Task{{ID: "t1"}, {ID: "t2", Track: TrackAI}, {ID: "t3"}}
	full := TasksOfTrack(tasks, TrackFull)
	if len(full) != 2 {
		t.Errorf("full = %d, want 2", len(full))
	}
	ai := TasksOfTrack(tasks, TrackAI)
	if len(ai) != 1 || ai[0].ID != "t2" {
		t.Errorf("ai = %+v, want t2", ai)
	}
}

func TestTaskIDPrefix(t *testing.T) {
	if got := TaskIDPrefix(TrackAI); got != "AIT" {
		t.Errorf("TaskIDPrefix(ai) = %q, want AIT", got)
	}
	if got := TaskIDPrefix(TrackFull); got != "TSK" {
		t.Errorf("TaskIDPrefix(full) = %q, want TSK", got)
	}
}

func TestTaskNumber(t *testing.T) {
	cases := map[string]int{
		"TSK-0001": 1,
		"AIT-0042": 42,
		"без-номера-abc": 0,
		"":               0,
	}
	for in, want := range cases {
		if got := TaskNumber(in); got != want {
			t.Errorf("TaskNumber(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestIsProtectedTask(t *testing.T) {
	// DS-задача защищена.
	if !IsProtectedTask(Task{MLRef: "doc#1"}) {
		t.Error("DS task must be protected")
	}
	// Задача из «Плана работ» защищена.
	if !IsProtectedTask(Task{ID: PlanTaskPrefix + "1"}) {
		t.Error("plan task must be protected")
	}
	// Обычная задача без GenHash — не защищена.
	if IsProtectedTask(Task{ID: "TSK-0001", Name: "Обычная"}) {
		t.Error("plain task must not be protected")
	}
	// Задача с GenHash, совпадающим с текущим хешем — не защищена.
	task := Task{ID: "TSK-0002", StoryID: "s1", Name: "Задача", EstimatedHours: 8}
	task.GenHash = TaskContentHash(task)
	if IsProtectedTask(task) {
		t.Error("task with matching GenHash must not be protected")
	}
	// Задача с GenHash, не совпадающим — защищена (правили вручную).
	task.Name = "Изменённая"
	if !IsProtectedTask(task) {
		t.Error("manually edited task must be protected")
	}
}

func TestReplaceTrackTasks(t *testing.T) {
	existing := []Task{
		{ID: "TSK-0001", StoryID: "s1", Name: "Полная 1"},
		{ID: "AIT-0001", StoryID: "s1", Name: "AI 1", Track: TrackAI},
	}
	generated := map[string][]Task{
		TrackAI: {{ID: "new", StoryID: "s1", Name: "AI новая"}},
	}
	out, removed := ReplaceTrackTasks(existing, generated)
	if !removed["AIT-0001"] {
		t.Errorf("removed = %v, want AIT-0001", removed)
	}
	if removed["TSK-0001"] {
		t.Errorf("TSK-0001 must not be removed (другой трек)")
	}
	if len(out) != 2 {
		t.Errorf("out = %d, want 2", len(out))
	}
}

func TestAppendGenerated(t *testing.T) {
	out := []Task{{ID: "TSK-0001", StoryID: "s1", Name: "Существующая задача"}}
	generated := map[string][]Task{
		TrackFull: {
			{ID: "g1", StoryID: "s1", Name: "Существующая задача"}, // дубль
			{ID: "g2", StoryID: "s1", Name: "Совсем другая работа"},
		},
	}
	res := AppendGenerated(out, generated)
	// Дубль отброшен, новая добавлена с id после максимального.
	if len(res) != 2 {
		t.Fatalf("res = %d, want 2: %+v", len(res), res)
	}
	if res[1].ID != "TSK-0002" {
		t.Errorf("new task id = %q, want TSK-0002", res[1].ID)
	}
}

func TestDuplicatesKept(t *testing.T) {
	kept := []Task{{StoryID: "s1", Name: "Настроить CI/CD пайплайн"}}
	if !DuplicatesKept(Task{StoryID: "s1", Name: "Настроить CI/CD пайплайн"}, kept) {
		t.Error("same story and title must be duplicate")
	}
	if DuplicatesKept(Task{StoryID: "s2", Name: "Настроить CI/CD пайплайн"}, kept) {
		t.Error("different story must not be duplicate")
	}
}

func TestDropRisksOfTasks(t *testing.T) {
	risks := []Risk{
		{ID: "r1", TaskID: "TSK-0001"},
		{ID: "r2", TaskID: "TSK-0002"},
		{ID: "r3"}, // риск уровня эпика — не трогаем
	}
	out := DropRisksOfTasks(risks, map[string]bool{"TSK-0001": true})
	if len(out) != 2 {
		t.Fatalf("out = %d, want 2", len(out))
	}
	for _, r := range out {
		if r.ID == "r1" {
			t.Error("r1 must be dropped")
		}
	}
	// Пустой removed — возвращаются все.
	if got := DropRisksOfTasks(risks, nil); len(got) != 3 {
		t.Errorf("DropRisksOfTasks(nil) = %d, want 3", len(got))
	}
}

func TestTasksForTotals(t *testing.T) {
	tasks := []Task{{ID: "t1"}, {ID: "t2", Track: TrackAI}}
	out := TasksForTotals(tasks)
	if len(out) != 1 || out[0].ID != "t1" {
		t.Errorf("TasksForTotals = %+v, want only t1", out)
	}
}

func TestWithoutAITasksJSON(t *testing.T) {
	raw := json.RawMessage(`[{"id":"t1"},{"id":"t2","track":"ai"}]`)
	out := WithoutAITasksJSON(raw)
	var tasks []map[string]any
	if err := json.Unmarshal(out, &tasks); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(tasks) != 1 || tasks[0]["id"] != "t1" {
		t.Errorf("tasks = %+v, want only t1", tasks)
	}
	// Невалидный JSON возвращается как есть.
	bad := json.RawMessage(`не json`)
	if got := WithoutAITasksJSON(bad); string(got) != string(bad) {
		t.Errorf("WithoutAITasksJSON(invalid) = %s, want unchanged", got)
	}
}
