package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arcspace/backend/internal/archmodel"
)

// dataflowModel — модель с актором, UI, сервисом и БД.
func dataflowModel() *archmodel.Model {
	return &archmodel.Model{
		System: archmodel.Node{ID: "system", Name: "Система"},
		Actors: []archmodel.Node{{ID: "user", Name: "Пользователь"}},
		Containers: []archmodel.Container{
			{ID: "ui", Name: "Веб-интерфейс", Kind: archmodel.KindUI},
			{ID: "api", Name: "API-сервис", Kind: archmodel.KindService},
			{ID: "db", Name: "База данных", Kind: archmodel.KindDB},
		},
		Relations: []archmodel.Rel{
			{From: "user", To: "ui", Label: "Открывает"},
			{From: "ui", To: "api", Label: "HTTPS/REST"},
			{From: "api", To: "db", Label: "SQL"},
		},
		Scenarios: []archmodel.Scenario{
			{ID: "sc1", Name: "Просмотр", Steps: []archmodel.Step{
				{From: "user", To: "ui", Label: "Открывает"},
				{From: "ui", To: "api", Label: "HTTPS/REST"},
			}},
		},
	}
}

// Ответ dataflow собирается из модели: зоны, потоки, трассировки.
func TestDataflowRespFromModel(t *testing.T) {
	m := dataflowModel()
	df := m.BuildDataflow()
	resp := DataflowResp{
		ProjectID: "p1",
		HasModel:  true,
		Puml:      m.RenderDataflow(),
		Mermaid:   m.RenderDataflowMermaid(),
		Zones:     df.Zones,
		Flows:     df.Flows,
		Traces:    m.TraceAll(),
	}
	body, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got["hasModel"] != true {
		t.Errorf("hasModel = %v, want true", got["hasModel"])
	}
	if !strings.Contains(got["puml"].(string), "zone_data") {
		t.Errorf("puml lacks zone_data:\n%s", got["puml"])
	}
	if !strings.Contains(got["mermaid"].(string), "flowchart TD") {
		t.Errorf("mermaid lacks flowchart TD:\n%s", got["mermaid"])
	}
	if len(got["zones"].([]any)) != 4 {
		t.Errorf("zones = %d, want 4", len(got["zones"].([]any)))
	}
	if len(got["traces"].([]any)) != 1 {
		t.Errorf("traces = %d, want 1", len(got["traces"].([]any)))
	}
}

// Без модели ответ пустой, но не ошибка: hasModel=false.
func TestDataflowRespNoModel(t *testing.T) {
	resp := DataflowResp{ProjectID: "p1"}
	body, _ := json.Marshal(resp)
	if !strings.Contains(string(body), `"hasModel":false`) {
		t.Errorf("expected hasModel=false, got %s", body)
	}
}

// Метод, отличный от GET, отклоняется.
func TestHandleDataflowMethodNotAllowed(t *testing.T) {
	h := &ProjectHandler{}
	r := httptest.NewRequest(http.MethodPost, "/api/projects/p1/dataflow", nil)
	w := httptest.NewRecorder()
	h.handleDataflow(w, r, "p1")
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}

// HTML-экспорт: не-GET отклоняется.
func TestHandleExportHTMLMethodNotAllowed(t *testing.T) {
	h := &ProjectHandler{}
	r := httptest.NewRequest(http.MethodPost, "/api/projects/p1/export.html", nil)
	w := httptest.NewRecorder()
	h.handleExportHTML(w, r, "p1")
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}

// HTML-вьюер из модели содержит все схемы и валидацию раскладки.
func TestHTMLExportFromModel(t *testing.T) {
	m := dataflowModel()
	page := archmodel.BuildHTMLExport(m).RenderHTML()
	for _, want := range []string{"<!DOCTYPE html>", "@startuml", "Раскладка проверена"} {
		if !strings.Contains(page, want) {
			t.Errorf("html export lacks %q", want)
		}
	}
}
