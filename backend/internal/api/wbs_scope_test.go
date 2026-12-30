package api

import "testing"

func scopeFixture() ([]WBSEpic, []WBSStory, []WBSTask) {
	return []WBSEpic{{ID: "E1"}, {ID: "E2"}},
		[]WBSStory{{ID: "S1", EpicID: "E1"}, {ID: "S2", EpicID: "E1"}, {ID: "S3", EpicID: "E2"}},
		[]WBSTask{
			{ID: "TSK-0001", StoryID: "S1"}, {ID: "TSK-0002", StoryID: "S1"},
			{ID: "TSK-0003", StoryID: "S2"}, {ID: "TSK-0004", StoryID: "S3"},
			{ID: "AIT-0001", StoryID: "S1", Track: TrackAI}, {ID: "AIT-0002", StoryID: "S3", Track: TrackAI},
		}
}

func TestTaskScopeStoryIDs(t *testing.T) {
	epics, stories, tasks := scopeFixture()
	got, err := TaskScope{Epics: []string{"E2"}, Tasks: []string{"TSK-0003"}, Stories: []string{"S1"}}.StoryIDs(epics, stories, tasks)
	if err != nil || len(got) != 3 || !got["S1"] || !got["S2"] || !got["S3"] {
		t.Fatalf("%v %v", got, err)
	}
	if got, _ := (TaskScope{Epics: []string{"E1"}}).StoryIDs(epics, stories, tasks); len(got) != 2 || got["S3"] {
		t.Errorf("epic E1 must select only its stories: %v", got)
	}
	for _, bad := range []TaskScope{{Epics: []string{"E9"}}, {Stories: []string{"S9"}}, {Tasks: []string{"TSK-9"}}} {
		if _, err := bad.StoryIDs(epics, stories, tasks); err == nil {
			t.Errorf("%+v must fail", bad)
		}
	}
	if !(TaskScope{}).Empty() || (TaskScope{Tasks: []string{"x"}}).Empty() {
		t.Error("Empty")
	}
}

func TestReplaceScopedTasks(t *testing.T) {
	_, _, tasks := scopeFixture()
	gen := map[string][]WBSTask{TrackFull: {{ID: "TSK-0001", StoryID: "S1", Name: "new1"}, {ID: "TSK-0002", StoryID: "S1", Name: "new2"}}}
	out, removed := replaceScopedTasks(tasks, gen, map[string]bool{"S1": true})

	ids := map[string]string{}
	for _, x := range out {
		ids[x.ID] = x.Name
	}
	// Задачи S2, S3 и всего AI-трека не тронуты; задачи S1 полного трека заменены с новыми id после TSK-0004.
	for _, keep := range []string{"TSK-0003", "TSK-0004", "AIT-0001", "AIT-0002"} {
		if _, ok := ids[keep]; !ok {
			t.Errorf("%s must stay", keep)
		}
	}
	if ids["TSK-0005"] != "new1" || ids["TSK-0006"] != "new2" || len(out) != 6 {
		t.Errorf("new ids: %v", ids)
	}
	if !removed["TSK-0001"] || !removed["TSK-0002"] || removed["AIT-0001"] || len(removed) != 2 {
		t.Errorf("removed: %v", removed)
	}

	// AI-трек: нумерация своя (AIT), задачи полного трека не затрагиваются.
	genAI := map[string][]WBSTask{TrackAI: {{StoryID: "S3", Name: "ai-new", Track: TrackAI}}}
	out, removed = replaceScopedTasks(tasks, genAI, map[string]bool{"S3": true})
	found := false
	for _, x := range out {
		found = found || (x.ID == "AIT-0002" && x.Name == "ai-new")
	}
	if !found || len(removed) != 1 || !removed["AIT-0002"] || len(out) != 6 {
		t.Errorf("ai track: %+v removed=%v", out, removed)
	}
}
