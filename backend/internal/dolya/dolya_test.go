package dolya

import (
	"strings"
	"testing"
)

func TestSystemPrompt(t *testing.T) {
	for _, want := range []string{"STEP 1", "STEP 2", "phases", "epics", "stories", "Respond ONLY with a valid JSON object"} {
		if !strings.Contains(SystemPrompt, want) {
			t.Errorf("system prompt lacks %q", want)
		}
	}
}

func TestUserPrompt(t *testing.T) {
	got := UserPrompt("PRD текст")
	if !strings.Contains(got, "PRD текст") {
		t.Errorf("user prompt lacks PRD: %s", got)
	}
	if !strings.Contains(got, "Analyze this PRD") {
		t.Errorf("user prompt lacks instruction: %s", got)
	}
}

// Длинный PRD обрезается до MaxChars.
func TestUserPromptTruncates(t *testing.T) {
	long := strings.Repeat("я", MaxChars+1000)
	got := UserPrompt(long)
	// Длина PRD в промпте не больше MaxChars.
	if strings.Count(got, "я") > MaxChars {
		t.Errorf("PRD not truncated: %d runes", strings.Count(got, "я"))
	}
}

func TestFlexTextUnmarshal(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`"строка"`, "строка"},
		{`"  с пробелами  "`, "с пробелами"},
		{`["a","b"]`, "a\nb"},
		{`["a",null,"b"]`, "a\nb"},
		{`42`, "42"},
		{`null`, ""},
	}
	for _, c := range cases {
		var f FlexText
		if err := f.UnmarshalJSON([]byte(c.in)); err != nil {
			t.Errorf("UnmarshalJSON(%s): %v", c.in, err)
			continue
		}
		if string(f) != c.want {
			t.Errorf("UnmarshalJSON(%s) = %q, want %q", c.in, string(f), c.want)
		}
	}
}

func TestParseScope(t *testing.T) {
	raw := `{"mode":"extracted","projectTitle":"Проект","phases":[{"name":"Фаза 1","epics":[{"name":"Эпик 1","stories":[{"name":"История 1"}]}]}]}`
	s, err := ParseScope(raw)
	if err != nil {
		t.Fatalf("ParseScope: %v", err)
	}
	if s.Mode != "extracted" {
		t.Errorf("mode = %q, want extracted", s.Mode)
	}
	if len(s.Phases) != 1 || len(s.Phases[0].Epics) != 1 || len(s.Phases[0].Epics[0].Stories) != 1 {
		t.Errorf("structure unexpected: %+v", s)
	}
}

// mode != extracted считается generated.
func TestParseScopeModeGenerated(t *testing.T) {
	raw := `{"mode":"что-то","phases":[]}`
	s, err := ParseScope(raw)
	if err != nil {
		t.Fatalf("ParseScope: %v", err)
	}
	if s.Mode != "generated" {
		t.Errorf("mode = %q, want generated", s.Mode)
	}
}

// Без массива phases — ошибка.
func TestParseScopeNoPhases(t *testing.T) {
	if _, err := ParseScope(`{"mode":"extracted"}`); err == nil {
		t.Error("missing phases must fail")
	}
	if _, err := ParseScope(`{"phases":"не массив"}`); err == nil {
		t.Error("phases not array must fail")
	}
	if _, err := ParseScope(`не json`); err == nil {
		t.Error("invalid json must fail")
	}
}

// Обёртка ```json снимается.
func TestParseScopeWithFence(t *testing.T) {
	raw := "```json\n{\"mode\":\"extracted\",\"phases\":[]}\n```"
	if _, err := ParseScope(raw); err != nil {
		t.Errorf("fenced json must parse: %v", err)
	}
}

func TestFlattenScope(t *testing.T) {
	s := Scope{
		Phases: []Phase{
			{Name: "Фаза 1", Epics: []Epic{
				{Name: "Эпик 1", Stories: []Story{{Name: "История 1"}, {Name: "История 2"}}},
				{Name: "Эпик 2", Stories: []Story{{Name: "История 3"}}},
			}},
			{Name: "Фаза 2", Epics: []Epic{
				{Name: "Эпик 3", Stories: []Story{{Name: "История 4"}}},
			}},
		},
	}
	phases, epics, stories := FlattenScope(s)
	if len(phases) != 2 {
		t.Errorf("phases = %d, want 2", len(phases))
	}
	if len(epics) != 3 {
		t.Errorf("epics = %d, want 3", len(epics))
	}
	if len(stories) != 4 {
		t.Errorf("stories = %d, want 4", len(stories))
	}
	// id последовательные.
	if phases[0].ID != "PHASE-001" || phases[1].ID != "PHASE-002" {
		t.Errorf("phase ids = %q, %q", phases[0].ID, phases[1].ID)
	}
	if epics[0].ID != "EPIC-001" || epics[2].ID != "EPIC-003" {
		t.Errorf("epic ids = %q, %q", epics[0].ID, epics[2].ID)
	}
	if stories[0].ID != "US-001" || stories[3].ID != "US-004" {
		t.Errorf("story ids = %q, %q", stories[0].ID, stories[3].ID)
	}
	// Связи: эпик → фаза, история → эпик.
	if epics[0].PhaseID != "PHASE-001" || epics[2].PhaseID != "PHASE-002" {
		t.Errorf("epic phase links unexpected: %q, %q", epics[0].PhaseID, epics[2].PhaseID)
	}
	if stories[0].EpicID != "EPIC-001" || stories[3].EpicID != "EPIC-003" {
		t.Errorf("story epic links unexpected: %q, %q", stories[0].EpicID, stories[3].EpicID)
	}
	// orderIndex — индекс внутри родителя.
	if phases[1].OrderIndex != 1 {
		t.Errorf("phase orderIndex = %d, want 1", phases[1].OrderIndex)
	}
	if epics[1].OrderIndex != 1 {
		t.Errorf("epic orderIndex = %d, want 1", epics[1].OrderIndex)
	}
	if stories[1].OrderIndex != 1 {
		t.Errorf("story orderIndex = %d, want 1", stories[1].OrderIndex)
	}
}

// Пустая структура — пустые срезы, без паники.
func TestFlattenScopeEmpty(t *testing.T) {
	phases, epics, stories := FlattenScope(Scope{})
	if len(phases) != 0 || len(epics) != 0 || len(stories) != 0 {
		t.Errorf("empty scope must give empty slices: %d/%d/%d", len(phases), len(epics), len(stories))
	}
}

// Поля истории переносятся.
func TestFlattenScopeFields(t *testing.T) {
	s := Scope{Phases: []Phase{{Name: "Ф", Epics: []Epic{{Name: "Э", BusinessValue: "Ценность", Assumptions: "Допущения", Stories: []Story{{
		Name: "И", Description: "Описание", AcceptanceCriteria: "Критерий", Constraints: "Ограничение",
	}}}}}}}
	_, epics, stories := FlattenScope(s)
	if epics[0].BusinessValue != "Ценность" || epics[0].Assumptions != "Допущения" {
		t.Errorf("epic fields lost: %+v", epics[0])
	}
	if stories[0].Description != "Описание" || stories[0].AcceptanceCriteria != "Критерий" || stories[0].Constraints != "Ограничение" {
		t.Errorf("story fields lost: %+v", stories[0])
	}
}
