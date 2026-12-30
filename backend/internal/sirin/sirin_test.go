package sirin

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestConfigFromEnvDefaults(t *testing.T) {
	t.Setenv("SALESWIKI_URL", "")
	t.Setenv("SALESWIKI_API_TOKEN", "")
	t.Setenv("SIRIN_SYNC_SINCE", "")
	t.Setenv("SIRIN_TITLE_FILTER", "")
	cfg := ConfigFromEnv()
	if cfg.URL != "https://saleswiki.raftds.com" {
		t.Errorf("URL = %q, want default", cfg.URL)
	}
	if cfg.Since.Format("2006-01-02") != defaultSince {
		t.Errorf("Since = %s, want %s", cfg.Since.Format("2006-01-02"), defaultSince)
	}
	if cfg.TitleFilter == nil {
		t.Error("TitleFilter must be set")
	}
	if cfg.Enabled() {
		t.Error("config without token must be disabled")
	}
}

func TestConfigFromEnvOverride(t *testing.T) {
	t.Setenv("SALESWIKI_URL", "https://wiki.example.com/")
	t.Setenv("SALESWIKI_API_TOKEN", "tok")
	t.Setenv("SIRIN_SYNC_SINCE", "2026-10-09")
	cfg := ConfigFromEnv()
	if cfg.URL != "https://wiki.example.com" {
		t.Errorf("URL = %q, want without trailing slash", cfg.URL)
	}
	if cfg.Since.Format("2006-01-02") != "2026-10-09" {
		t.Errorf("Since = %s, want 2026-10-09", cfg.Since.Format("2006-01-02"))
	}
	if !cfg.Enabled() {
		t.Error("config with URL and token must be enabled")
	}
}

// Битый SIRIN_SYNC_SINCE — откат на дату по умолчанию.
func TestConfigFromEnvBadSince(t *testing.T) {
	t.Setenv("SIRIN_SYNC_SINCE", "не-дата")
	if got := ConfigFromEnv().Since.Format("2006-01-02"); got != defaultSince {
		t.Errorf("Since = %s, want %s", got, defaultSince)
	}
}

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 10, 14, 9, 0, 0, 0, time.UTC)
	if d, err := ParseSince(" 2026-08-01 ", now); err != nil || d.Format("2006-01-02") != "2026-08-01" {
		t.Fatalf("valid: %v %v", d, err)
	}
	for _, bad := range []string{"01.08.2026", "2019-12-31", "2026-10-15", ""} {
		if _, err := ParseSince(bad, now); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestTitle(t *testing.T) {
	cases := map[string]string{
		"PRD: Skillbox · ИИ-агенты":  "Skillbox · ИИ-агенты",
		"PRD — Операторская консоль": "Операторская консоль",
		"ALEAN PRD (on prem) v1.2":   "ALEAN PRD (on prem) v1.2",
		"PRD":                        "PRD",
	}
	for in, want := range cases {
		if got := Title(in); got != want {
			t.Errorf("Title(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSelect(t *testing.T) {
	cfg := Config{TitleFilter: regexp.MustCompile(`(?i)\bPRD\b`)}
	now := time.Now()
	pub := &now

	// Подходит: PRD в названии, опубликован, текст длинный.
	ok := Doc{Title: "PRD: Портал", Text: strings.Repeat("текст ", 20), PublishedAt: pub}
	if !Select(cfg, ok) {
		t.Error("valid PRD must be selected")
	}
	// Не PRD по названию.
	if Select(cfg, Doc{Title: "Заметки", Text: strings.Repeat("текст ", 20), PublishedAt: pub}) {
		t.Error("non-PRD title must be skipped")
	}
	// Не опубликован.
	if Select(cfg, Doc{Title: "PRD: X", Text: strings.Repeat("текст ", 20)}) {
		t.Error("unpublished doc must be skipped")
	}
	// Архивный.
	if Select(cfg, Doc{Title: "PRD: X", Text: strings.Repeat("текст ", 20), PublishedAt: pub, ArchivedAt: pub}) {
		t.Error("archived doc must be skipped")
	}
	// Шаблон.
	if Select(cfg, Doc{Title: "PRD: X", Text: strings.Repeat("текст ", 20), PublishedAt: pub, Template: true}) {
		t.Error("template must be skipped")
	}
	// Короткий текст.
	if Select(cfg, Doc{Title: "PRD: X", Text: "мало", PublishedAt: pub}) {
		t.Error("short text must be skipped")
	}
	// Документ ML Delivery Pipeline (маркер в начале текста).
	ml := Doc{Title: "PRD: ML", Text: MLWikiMarker + " 2, утверждено\n" + strings.Repeat("текст ", 20), PublishedAt: pub}
	if Select(cfg, ml) {
		t.Error("ML Delivery wiki doc must be skipped")
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("abcdef", 3); got != "abc…" {
		t.Errorf("truncate = %q, want abc…", got)
	}
	if got := truncate("abc", 10); got != "abc" {
		t.Errorf("truncate(short) = %q, want abc", got)
	}
}
