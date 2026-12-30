package ai

import (
	"context"
	"testing"
)

func TestValidGroup(t *testing.T) {
	// Все группы из справочника валидны.
	for _, info := range TaskGroups {
		if !validGroup(info.ID) {
			t.Errorf("validGroup(%q) = false, want true", info.ID)
		}
	}
	if validGroup(TaskGroup("nonexistent-group")) {
		t.Error("unknown group must be invalid")
	}
	if validGroup(TaskGroup("")) {
		t.Error("empty group must be invalid")
	}
}

func TestKeyHint(t *testing.T) {
	if got := KeyHint("sk-abcdef1234"); got != "…1234" {
		t.Errorf("KeyHint = %q, want …1234", got)
	}
	if got := KeyHint("abc"); got != "…" {
		t.Errorf("KeyHint(short) = %q, want …", got)
	}
	if got := KeyHint(""); got != "…" {
		t.Errorf("KeyHint(empty) = %q, want …", got)
	}
	if got := KeyHint("abcd"); got != "…" {
		t.Errorf("KeyHint(4 chars) = %q, want …", got)
	}
}

func TestFirstNonEmpty(t *testing.T) {
	if got := firstNonEmpty("", "  ", "value", "other"); got != "value" {
		t.Errorf("firstNonEmpty = %q, want value", got)
	}
	if got := firstNonEmpty("", "   "); got != "" {
		t.Errorf("firstNonEmpty(all empty) = %q, want empty", got)
	}
	if got := firstNonEmpty("  trimmed  "); got != "trimmed" {
		t.Errorf("firstNonEmpty(trimmed) = %q, want trimmed", got)
	}
}

// Set без БД возвращает явную ошибку, а не панику.
func TestTaskRoutingSetWithoutDB(t *testing.T) {
	tr := NewTaskRouting(nil, nil, nil)
	err := tr.Set(context.Background(), TaskGroups[0].ID, &TaskRoute{Provider: "p", Model: "m"})
	if err == nil {
		t.Error("Set without DB must return an error")
	}
}

// Set с неизвестной группой отклоняется до обращения к БД.
func TestTaskRoutingSetInvalidGroup(t *testing.T) {
	tr := NewTaskRouting(nil, nil, nil)
	err := tr.Set(context.Background(), TaskGroup("bogus"), &TaskRoute{Provider: "p"})
	if err == nil {
		t.Error("Set with invalid group must return an error")
	}
}
