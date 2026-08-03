package api

import (
	"encoding/json"
	"strings"
	"testing"

	"arcspace/backend/internal/db"
)

func TestResolveNorm(t *testing.T) {
	titles := map[string]string{"SEC-OP-01": "Безопасность операций", "DEV-02": "Разработка API"}

	cases := []struct {
		id       string
		wantID   string
		wantTitle string
	}{
		{"", "", ""},
		{"SEC-OP-01", "SEC-OP-01", "Безопасность операций"},
		{"UNKNOWN-99", "", ""},
	}
	for _, c := range cases {
		gotID, gotTitle := resolveNorm(c.id, titles)
		if gotID != c.wantID || gotTitle != c.wantTitle {
			t.Errorf("resolveNorm(%q) = (%q, %q), want (%q, %q)", c.id, gotID, gotTitle, c.wantID, c.wantTitle)
		}
	}

	if id, title := resolveNorm("SEC-OP-01", nil); id != "" || title != "" {
		t.Errorf("resolveNorm with nil map should reject norm, got (%q, %q)", id, title)
	}
}

func TestBuildNormsContext(t *testing.T) {
	tasks := []db.NormTask{
		{ID: "SEC-OP-01", Title: "Безопасность операций", Category: "Security", BaseHours: 12},
		{ID: "DEV-02", Title: "Разработка API", Category: "Dev", BaseHours: 8},
	}

	ctx, byID := buildNormsContext(tasks)
	if !strings.Contains(ctx, "SEC-OP-01") || !strings.Contains(ctx, "Безопасность операций") {
		t.Errorf("norms context missing norm data: %s", ctx)
	}
	if byID["DEV-02"] != "Разработка API" {
		t.Errorf("byID map wrong: %v", byID)
	}

	var entries []normPromptEntry
	if err := json.Unmarshal([]byte(ctx), &entries); err != nil {
		t.Fatalf("norms context is not valid JSON: %v", err)
	}
	if len(entries) != 2 || entries[0].BaseHours != 12 {
		t.Errorf("unexpected entries: %+v", entries)
	}

	if empty, m := buildNormsContext(nil); empty != "" || m != nil {
		t.Errorf("empty norms should produce empty context, got %q, %v", empty, m)
	}
}

func TestBuildNormsContextFromTitles(t *testing.T) {
	ctx := buildNormsContextFromTitles(map[string]string{"SEC-OP-01": "Безопасность операций"})
	if !strings.Contains(ctx, "SEC-OP-01") {
		t.Errorf("titles context missing id: %s", ctx)
	}
	if got := buildNormsContextFromTitles(nil); got != "" {
		t.Errorf("empty titles should produce empty context, got %q", got)
	}
}

func TestBuildTasksPromptWithNorms(t *testing.T) {
	p := buildTasksPromptWithNorms("", `[{"id":"US-1","name":"Загрузка"}]`, `[{"id":"SEC-OP-01","title":"Безопасность"}]`)
	if !strings.Contains(p, "SEC-OP-01") {
		t.Error("prompt should include norms context")
	}
	if !strings.Contains(p, "normId") {
		t.Error("prompt should include normId instruction")
	}
	plain := buildTasksPrompt("", `[{"id":"US-1"}]`)
	if strings.Contains(plain, "SEC-OP-01") {
		t.Error("plain tasks prompt should not include norms")
	}
}
