package api

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCopyTitle(t *testing.T) {
	if got := copyTitle("Марс - SEQ 6"); got != "Копия — Марс - SEQ 6" {
		t.Errorf("got %q", got)
	}
	if got := copyTitle("  "); got != "Копия — без названия" {
		t.Errorf("got %q", got)
	}
	long := copyTitle(strings.Repeat("Ж", 200))
	if utf8.RuneCountInString(long) != maxProjectTitleRunes || !utf8.ValidString(long) || !strings.HasSuffix(long, "…") {
		t.Errorf("long title: %d runes, valid=%v", utf8.RuneCountInString(long), utf8.ValidString(long))
	}
}

func TestIntegrationKeysMatchResultFields(t *testing.T) {
	// Ключи должны совпадать с json-тегами AnalysisResponse — иначе связи
	// с Долей/GitLab тихо уедут в копию.
	b, err := json.Marshal(AnalysisResponse{
		EstimatorProjectID: "e1", EstimatorMapping: &EstimatorMapping{},
		GitLabProjectID: "g1", GitLabProjectURL: "https://gitlab/x",
	})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range integrationResultKeys {
		if _, ok := m[k]; !ok {
			t.Errorf("result has no key %q", k)
		}
	}
	for _, k := range []string{"estimatorProjectId", "estimatorMapping", "gitlabProjectId", "gitlabProjectUrl"} {
		found := false
		for _, x := range integrationResultKeys {
			found = found || x == k
		}
		if !found {
			t.Errorf("integration key %q is not stripped from copies", k)
		}
	}
}
