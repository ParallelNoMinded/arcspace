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
		id        string
		wantID    string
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

func TestBuildNormsCatalogContext(t *testing.T) {
	idx := newNormIndex([]db.NormTask{
		{ID: "SEC-OP-01", Title: "Безопасность операций", Category: "Security", BaseHours: 12,
			ScalingCoefficients: []db.ScalingCoefficient{{Multiplier: 1.5, Description: "до 10 интеграций"}}},
		{ID: "DEV-02", Title: "Разработка API", Category: "Dev", BaseHours: 8},
	})

	ctx := buildNormsCatalogContext(idx)
	var entries []normCatalogPromptEntry
	if err := json.Unmarshal([]byte(ctx), &entries); err != nil {
		t.Fatalf("norms context is not valid JSON: %v", err)
	}
	if len(entries) != 2 || entries[0].ID != "DEV-02" || entries[1].BaseHours != 12 {
		t.Errorf("unexpected entries (sorted by id): %+v", entries)
	}
	if len(entries[1].Scales) != 1 || entries[1].Scales[0].K != 1.5 {
		t.Errorf("scaling coefficients missing: %+v", entries[1])
	}
	if idx.titles()["DEV-02"] != "Разработка API" {
		t.Errorf("titles map wrong: %v", idx.titles())
	}
	if buildNormsCatalogContext(nil) != "" || newNormIndex(nil).titles() != nil {
		t.Error("empty catalog should produce empty context")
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
