package aijson

import (
	"encoding/json"
	"strings"
	"testing"
)

type item struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func TestTruncate(t *testing.T) {
	if got := Truncate("abc", 10); got != "abc" {
		t.Errorf("Truncate(short) = %q", got)
	}
	if got := Truncate("abcdefghij", 4); got != "abcd..." {
		t.Errorf("Truncate(long) = %q", got)
	}
	// Кириллица режется по рунам, не по байтам.
	if got := Truncate("привет", 3); got != "при..." {
		t.Errorf("Truncate(cyrillic) = %q", got)
	}
}

// Обычный JSON с ключом.
func TestParseArrayResponse(t *testing.T) {
	raw := `{"items":[{"id":"1","name":"Первый"},{"id":"2","name":"Второй"}]}`
	got := ParseArrayResponse[item](raw, "items")
	if len(got) != 2 || got[0].ID != "1" || got[1].Name != "Второй" {
		t.Errorf("got = %+v", got)
	}
}

// Голый массив без обёртки.
func TestParseArrayResponseBareArray(t *testing.T) {
	raw := `[{"id":"1","name":"Первый"}]`
	got := ParseArrayResponse[item](raw, "items")
	if len(got) != 1 || got[0].ID != "1" {
		t.Errorf("got = %+v", got)
	}
}

// Ключа нет — nil.
func TestParseArrayResponseNoKey(t *testing.T) {
	raw := `{"other":[{"id":"1"}]}`
	if got := ParseArrayResponse[item](raw, "items"); got != nil {
		t.Errorf("got = %+v, want nil", got)
	}
}

// Обёртка ```json снимается.
func TestParseArrayResponseFenced(t *testing.T) {
	raw := "```json\n{\"items\":[{\"id\":\"1\",\"name\":\"Первый\"}]}\n```"
	got := ParseArrayResponse[item](raw, "items")
	if len(got) != 1 {
		t.Errorf("got = %+v", got)
	}
}

// Битый JSON — извлечение по балансировке скобок.
func TestParseArrayRaw(t *testing.T) {
	raw := `{"items":[{"id":"1","name":"Первый"},{"id":"2","name":"Второй"}],"tail":}`
	got := ParseArrayRaw[item](raw, "items")
	if len(got) != 2 {
		t.Errorf("got = %+v, want 2", got)
	}
}

// Обрезанный массив — возвращается найденная часть.
func TestExtractRawArrayTruncated(t *testing.T) {
	raw := `{"items":[{"id":"1","name":"Первый"},{"id":"2","name":"Вто`
	got := ExtractRawArray(raw, "items")
	if got == "" {
		t.Fatal("truncated array must be recovered")
	}
	if !strings.HasSuffix(got, "]") {
		t.Errorf("recovered array must be closed: %q", got)
	}
}

// Ключа нет — пустая строка.
func TestExtractRawArrayNoKey(t *testing.T) {
	if got := ExtractRawArray(`{"other":[]}`, "items"); got != "" {
		t.Errorf("got = %q, want empty", got)
	}
}

// LooseParseArray пропускает битые элементы.
func TestLooseParseArray(t *testing.T) {
	raw := `[{"id":"1","name":"Первый"},{"id":,"name":"Битый"},{"id":"3","name":"Третий"}]`
	got := LooseParseArray[item](raw)
	if len(got) != 2 {
		t.Errorf("got = %+v, want 2 (битый пропущен)", got)
	}
}

// LooseParseArray на не-массив — nil.
func TestLooseParseArrayNotArray(t *testing.T) {
	if got := LooseParseArray[item](`{"id":"1"}`); got != nil {
		t.Errorf("got = %+v, want nil", got)
	}
}

// TryBareArray.
func TestTryBareArray(t *testing.T) {
	got := TryBareArray[item](`[{"id":"1","name":"Первый"}]`)
	if len(got) != 1 {
		t.Errorf("got = %+v", got)
	}
	if got := TryBareArray[item](`{"id":"1"}`); got != nil {
		t.Errorf("object must give nil, got %+v", got)
	}
	if got := TryBareArray[item](`[битый`); got != nil {
		t.Errorf("broken array must give nil, got %+v", got)
	}
}

// GetKeys возвращает ключи объекта.
func TestGetKeys(t *testing.T) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(`{"a":1,"b":2}`), &m); err != nil {
		t.Fatal(err)
	}
	keys := GetKeys(m)
	if len(keys) != 2 {
		t.Errorf("keys = %v, want 2", keys)
	}
	// Пустой объект — пустой срез.
	if got := GetKeys(map[string]json.RawMessage{}); len(got) != 0 {
		t.Errorf("empty keys = %v", got)
	}
}

// Вложенные скобки в строках не ломают извлечение.
func TestExtractRawArrayNestedStrings(t *testing.T) {
	raw := `{"items":[{"id":"1","name":"Скобка ] внутри строки"}]}`
	got := ExtractRawArray(raw, "items")
	if got != `[{"id":"1","name":"Скобка ] внутри строки"}]` {
		t.Errorf("got = %q", got)
	}
}
