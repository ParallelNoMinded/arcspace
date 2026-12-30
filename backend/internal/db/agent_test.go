package db

import (
	"errors"
	"testing"
	"time"
)

// fakeRow — заглушка pgx.Row для scanSession: отдаёт заранее заданные значения.
type fakeRow struct {
	vals []any
	err  error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != len(r.vals) {
		return errors.New("column count mismatch")
	}
	for i := range dest {
		switch d := dest[i].(type) {
		case *string:
			*d = r.vals[i].(string)
		case *[]byte:
			*d = r.vals[i].([]byte)
		case *time.Time:
			*d = r.vals[i].(time.Time)
		default:
			return errors.New("unsupported dest type")
		}
	}
	return nil
}

func TestScanSessionOK(t *testing.T) {
	now := time.Now()
	row := fakeRow{vals: []any{
		"id-1", "Заголовок", "user@x.com", "openrouter", "gpt-4", "owner@x.com",
		[]byte(`["skill-a","skill-b"]`), []byte(`["mcp-1"]`),
		[]byte(`["CLAUDE.md"]`), []byte(`["proj-1","proj-2"]`),
		now, now,
	}}
	s, err := scanSession(row)
	if err != nil {
		t.Fatalf("scanSession: %v", err)
	}
	if s.ID != "id-1" || s.Title != "Заголовок" || s.UserID != "user@x.com" {
		t.Errorf("scalar fields wrong: %+v", s)
	}
	if len(s.SkillNames) != 2 || s.SkillNames[0] != "skill-a" {
		t.Errorf("SkillNames = %v, want [skill-a skill-b]", s.SkillNames)
	}
	if len(s.MCPNames) != 1 || s.MCPNames[0] != "mcp-1" {
		t.Errorf("MCPNames = %v, want [mcp-1]", s.MCPNames)
	}
	if len(s.ClaudeMdPaths) != 1 {
		t.Errorf("ClaudeMdPaths = %v, want 1 item", s.ClaudeMdPaths)
	}
	if len(s.ProjectIDs) != 2 {
		t.Errorf("ProjectIDs = %v, want 2 items", s.ProjectIDs)
	}
}

// Битый JSONB не ломает сессию: списки остаются пустыми.
func TestScanSessionBrokenJSON(t *testing.T) {
	now := time.Now()
	row := fakeRow{vals: []any{
		"id-1", "T", "u@x.com", "p", "m", "",
		[]byte(`{не json`), []byte(`[]`), []byte(``), []byte(`null`),
		now, now,
	}}
	s, err := scanSession(row)
	if err != nil {
		t.Fatalf("scanSession must not fail on broken jsonb: %v", err)
	}
	if len(s.SkillNames) != 0 {
		t.Errorf("SkillNames = %v, want empty", s.SkillNames)
	}
	if s.ID != "id-1" {
		t.Errorf("ID = %q, want id-1", s.ID)
	}
}

// Ошибка сканирования пробрасывается.
func TestScanSessionScanError(t *testing.T) {
	row := fakeRow{err: errors.New("no rows")}
	if _, err := scanSession(row); err == nil {
		t.Error("scan error must be returned")
	}
}

func TestJSONB(t *testing.T) {
	if got := jsonb(nil); got != "[]" {
		t.Errorf("jsonb(nil) = %q, want []", got)
	}
	if got := jsonb([]string{}); got != "[]" {
		t.Errorf("jsonb(empty) = %q, want []", got)
	}
	if got := jsonb([]string{"a", "b"}); got != `["a","b"]` {
		t.Errorf("jsonb([a b]) = %q, want [\"a\",\"b\"]", got)
	}
}
