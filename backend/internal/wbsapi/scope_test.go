package wbsapi

import "testing"

func TestTaskScopeEmpty(t *testing.T) {
	if !(TaskScope{}).Empty() {
		t.Error("empty scope must be Empty")
	}
	if (TaskScope{Epics: []string{"e1"}}).Empty() {
		t.Error("scope with epics must not be Empty")
	}
	if (TaskScope{Stories: []string{"s1"}}).Empty() {
		t.Error("scope with stories must not be Empty")
	}
	if (TaskScope{Tasks: []string{"t1"}}).Empty() {
		t.Error("scope with tasks must not be Empty")
	}
}

func TestStoryIDs(t *testing.T) {
	epics := []Epic{{ID: "e1"}, {ID: "e2"}}
	stories := []Story{{ID: "s1", EpicID: "e1"}, {ID: "s2", EpicID: "e2"}}
	tasks := []Task{{ID: "t1", StoryID: "s1"}, {ID: "t2", StoryID: "s2"}}

	// По эпику — все его истории.
	ids, err := (TaskScope{Epics: []string{"e1"}}).StoryIDs(epics, stories, tasks)
	if err != nil {
		t.Fatalf("StoryIDs: %v", err)
	}
	if !ids["s1"] || ids["s2"] {
		t.Errorf("ids = %v, want only s1", ids)
	}

	// По истории.
	ids, err = (TaskScope{Stories: []string{"s2"}}).StoryIDs(epics, stories, tasks)
	if err != nil {
		t.Fatalf("StoryIDs: %v", err)
	}
	if !ids["s2"] {
		t.Errorf("ids = %v, want s2", ids)
	}

	// По задаче — история задачи.
	ids, err = (TaskScope{Tasks: []string{"t1"}}).StoryIDs(epics, stories, tasks)
	if err != nil {
		t.Fatalf("StoryIDs: %v", err)
	}
	if !ids["s1"] {
		t.Errorf("ids = %v, want s1", ids)
	}

	// Неизвестный id — ошибка.
	if _, err := (TaskScope{Epics: []string{"нет"}}).StoryIDs(epics, stories, tasks); err == nil {
		t.Error("unknown epic must return an error")
	}
	if _, err := (TaskScope{Stories: []string{"нет"}}).StoryIDs(epics, stories, tasks); err == nil {
		t.Error("unknown story must return an error")
	}
	if _, err := (TaskScope{Tasks: []string{"нет"}}).StoryIDs(epics, stories, tasks); err == nil {
		t.Error("unknown task must return an error")
	}
}

func TestReplaceScopedTasks(t *testing.T) {
	existing := []Task{
		{ID: "TSK-0001", StoryID: "s1", Name: "Старая 1"},
		{ID: "TSK-0002", StoryID: "s2", Name: "Старая 2"},
	}
	generated := map[string][]Task{
		TrackFull: {{ID: "new", StoryID: "s1", Name: "Новая 1"}},
	}
	storyIDs := map[string]bool{"s1": true}

	out, removed := ReplaceScopedTasks(existing, generated, storyIDs)
	if !removed["TSK-0001"] {
		t.Errorf("removed = %v, want TSK-0001", removed)
	}
	if removed["TSK-0002"] {
		t.Errorf("TSK-0002 must not be removed (другая история)")
	}
	// Осталась старая задача s2 и добавилась новая.
	if len(out) != 2 {
		t.Fatalf("out = %d, want 2", len(out))
	}
}

// Защищённые задачи (DS, план, правленые) не удаляются.
func TestReplaceScopedTasksProtected(t *testing.T) {
	existing := []Task{
		{ID: "TSK-0001", StoryID: "s1", Name: "DS-задача", MLRef: "doc#1"},
	}
	generated := map[string][]Task{TrackFull: {{ID: "new", StoryID: "s1", Name: "Новая"}}}
	out, removed := ReplaceScopedTasks(existing, generated, map[string]bool{"s1": true})
	if len(removed) != 0 {
		t.Errorf("removed = %v, want none (DS-задача защищена)", removed)
	}
	if len(out) != 2 {
		t.Errorf("out = %d, want 2", len(out))
	}
}
