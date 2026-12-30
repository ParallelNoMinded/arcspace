package mcp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnvOr(t *testing.T) {
	t.Setenv("TEST_MCP_ENV", "value")
	if got := envOr("TEST_MCP_ENV", "fallback"); got != "value" {
		t.Errorf("envOr = %q, want value", got)
	}
	if got := envOr("TEST_MCP_MISSING", "fallback"); got != "fallback" {
		t.Errorf("envOr(missing) = %q, want fallback", got)
	}
}

func TestEmptySkillStore(t *testing.T) {
	s := EmptySkillStore()
	if s == nil {
		t.Fatal("EmptySkillStore must not return nil")
	}
	if len(s.Skills) != 0 {
		t.Errorf("skills = %d, want 0", len(s.Skills))
	}
}

// LoadSkills на несуществующей папке возвращает ошибку.
func TestLoadSkillsMissingDir(t *testing.T) {
	if _, err := LoadSkills(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("missing dir must return an error")
	}
}

// LoadSkills читает навык из папки с SKILL.md.
func TestLoadSkillsFromDir(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "my-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	md := "# Мой навык\n\nОписание навыка.\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}

	store, err := LoadSkills(root)
	if err != nil {
		t.Fatalf("LoadSkills: %v", err)
	}
	if len(store.Skills) != 1 {
		t.Fatalf("skills = %d, want 1", len(store.Skills))
	}
	if store.Skills[0].Name != "my-skill" {
		t.Errorf("skill name = %q, want my-skill", store.Skills[0].Name)
	}
	if !store.Skills[0].Enabled {
		t.Error("loaded skill must be enabled")
	}
}

// Папка без SKILL.md пропускается, а не валит загрузку.
func TestLoadSkillsSkipsBrokenDir(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "broken"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	store, err := LoadSkills(root)
	if err != nil {
		t.Fatalf("LoadSkills must not fail on broken skill: %v", err)
	}
	if len(store.Skills) != 0 {
		t.Errorf("skills = %d, want 0 (broken dir skipped)", len(store.Skills))
	}
}

// LoadSkill без SKILL.md — ошибка.
func TestLoadSkillNoFile(t *testing.T) {
	if _, err := LoadSkill(t.TempDir()); err == nil {
		t.Error("dir without SKILL.md must return an error")
	}
}
