package api

import "testing"

// visibleEpics — сколько эпиков попадёт в дерево редактора (оно строится от фаз).
func visibleEpics(phases []WBSPhase, epics []WBSEpic) int {
	ids := map[string]bool{}
	for _, p := range phases {
		ids[p.ID] = true
	}
	n := 0
	for _, e := range epics {
		if ids[e.PhaseID] {
			n++
		}
	}
	return n
}

func TestParseWBSStructureRealisticModelOutputs(t *testing.T) {
	cases := map[string]string{
		"orderIndex строкой": `{"phases":[{"id":"PH-1","name":"Ф","orderIndex":"1"}],"epics":[{"id":"EP-1","phaseId":"PH-1","name":"Э","orderIndex":"0"}],"stories":[{"id":"ST-1","epicId":"EP-1","name":"И","orderIndex":0}]}`,
		"числовые id":        `{"phases":[{"id":1,"name":"Ф","orderIndex":0}],"epics":[{"id":2,"phaseId":1,"name":"Э","orderIndex":0}],"stories":[{"id":3,"epicId":2,"name":"И","orderIndex":0}]}`,
		"без фаз":            `{"phases":[],"epics":[{"id":"EP-1","phaseId":"PH-1","name":"Э","orderIndex":0}],"stories":[{"id":"ST-1","epicId":"EP-1","name":"И","orderIndex":0}]}`,
		"фаза по имени":      `{"phases":[{"id":"PH-1","name":"Аналитика","orderIndex":0}],"epics":[{"id":"EP-1","phaseId":"Аналитика","name":"Э","orderIndex":0}],"stories":[{"id":"ST-1","epicId":"EP-1","name":"И","orderIndex":0}]}`,
		"без id":             `{"phases":[{"name":"Ф"}],"epics":[{"phaseId":"","name":"Э"}],"stories":[{"epicId":"","name":"И"}]}`,
		"в блоке json":       "```json\n{\"phases\":[{\"id\":\"PH-1\",\"name\":\"Ф\",\"orderIndex\":0}],\"epics\":[{\"id\":\"EP-1\",\"phaseId\":\"PH-1\",\"name\":\"Э\",\"orderIndex\":0}],\"stories\":[{\"id\":\"ST-1\",\"epicId\":\"EP-1\",\"name\":\"И\",\"orderIndex\":0}]}\n```",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			phases, epics, stories := parseWBSStructure(raw)
			if len(phases) == 0 || len(epics) != 1 || len(stories) != 1 {
				t.Fatalf("phases=%d epics=%d stories=%d", len(phases), len(epics), len(stories))
			}
			if visibleEpics(phases, epics) != 1 {
				t.Fatalf("эпик не привязан к фазе: phases=%+v epics=%+v", phases, epics)
			}
			if stories[0].EpicID != epics[0].ID || stories[0].ID == "" || epics[0].ID == "" {
				t.Fatalf("битые ссылки: epics=%+v stories=%+v", epics, stories)
			}
		})
	}
}

func TestParseWBSStructureKeepsOrderIndex(t *testing.T) {
	phases, _, _ := parseWBSStructure(`{"phases":[{"id":"A","name":"a","orderIndex":"2"},{"id":"B","name":"b","orderIndex":1.0}],"epics":[{"id":"E","phaseId":"A","name":"e"}],"stories":[{"id":"S","epicId":"E","name":"s"}]}`)
	if len(phases) != 2 || phases[0].OrderIndex != 2 || phases[1].OrderIndex != 1 {
		t.Fatalf("orderIndex not coerced: %+v", phases)
	}
}

func TestRepairWBSHierarchyMakesOrphansVisible(t *testing.T) {
	phases := []WBSPhase{{ID: "PH-1", Name: "Ф"}}
	epics := []WBSEpic{{ID: "EP-1", PhaseID: "missing", Name: "Э"}}
	stories := []WBSStory{{ID: "ST-1", EpicID: "gone", Name: "И"}}
	tasks := []WBSTask{{ID: "T-1", StoryID: "nope", Name: "З"}}
	phases, stories, tasks = repairWBSHierarchy(phases, epics, stories, tasks)
	if epics[0].PhaseID != "PH-1" || stories[0].EpicID != "EP-1" || tasks[0].StoryID != "ST-1" {
		t.Fatalf("not repaired: epics=%+v stories=%+v tasks=%+v", epics, stories, tasks)
	}
	// Эпики без фаз вовсе → создаётся фаза по умолчанию.
	ph, _, _ := repairWBSHierarchy(nil, []WBSEpic{{ID: "EP-1", Name: "Э"}}, nil, nil)
	if len(ph) != 1 || ph[0].Name != defaultWBSPhaseName {
		t.Fatalf("default phase not created: %+v", ph)
	}
	// Пустая WBS не обрастает фазами.
	if ph, _, _ := repairWBSHierarchy(nil, nil, nil, nil); len(ph) != 0 {
		t.Fatalf("empty WBS got phases: %+v", ph)
	}
}

func TestParseAITasksLenient(t *testing.T) {
	raw := `{"tasks":[{"name":"API","storyId":7,"estimatedHours":"6","roleName":"Бэкенд-разработчик","acceptanceCriteria":["отвечает 200","валидирует ввод"],"orderIndex":"1"},{"name":"UI","storyId":"ST-1","estimatedHours":"4,5 ч"}]}`
	tasks := parseAITasks(raw)
	if len(tasks) != 2 {
		t.Fatalf("tasks dropped: %d", len(tasks))
	}
	if tasks[0].StoryID != "7" || tasks[0].EstimatedHours != 6 || tasks[0].OrderIndex != 1 || tasks[0].AcceptanceCriteria != "отвечает 200\nвалидирует ввод" {
		t.Errorf("task 0 not coerced: %+v", tasks[0])
	}
	if tasks[1].EstimatedHours != 4.5 {
		t.Errorf("task 1 hours: %v", tasks[1].EstimatedHours)
	}
}
