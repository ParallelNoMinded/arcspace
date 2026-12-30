package api

import (
	"context"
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
