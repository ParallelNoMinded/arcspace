package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExportToGitLabNoToken(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/projects/x/wbs-flat/export-to-gitlab", nil)
	ExportToGitLab(rec, req, nil, "x", "http://gitlab.test", "")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Арбайт Конфигуратор v2!":  "arbayt-konfigurator-v2",
		"Прессейл":                 "presseyl",
		"  Голосовой ИИ-ассистент ": "golosovoy-ii-assistent",
		"System Context":           "system-context",
		"---":                      "",
		"проект":                   "proekt",
	}
	for in, want := range cases {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGitlabCreateProject(t *testing.T) {
	var captured gitlabNewProject
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v4/projects" || r.Method != http.MethodPost {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if got := r.Header.Get("PRIVATE-TOKEN"); got != "glpat-test" {
			t.Errorf("PRIVATE-TOKEN = %q", got)
		}
		json.NewDecoder(r.Body).Decode(&captured)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":42,"web_url":"https://gitlab.test/architects/foo-architecture"}`))
	}))
	defer srv.Close()

	p, err := gitlabCreateProject(context.Background(), srv.Client(), srv.URL, "glpat-test", "foo-architecture", "foo", 0)
	if err != nil {
		t.Fatalf("gitlabCreateProject: %v", err)
	}
	if p.ID != 42 || p.WebURL != "https://gitlab.test/architects/foo-architecture" {
		t.Fatalf("unexpected project: %+v", p)
	}
	if captured.Name != "foo-architecture" || captured.Path != "foo" || captured.Visibility != "internal" || captured.DefaultBranch != "main" {
		t.Fatalf("unexpected create payload: %+v", captured)
	}
}

func TestGitlabCreateProjectNamespace(t *testing.T) {
	var namespaceID int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v4/namespaces":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`[{"id":7,"path":"architects","full_path":"architects","kind":"group"},{"id":8,"path":"architects2","full_path":"architects2","kind":"group"}]`))
		case "/api/v4/projects":
			var req gitlabNewProject
			json.NewDecoder(r.Body).Decode(&req)
			namespaceID = req.NamespaceID
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"id":43,"web_url":"https://gitlab.test/architects/x"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ns, err := gitlabResolveNamespace(context.Background(), srv.Client(), srv.URL, "glpat-test", "architects")
	if err != nil || ns != 7 {
		t.Fatalf("gitlabResolveNamespace = %d, %v; want 7, nil", ns, err)
	}
	if _, err := gitlabCreateProject(context.Background(), srv.Client(), srv.URL, "glpat-test", "x-architecture", "x", ns); err != nil {
		t.Fatalf("gitlabCreateProject: %v", err)
	}
	if namespaceID != 7 {
		t.Fatalf("namespace_id = %d, want 7", namespaceID)
	}
}

func TestGitlabCommitFiles(t *testing.T) {
	var captured gitlabCommitReq
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v4/projects/42/repository/commits" || r.Method != http.MethodPost {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		json.NewDecoder(r.Body).Decode(&captured)
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	files := []gitlabFile{
		{Path: "architecture/README.md", Content: "# Hi"},
		{Path: "architecture/docs/images/c1.png", Content: "aGVsbG8=", Binary: true},
	}
	n, err := gitlabCommitFiles(context.Background(), srv.Client(), srv.URL, "glpat-test", 42, "Тест", files)
	if err != nil {
		t.Fatalf("gitlabCommitFiles: %v", err)
	}
	if n != 2 {
		t.Fatalf("filesCount = %d, want 2", n)
	}
	if captured.Branch != "main" || !strings.Contains(captured.CommitMessage, "Тест") {
		t.Fatalf("unexpected commit payload: %+v", captured)
	}
	if len(captured.Actions) != 2 {
		t.Fatalf("actions = %d, want 2", len(captured.Actions))
	}
	if captured.Actions[0].Encoding != "" || captured.Actions[1].Encoding != "base64" {
		t.Fatalf("unexpected encodings: %+v", captured.Actions)
	}
}

func TestBuildArchitectureFiles(t *testing.T) {
	hours := 16.0
	mult := 1.2
	resp := &AnalysisResponse{
		AnalysisSummary: "Анализ выполнен",
		C1Context:       &C4Diagram{PumlCode: "@startuml\n!include <C4/C4_Context>\n@enduml", Summary: "C1"},
		Deploy:          &C4Diagram{PumlCode: "@startuml\n@enduml"},
		WBSPhases: []WBSPhase{
			{ID: "p1", Name: "Фаза 1"},
		},
		WBSEpics: []WBSEpic{
			{ID: "e1", PhaseID: "p1", Name: "Эпик 1"},
		},
		WBSStories: []WBSStory{
			{ID: "s1", EpicID: "e1", Name: "Стори 1"},
		},
		WBSTasks: []WBSTask{
			{ID: "t1", StoryID: "s1", Name: "Задача 1", EstimatedHours: hours, RiskMultiplier: &mult, CustomRate: &hours},
		},
		Risks: []RiskItem{
			{Title: "Риск", Description: "Описание"},
		},
	}

	files, warnings := buildArchitectureFiles(resp, "Требования проекта\nвторая строка", "foo", "Фу проект", context.Background())

	paths := map[string]bool{}
	for _, f := range files {
		paths[f.Path] = true
	}
	for _, need := range []string{
		"architecture/.gitlab-ci.yml",
		"architecture/README.md",
		"architecture/adr/adr-000-foo.md",
		"architecture/docs/diagrams/c1_context.puml",
		"architecture/docs/diagrams/deployment.puml",
		"architecture/report/report.md",
	} {
		if !paths[need] {
			t.Errorf("missing file %q; got %v", need, paths)
		}
	}

	adr := ""
	report := ""
	for _, f := range files {
		if f.Path == "architecture/adr/adr-000-foo.md" {
			adr = f.Content
		}
		if f.Path == "architecture/report/report.md" {
			report = f.Content
		}
	}
	if !strings.Contains(adr, "Фу проект") || !strings.Contains(adr, "Требования проекта") || !strings.Contains(adr, "16.0 ч") {
		t.Errorf("ADR-000 content unexpected: %.300s", adr)
	}
	if !strings.Contains(adr, "Задач: **1**") || !strings.Contains(adr, "Риск") {
		t.Errorf("ADR-000 lacks WBS/risks: %.300s", adr)
	}
	if !strings.Contains(report, "Фаза 1") || !strings.Contains(report, "Итого") {
		t.Errorf("report content unexpected: %.300s", report)
	}

	// PNG: рендер зависит от наличия java/jar в окружении — не должен ронять экспорт.
	_ = warnings
}
