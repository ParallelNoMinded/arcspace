package jobs

import "testing"

func TestDataRequired(t *testing.T) {
	// Пустые данные → "{}" (валидный JSON для JSONB-колонки).
	if got := dataRequired(nil); got != "{}" {
		t.Errorf("dataRequired(nil) = %q, want {}", got)
	}
	if got := dataRequired([]byte{}); got != "{}" {
		t.Errorf("dataRequired(empty) = %q, want {}", got)
	}
	// JSON null → "{}".
	if got := dataRequired([]byte("null")); got != "{}" {
		t.Errorf("dataRequired(null) = %q, want {}", got)
	}
	// Валидный JSON возвращается как есть.
	if got := dataRequired([]byte(`{"a":1}`)); got != `{"a":1}` {
		t.Errorf("dataRequired(json) = %q, want {\"a\":1}", got)
	}
}

func TestResultOrNull(t *testing.T) {
	if got := resultOrNull(nil); got != nil {
		t.Errorf("resultOrNull(nil) = %v, want nil", got)
	}
	if got := resultOrNull([]byte("null")); got != nil {
		t.Errorf("resultOrNull(null) = %v, want nil", got)
	}
	if got := resultOrNull([]byte(`{"ok":true}`)); got != `{"ok":true}` {
		t.Errorf("resultOrNull(json) = %v, want {\"ok\":true}", got)
	}
}

func TestUUIDOrNull(t *testing.T) {
	// Валидный UUID возвращается как есть.
	valid := "550e8400-e29b-41d4-a716-446655440000"
	if got := uuidOrNull(valid); got != valid {
		t.Errorf("uuidOrNull(valid) = %v, want %s", got, valid)
	}
	// Пустая строка → nil.
	if got := uuidOrNull(""); got != nil {
		t.Errorf("uuidOrNull('') = %v, want nil", got)
	}
	// Невалидный UUID → nil.
	if got := uuidOrNull("not-a-uuid"); got != nil {
		t.Errorf("uuidOrNull(invalid) = %v, want nil", got)
	}
}

func TestMarshal(t *testing.T) {
	// Валидная структура маршалится.
	got := marshal(map[string]int{"a": 1})
	if string(got) != `{"a":1}` {
		t.Errorf("marshal(map) = %s, want {\"a\":1}", got)
	}
	// Несериализуемое значение (канал) → "{}".
	got = marshal(make(chan int))
	if string(got) != "{}" {
		t.Errorf("marshal(chan) = %s, want {}", got)
	}
}
