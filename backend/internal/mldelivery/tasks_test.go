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
	edited := ExistingTask{ID: "TSK-0011", StoryID: "S2", Name: "Правилось руками", Description: "описание", Hours: 8, Role: "ML-инженер", MLRef: "02 §4", MLHash: "deadbeef0000"}
	gone := ExistingTask{ID: "TSK-0012", StoryID: "S1", Name: "Устарело", Hours: 4, Role: "ML-инженер", MLRef: "06 §1"}
	p := BuildProposal([]DSTask{
		{StoryID: "S1", Name: "Guardrails", Description: "описание", Hours: 12, MLRef: "02 §5"},                                          // add
		{ID: "TSK-0010", Name: "Золотой набор", Description: "описание", Hours: 20, MLRef: "05 §3"},                                      // change: часы
		{ID: "TSK-0011", Name: "Правилось руками", Description: "описание", Hours: 8, Role: "ML-инженер", MLRef: "02 §4", StoryID: "S2"}, // совпадает: без изменений
		{NewStory: "Оценка качества", Name: "Прогон оценки", Description: "описание", Hours: 10, MLRef: "05 §1"},                         // add в новую историю
		{StoryID: "S9", Name: "Неизвестная история", Description: "описание", Hours: 5, MLRef: "02 §1"},                                  // отброшена
		{StoryID: "S1", Name: "Без часов", Description: "описание", MLRef: "02 §1"},                                                      // отброшена
		{StoryID: "S1", Name: "Без источника", Description: "описание", Hours: 3},                                                        // отброшена
		{StoryID: "S1", Name: "Чужая роль", Description: "описание", Hours: 3, MLRef: "02 §2", Role: "Космонавт"},                        // add, роль по умолчанию
	}, []ExistingTask{cur, edited, gone}, nil, testStories)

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
	p = BuildProposal(nil, []ExistingTask{edited}, nil, testStories)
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
		return `{"tasks":[{"storyId":"S1","name":"Guardrails","description":"фильтры","hours":12,"mlRef":"02 §5"}]}`, nil
	})
	docs := []Doc{{Num: "02", Title: "System Design", Markdown: "# 02\nтекст"}, {Num: "07", Title: "Security", NA: true}}
	p, err := ProposeTasks(context.Background(), llm, docs, testStories, nil, nil, "заметка")
	if err != nil || calls != 2 || len(p.Changes) != 1 {
		t.Fatalf("calls=%d %+v %v", calls, p, err)
	}
	pr := tasksPrompt(docs, testStories, nil, nil, "заметка")
	if !strings.Contains(pr, "=== Документ 02") || strings.Contains(pr, "Документ 07") || !strings.Contains(pr, "заметка") || !strings.Contains(pr, "S1 [Поиск]") {
		t.Errorf("prompt: %.300s", pr)
	}
}

func TestBuildProposalDuplicatesAndDescription(t *testing.T) {
	others := []ExistingTask{{ID: "TSK-0001", StoryID: "S1", Name: "Настройка Managed RAG на cloud.ru"}, {ID: "TSK-0002", StoryID: "S2", Name: "API ответов ассистента"}}
	existing := []ExistingTask{{ID: "TSK-0020", StoryID: "S1", Name: "Золотой набор вопросов", Hours: 10, Role: "ML-инженер", MLRef: "05 §3"}}
	p := BuildProposal([]DSTask{
		{StoryID: "S1", Name: "Настройка Managed RAG и индекса", Description: "d", Hours: 8, MLRef: "02"},  // дубль «Настройка Managed RAG на cloud.ru»
		{StoryID: "S1", Name: "Золотой набор вопросов и ответов", Description: "d", Hours: 8, MLRef: "05"}, // дубль DS-задачи, не обновление: без id
		{StoryID: "S1", Name: "Guardrails для ответа", Description: "d", Hours: 6, MLRef: "02"},            // новая
		{StoryID: "S1", Name: "Guardrails для ответов", Description: "d", Hours: 6, MLRef: "02"},           // дубль новой выше
		{StoryID: "S1", Name: "Без описания", Hours: 6, MLRef: "02"},                                       // отброшена
		{StoryID: "S2", Name: "Контракт почты", Description: "d", Hours: 5, MLRef: "04"},                   // новая, непохожая
	}, existing, others, testStories)
	adds := 0
	for _, c := range p.Changes {
		if c.Kind == "add" {
			adds++
		}
	}
	if adds != 2 || len(p.Skipped) != 3 || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "нет описания") {
		t.Fatalf("adds=%d skipped=%+v warnings=%v", adds, p.Skipped, p.Warnings)
	}
	if p.Skipped[0].DuplicateOf != "Настройка Managed RAG на cloud.ru" {
		t.Errorf("skipped: %+v", p.Skipped)
	}
	if !SimilarTitles("Настройка Managed RAG на cloud.ru", "Настройка Managed RAG и индекса") || !SimilarTitles("Guardrails для ответа", "Guardrails для ответов") {
		t.Error("near-identical titles must be similar")
	}
	for _, c := range [][2]string{{"Промпт ответа на вопрос по ГОСТ", "Контракт обмена через почту"}, {"Хранение секретов", "Хранение документов"}} {
		if SimilarTitles(c[0], c[1]) {
			t.Errorf("must differ: %v", c)
		}
	}
}

func TestMLRefNormalizedAndValidated(t *testing.T) {
	if got := normalizeMLRef(" 0 6 §4 "); got != "06 §4" {
		t.Errorf("normalize: %q", got)
	}
	if got := normalizeMLRef("05 §2"); got != "05 §2" {
		t.Errorf("must not touch a valid ref: %q", got)
	}
	mk := func(name, ref string) DSTask {
		return DSTask{Name: name, Description: "д", Hours: 8, MLRef: ref, StoryID: "S1"}
	}
	p := BuildProposal([]DSTask{mk("Починенная ссылка", "0 6 §4"), mk("Нет такого документа", "09 §1"), mk("Выдуманная ссылка", "раздел 3"), mk("Без раздела", "02")},
		nil, nil, []StoryRef{{ID: "S1", Name: "История"}})
	if len(p.Changes) != 2 || p.Changes[0].Task.MLRef != "06 §4" || len(p.Warnings) != 2 {
		t.Errorf("changes=%+v warnings=%v", p.Changes, p.Warnings)
	}
}

func TestSimilarTitlesIgnoreGenericWorkWords(t *testing.T) {
	for _, c := range [][2]string{
		{"Эталонный набор вопросов и ответов", "Создание эталонного набора"},
		{"Проверка точности таблиц ГОСТ", "Оценка точности таблиц ГОСТ"},
	} {
		if !SimilarTitles(c[0], c[1]) {
			t.Errorf("must be similar: %v", c)
		}
	}
	for _, c := range [][2]string{
		{"Настройка Managed RAG", "Настройка индекса корпуса"},
		{"Создание эталонного набора", "Создание промпта ответа"},
		{"Оценка качества классификации", "Оценка стоимости запросов"},
	} {
		if SimilarTitles(c[0], c[1]) {
			t.Errorf("must differ: %v", c)
		}
	}
}

func TestBuildProposalRemovesDuplicatesAlreadyInWBS(t *testing.T) {
	mk := func(id, name string) ExistingTask {
		e := ExistingTask{ID: id, StoryID: "S1", Name: name, Description: "д", Hours: 10, Role: "ML-инженер", MLRef: "05 §3"}
		e.MLHash = TaskHash(e.StoryID, e.Name, e.Description, e.Hours, e.Role)
		return e
	}
	older, dup := mk("TSK-0010", "Эталонный набор вопросов и ответов"), mk("TSK-0011", "Создание эталонного набора")
	edited := mk("TSK-0012", "Создание эталонного набора для регресса")
	edited.Hours = 99 // правили вручную: не трогаем
	other := ExistingTask{ID: "TSK-0001", StoryID: "S1", Name: "Хранение секретов"}
	secret := mk("TSK-0013", "Хранение секретов")

	// Модель вернула обе задачи как обновления: дубль всё равно убирается, оставшаяся не меняется.
	proposed := []DSTask{
		{ID: older.ID, StoryID: "S1", Name: older.Name, Description: "д", Hours: 10, Role: "ML-инженер", MLRef: "05 §3"},
		{ID: dup.ID, StoryID: "S1", Name: dup.Name, Description: "д", Hours: 10, Role: "ML-инженер", MLRef: "05 §3"},
		{ID: edited.ID, StoryID: "S1", Name: edited.Name, Description: "д", Hours: 10, Role: "ML-инженер", MLRef: "05 §3"},
	}
	p := BuildProposal(proposed, []ExistingTask{older, dup, edited, secret}, []ExistingTask{other}, testStories)
	rm := map[string]Change{}
	for _, c := range p.Changes {
		rm[c.Key] = c
	}
	if c, ok := rm["remove:TSK-0011"]; !ok || !c.Duplicate || c.Manual {
		t.Errorf("newer duplicate must be removed automatically: %+v", p.Changes)
	}
	if c, ok := rm["remove:TSK-0013"]; !ok || !c.Duplicate { // дубль прочей задачи WBS
		t.Errorf("duplicate of a base task must be removed: %+v", p.Changes)
	}
	for _, k := range []string{"remove:TSK-0010", "remove:TSK-0012"} {
		if c, ok := rm[k]; ok && c.Duplicate {
			t.Errorf("%s must stay: %+v", k, c)
		}
	}
	if len(p.Removed) != 2 || p.Removed[0].DuplicateOf != "Эталонный набор вопросов и ответов" {
		t.Errorf("removed list: %+v", p.Removed)
	}
}
