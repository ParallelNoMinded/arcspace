package wbsapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCleanAIJSON(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"  {\"a\":1}  ", `{"a":1}`},
		{"```json\n{\"a\":1}\n```", `{"a":1}`},
		{"```\n{\"a\":1}\n```", `{"a":1}`},
		{"<thinking>размышления</thinking>{\"a\":1}", `{"a":1}`},
		{"```yaml\na: 1\n```", "a: 1"},
		{"", ""},
	}
	for _, c := range cases {
		if got := CleanAIJSON(c.in); got != c.want {
			t.Errorf("CleanAIJSON(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFlexString(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{nil, ""},
		{"  текст  ", "текст"},
		{float64(42), "42"},
		{float64(1.5), "1.5"},
		{true, "true"},
	}
	for _, c := range cases {
		if got := FlexString(c.in); got != c.want {
			t.Errorf("FlexString(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFlexTextJoin(t *testing.T) {
	// Массив строк склеивается через перенос строки.
	got := FlexTextJoin([]any{"критерий 1", "критерий 2"})
	if got != "критерий 1\nкритерий 2" {
		t.Errorf("FlexTextJoin = %q", got)
	}
	// Строка возвращается как есть.
	if got := FlexTextJoin("просто текст"); got != "просто текст" {
		t.Errorf("FlexTextJoin(string) = %q", got)
	}
	// Пустые элементы пропускаются.
	if got := FlexTextJoin([]any{"a", "", "b"}); got != "a\nb" {
		t.Errorf("FlexTextJoin(empty) = %q", got)
	}
}

func TestFlexFloat(t *testing.T) {
	cases := []struct {
		in   any
		want float64
	}{
		{float64(8), 8},
		{"8", 8},
		{"8.5", 8.5},
		{"8,5", 8.5},
		{"8h", 8},
		{"8 ч", 8},
		{"abc", 0},
		{nil, 0},
	}
	for _, c := range cases {
		if got := FlexFloat(c.in); got != c.want {
			t.Errorf("FlexFloat(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestFlexInt(t *testing.T) {
	cases := []struct {
		in   any
		want int
	}{
		{float64(3), 3},
		{"3", 3},
		{"3.7", 3},
		{"abc", 0},
		{nil, 0},
	}
	for _, c := range cases {
		if got := FlexInt(c.in); got != c.want {
			t.Errorf("FlexInt(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

// CoerceWBSJSON приводит id/orderIndex/текст/числа к нужным типам.
func TestCoerceWBSJSON(t *testing.T) {
	raw := `{"phases":[{"id":1,"name":"Фаза","orderIndex":"2"}],"tasks":[{"id":2,"storyId":3,"name":["a","b"],"estimatedHours":"8h"}]}`
	out := CoerceWBSJSON(raw)

	var obj struct {
		Phases []map[string]any `json:"phases"`
		Tasks  []map[string]any `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(out), &obj); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, out)
	}
	if obj.Phases[0]["id"] != "1" {
		t.Errorf("phase id = %v, want \"1\"", obj.Phases[0]["id"])
	}
	if obj.Phases[0]["orderIndex"] != float64(2) {
		t.Errorf("orderIndex = %v, want 2", obj.Phases[0]["orderIndex"])
	}
	if obj.Tasks[0]["id"] != "2" || obj.Tasks[0]["storyId"] != "3" {
		t.Errorf("task ids = %v / %v", obj.Tasks[0]["id"], obj.Tasks[0]["storyId"])
	}
	if obj.Tasks[0]["name"] != "a\nb" {
		t.Errorf("task name = %v, want \"a\\nb\"", obj.Tasks[0]["name"])
	}
	if obj.Tasks[0]["estimatedHours"] != float64(8) {
		t.Errorf("estimatedHours = %v, want 8", obj.Tasks[0]["estimatedHours"])
	}
}

// Невалидный JSON возвращается без изменений.
func TestCoerceWBSJSONInvalid(t *testing.T) {
	raw := "не json"
	if got := CoerceWBSJSON(raw); got != raw {
		t.Errorf("CoerceWBSJSON(invalid) = %q, want unchanged", got)
	}
}

// Нет массивов phases/epics/stories/tasks — возвращается исходная строка.
func TestCoerceWBSJSONNoArrays(t *testing.T) {
	raw := `{"other":1}`
	if got := CoerceWBSJSON(raw); got != raw {
		t.Errorf("CoerceWBSJSON(no arrays) = %q, want unchanged", got)
	}
}

// Строка с уже правильными типами не меняется по смыслу.
func TestCoerceWBSJSONAlreadyValid(t *testing.T) {
	raw := `{"phases":[{"id":"PH-1","name":"Фаза","orderIndex":1}]}`
	out := CoerceWBSJSON(raw)
	if !strings.Contains(out, `"PH-1"`) {
		t.Errorf("out = %s", out)
	}
}
