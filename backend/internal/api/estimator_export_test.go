package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncateName(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"short", "короткое имя", "короткое имя"},
		{"exactly-200", strings.Repeat("а", 200), strings.Repeat("а", 200)},
		{"over-200-cyrillic", strings.Repeat("я", 201), strings.Repeat("я", 199) + "…"},
		{"over-200-emoji", strings.Repeat("🚀", 300), strings.Repeat("🚀", 199) + "…"},
		{"trims-spaces", "  имя  ", "имя"},
	}
	for _, c := range cases {
		got := truncateName(c.in)
		if got != c.want {
			t.Errorf("%s: truncateName(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
		if got != "" && len([]rune(got)) > estimatorNameMaxLen {
			t.Errorf("%s: result longer than %d runes: %d", c.name, estimatorNameMaxLen, len([]rune(got)))
		}
	}
}

func TestStoryBodyNameTruncation(t *testing.T) {
	longName := strings.Repeat("Как инженер по подбору конфигурации, я хочу подбирать компоненты. ", 6) // > 200

	body := storyBody("epic-1", WBSStory{Name: longName, OrderIndex: 1})
	name, _ := body["name"].(string)
	if len([]rune(name)) > estimatorNameMaxLen {
		t.Fatalf("story name not truncated: %d runes", len([]rune(name)))
	}
	if body["description"] != longName {
		t.Fatalf("full story name must move to description when it is empty, got %q", body["description"])
	}

	bodyWithDesc := storyBody("epic-1", WBSStory{Name: longName, Description: "описание уже есть", OrderIndex: 1})
	if bodyWithDesc["description"] != "описание уже есть" {
		t.Fatalf("existing description must not be overwritten, got %q", bodyWithDesc["description"])
	}
}

func TestEstimatorBodiesNamesLimited(t *testing.T) {
	long := strings.Repeat("н", 500)
	checks := []struct {
		name string
		body map[string]any
	}{
		{"phase", phaseBody("p1", WBSPhase{Name: long, OrderIndex: 0})},
		{"epic", epicBody("ph1", WBSEpic{Name: long, OrderIndex: 0})},
		{"story", storyBody("ep1", WBSStory{Name: long, OrderIndex: 0})},
		{"task", taskBody("st1", "role1", WBSTask{Name: long, EstimatedHours: 1, OrderIndex: 0})},
	}
	for _, c := range checks {
		name, _ := c.body["name"].(string)
		if n := len([]rune(name)); n > estimatorNameMaxLen {
			t.Errorf("%s: name %d runes, limit %d", c.name, n, estimatorNameMaxLen)
		}
	}
}

func TestEstimatorCreateProjectTruncatesName(t *testing.T) {
	var gotName string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name string `json:"name"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		gotName = req.Name
		if n := len([]rune(gotName)); n > estimatorNameMaxLen {
			t.Errorf("project name sent to estimator: %d runes, limit %d", n, estimatorNameMaxLen)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"id": "proj-1"})
	}))
	defer srv.Close()

	longName := strings.Repeat("проект ", 80) // 560 рун
	id, err := estimatorCreateProject(context.Background(), srv.Client(), srv.URL, "key", longName)
	if err != nil {
		t.Fatalf("estimatorCreateProject: %v", err)
	}
	if id != "proj-1" {
		t.Fatalf("id = %q", id)
	}
	if gotName == longName {
		t.Fatal("project name was not truncated")
	}
}

func TestRiskBodyMapsNodeAndClampsValues(t *testing.T) {
	m := &EstimatorMapping{
		Phases: map[string]string{"ph1": "est-ph1"}, Epics: map[string]string{},
		Stories: map[string]string{}, Tasks: map[string]string{"t1": "est-t1"},
	}
	body, ok := riskBody("est-proj", m, WBSRisk{
		ID: "r1", ScopeLevel: "task", TaskID: "t1", Type: "weird", Impact: "",
		Title: strings.Repeat("я", 300), Probability: 1.7, Multiplier: 9,
	})
	if !ok {
		t.Fatal("task risk with mapped task must be pushed")
	}
	if body["taskId"] != "est-t1" || body["scopeLevel"] != "task" {
		t.Errorf("wrong binding: %v", body)
	}
	if body["type"] != "technical" || body["impact"] != "medium" {
		t.Errorf("enum defaults not applied: type=%v impact=%v", body["type"], body["impact"])
	}
	if body["probability"] != 1.0 || body["multiplier"] != 5.0 {
		t.Errorf("clamp failed: p=%v m=%v", body["probability"], body["multiplier"])
	}
	if n := utf8.RuneCountInString(body["title"].(string)); n > estimatorNameMaxLen {
		t.Errorf("title not truncated: %d runes", n)
	}
	if b, ok := riskBody("est-proj", m, WBSRisk{ScopeLevel: "project", Multiplier: 0.5}); !ok || b["projectId"] != "est-proj" || b["multiplier"] != 1.0 {
		t.Errorf("project risk: ok=%v body=%v", ok, b)
	}
	if _, ok := riskBody("est-proj", m, WBSRisk{ScopeLevel: "epic", EpicID: "missing"}); ok {
		t.Error("risk of unmapped epic must be skipped")
	}
}

func TestPushWBSRisksPostsAndMaps(t *testing.T) {
	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/risks" || r.Method != http.MethodPost {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		got = append(got, body)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"est-risk-` + body["title"].(string) + `"}`))
	}))
	defer srv.Close()

	m := &EstimatorMapping{
		Phases: map[string]string{}, Epics: map[string]string{}, Stories: map[string]string{"s1": "est-s1"},
		Tasks: map[string]string{}, Risks: map[string]string{},
	}
	risks := []WBSRisk{
		{ID: "r1", ScopeLevel: "story", StoryID: "s1", Type: "business", Title: "a", Probability: 0.3, Impact: "high", Multiplier: 1.2},
		{ID: "r2", ScopeLevel: "task", TaskID: "gone", Title: "b", Multiplier: 1.1},
	}
	if err := pushWBSRisks(context.Background(), srv.Client(), srv.URL, "key", "est-proj", m, risks); err != nil {
		t.Fatalf("pushWBSRisks: %v", err)
	}
	if len(got) != 1 || got[0]["storyId"] != "est-s1" || got[0]["type"] != "business" {
		t.Fatalf("expected one story risk, got %v", got)
	}
	if m.Risks["r1"] != "est-risk-a" {
		t.Errorf("mapping not filled: %v", m.Risks)
	}
	if _, ok := m.Risks["r2"]; ok {
		t.Error("risk of unpushed task must be skipped")
	}
}
