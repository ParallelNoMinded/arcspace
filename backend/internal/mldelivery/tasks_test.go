package mldelivery

import (
	"context"
	"strings"
	"testing"
)

var testStories = []StoryRef{{ID: "S1", Epic: "Поиск", Name: "Ответы по ГОСТ"}, {ID: "S2", Epic: "Интеграции", Name: "Почта"}}

func TestParseDSTasks(t *testing.T) {
	got, err := ParseDSTasks("```json\n{\"tasks\":[{\"name\":\"Оценка качества\",\"hours\":24,\"mlRef\":\"05 §2\",\"storyId\":\"S1\"}]}\n```")
	if err != nil || len(got) != 1 || got[0].Hours != 24 || got[0].MLRef != "05 §2" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := ParseDSTasks("не json"); err == nil {
		t.Error("garbage must fail")
	}
}

func TestBuildProposal(t *testing.T) {
	cur := ExistingTask{ID: "TSK-0010", StoryID: "S1", Name: "Золотой набор", Hours: 16, Role: "ML-инженер", MLRef: "05 §3"}
	cur.MLHash = TaskHash(cur.StoryID, cur.Name, cur.Description, cur.Hours, cur.Role)
	edited := ExistingTask{ID: "TSK-0011", StoryID: "S2", Name: "Правилось руками", Hours: 8, Role: "ML-инженер", MLRef: "02 §4", MLHash: "deadbeef0000"}
	gone := ExistingTask{ID: "TSK-0012", StoryID: "S1", Name: "Устарело", Hours: 4, Role: "ML-инженер", MLRef: "06 §1"}
	p := BuildProposal([]DSTask{
		{StoryID: "S1", Name: "Guardrails", Hours: 12, MLRef: "02 §5"},                                          // add
		{ID: "TSK-0010", Name: "Золотой набор", Hours: 20, MLRef: "05 §3"},                                      // change: часы
		{ID: "TSK-0011", Name: "Правилось руками", Hours: 8, Role: "ML-инженер", MLRef: "02 §4", StoryID: "S2"}, // совпадает: без изменений
		{NewStory: "Оценка качества", Name: "Прогон оценки", Hours: 10, MLRef: "05 §1"},                         // add в новую историю
		{StoryID: "S9", Name: "Неизвестная история", Hours: 5, MLRef: "02 §1"},                                  // отброшена
		{StoryID: "S1", Name: "Без часов", MLRef: "02 §1"},                                                      // отброшена
		{StoryID: "S1", Name: "Без источника", Hours: 3},                                                        // отброшена
		{StoryID: "S1", Name: "Чужая роль", Hours: 3, MLRef: "02 §2", Role: "Космонавт"},                        // add, роль по умолчанию
	}, []ExistingTask{cur, edited, gone}, testStories)

	kinds := map[string]int{}
	for _, c := range p.Changes {
		kinds[c.Kind]++
	}
	if kinds["add"] != 3 || kinds["change"] != 1 || kinds["remove"] != 1 || len(p.Warnings) != 3 {
		t.Fatalf("kinds=%v warnings=%v", kinds, p.Warnings)
	}
	for _, c := range p.Changes {
		switch {
		case c.Kind == "change" && (c.Key != "change:TSK-0010" || c.Manual || c.Task.StoryID != "S1"):
			t.Errorf("change: %+v", c)
		case c.Kind == "remove" && (c.Key != "remove:TSK-0012" || c.Manual):
			t.Errorf("remove: %+v", c)
		case c.Kind == "add" && c.Task.Name == "Чужая роль" && c.Task.Role != DefaultDSRole:
			t.Errorf("role: %+v", c.Task)
		}
	}
	// Вручную правленная задача, пропавшая из ответа, помечена Manual.
	p = BuildProposal(nil, []ExistingTask{edited}, testStories)
	if len(p.Changes) != 1 || !p.Changes[0].Manual {
		t.Errorf("manual edit must be flagged: %+v", p.Changes)
	}
}

func TestProposeTasksRetriesOnGarbage(t *testing.T) {
	calls := 0
	llm := funcLLM(func(purpose, prompt string) (string, error) {
		calls++
		if calls == 1 {
			return "извините, не могу", nil
		}
		return `{"tasks":[{"storyId":"S1","name":"Guardrails","hours":12,"mlRef":"02 §5"}]}`, nil
	})
	docs := []Doc{{Num: "02", Title: "System Design", Markdown: "# 02\nтекст"}, {Num: "07", Title: "Security", NA: true}}
	p, err := ProposeTasks(context.Background(), llm, docs, testStories, nil, "заметка")
	if err != nil || calls != 2 || len(p.Changes) != 1 {
		t.Fatalf("calls=%d %+v %v", calls, p, err)
	}
	pr := tasksPrompt(docs, testStories, nil, "заметка")
	if !strings.Contains(pr, "=== Документ 02") || strings.Contains(pr, "Документ 07") || !strings.Contains(pr, "заметка") || !strings.Contains(pr, "S1 [Поиск]") {
		t.Errorf("prompt: %.300s", pr)
	}
}
