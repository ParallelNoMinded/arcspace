package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arcspace/backend/internal/mcp"
)

// TestAnalysisPresets_Validation — слоты и тело проверяются до обращения к БД:
// неизвестный слот и пустые поля дают 400 даже без пула.
func TestAnalysisPresets_Validation(t *testing.T) {
	ps := mcp.LoadProviders(t.TempDir())
	h := AnalysisPresetsHandler(nil, ps)

	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPut, "/api/analysis-presets/bogus", strings.NewReader(`{"provider":"zen","model":"m"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown slot: status = %d, want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPut, "/api/analysis-presets/rnd", strings.NewReader(`{"provider":"","model":""}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty body: status = %d, want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPut, "/api/analysis-presets/mvp", strings.NewReader(`{"provider":"нет-такого","model":"m"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown provider: status = %d, want 400", rec.Code)
	}
}

// TestAnalysisPresets_RoundTrip — PUT сохраняет, GET отдаёт (интеграция с БД,
// заодно прогоняет миграцию 041).
func TestAnalysisPresets_RoundTrip(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()

	ps := mcp.LoadProviders(t.TempDir())
	_ = ps.Add(mcp.AIProvider{Name: "openrouter", BaseURL: "https://or.example/v1", Model: "m", APIKey: "k", Enabled: true})
	h := AnalysisPresetsHandler(pool, ps)

	put := func(slot, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodPut, "/api/analysis-presets/"+slot, strings.NewReader(body)))
		return rec
	}

	rec := put("rnd", `{"provider":"openrouter","model":"anthropic/claude-haiku-5-5"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT rnd: status = %d: %s", rec.Code, rec.Body.String())
	}
	var saved AnalysisPreset
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Slot != "rnd" || saved.Provider != "openrouter" || saved.Model != "anthropic/claude-haiku-5-5" {
		t.Fatalf("PUT rnd: unexpected payload: %+v", saved)
	}

	// Повторный PUT обновляет, а не дублирует.
	rec = put("rnd", `{"provider":"openrouter","model":"anthropic/claude-opus-5-5"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT rnd update: status = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/analysis-presets", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET: status = %d: %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Presets []AnalysisPreset `json:"presets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Presets) != 1 || list.Presets[0].Model != "anthropic/claude-opus-5-5" {
		t.Fatalf("GET: unexpected list: %+v", list.Presets)
	}

	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodDelete, "/api/analysis-presets/rnd", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE rnd: status = %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/analysis-presets", nil))
	list.Presets = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Presets) != 0 {
		t.Fatalf("after DELETE: unexpected list: %+v", list.Presets)
	}
}
