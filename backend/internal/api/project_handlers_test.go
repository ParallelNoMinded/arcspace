package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"arcspace/backend/internal/db"
)

// testPool подключается к реальной PostgreSQL, если задана TEST_DATABASE_URL,
// и применяет все миграции. Иначе тест пропускается (CI без БД-сервиса).
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := db.RunMigrations(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool
}

func TestProjectTitleRoundTrip(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()

	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM saved_projects`); err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	// 1. Save с title.
	body, err := json.Marshal(SaveProjectReq{
		Title:        "ТЗ Авиакасса",
		Requirements: "Требования к билетной системе",
		Result:       json.RawMessage(`{"pumlCode":"x"}`),
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	saveReq := httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewReader(body))
	saveRec := httptest.NewRecorder()
	SaveProjectHandler(pool)(saveRec, saveReq)
	if saveRec.Code != http.StatusOK {
		t.Fatalf("save status=%d body=%s", saveRec.Code, saveRec.Body.String())
	}
	var saved struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(saveRec.Body.Bytes(), &saved); err != nil || saved.ID == "" {
		t.Fatalf("save response=%s", saveRec.Body.String())
	}

	// 2. List возвращает title.
	listRec := httptest.NewRecorder()
	ListProjectsHandler(pool)(listRec, httptest.NewRequest(http.MethodGet, "/api/projects", nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status=%d", listRec.Code)
	}
	var items []ProjectItem
	if err := json.Unmarshal(listRec.Body.Bytes(), &items); err != nil {
		t.Fatalf("list decode: %v", err)
	}
	if len(items) != 1 || items[0].Title != "ТЗ Авиакасса" {
		t.Fatalf("list items=%+v", items)
	}

	// 3. Get возвращает title.
	getRec := httptest.NewRecorder()
	GetProjectHandler(pool)(getRec, httptest.NewRequest(http.MethodGet, "/api/projects/"+saved.ID, nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status=%d", getRec.Code)
	}
	var got ProjectItem
	if err := json.Unmarshal(getRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("get decode: %v", err)
	}
	if got.Title != "ТЗ Авиакасса" {
		t.Fatalf("get title=%q", got.Title)
	}

	// 4. Update без title не затирает существующий.
	updBody, _ := json.Marshal(SaveProjectReq{Requirements: "Обновлённые требования"})
	updRec := httptest.NewRecorder()
	UpdateProjectHandler(pool)(updRec, httptest.NewRequest(http.MethodPut, "/api/projects/"+saved.ID, bytes.NewReader(updBody)))
	if updRec.Code != http.StatusOK {
		t.Fatalf("update status=%d", updRec.Code)
	}
	getRec2 := httptest.NewRecorder()
	GetProjectHandler(pool)(getRec2, httptest.NewRequest(http.MethodGet, "/api/projects/"+saved.ID, nil))
	var got2 ProjectItem
	if err := json.Unmarshal(getRec2.Body.Bytes(), &got2); err != nil {
		t.Fatalf("get2 decode: %v", err)
	}
	if got2.Title != "ТЗ Авиакасса" {
		t.Fatalf("update wiped title: %q", got2.Title)
	}
}

// TestWithoutWBSKeys_UpdateKeepsGeneratedWBS — регрессия «WBS не генерируется»:
// общий PUT проекта (saveCurrentProjectData на фронте) присылал снимок WBS из
// состояния анализа — пустой после перегенерации архитектуры или без задач,
// сгенерированных в редакторе, — и затирал WBS в saved_projects.result.
func TestWithoutWBSKeys_UpdateKeepsGeneratedWBS(t *testing.T) {
	existing := []byte(`{"pumlCode":"old","wbsPhases":[{"id":"PH-1"}],"wbsEpics":[{"id":"EP-1"}],"wbsStories":[{"id":"ST-1"}],"wbsTasks":[{"id":"T-1"}],"wbsRisks":[{"id":"R-1"}]}`)
	incoming := json.RawMessage(`{"pumlCode":"new","wbsPhases":[],"wbsEpics":[],"wbsStories":[],"wbsTasks":[],"wbsRisks":[]}`)

	patch, err := withoutWBSKeys(incoming)
	if err != nil {
		t.Fatalf("withoutWBSKeys: %v", err)
	}
	merged, err := mergeResultJSON(existing, patch)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(got["pumlCode"]) != `"new"` {
		t.Fatalf("non-WBS fields must still be updated, pumlCode=%s", got["pumlCode"])
	}
	for _, k := range wbsResultKeys {
		var arr []map[string]any
		if err := json.Unmarshal(got[k], &arr); err != nil || len(arr) != 1 {
			t.Fatalf("%s overwritten by project PUT: %s", k, got[k])
		}
	}
}

func TestWithoutWBSKeys_EmptyAndInvalid(t *testing.T) {
	for _, in := range []string{"", "null"} {
		out, err := withoutWBSKeys(json.RawMessage(in))
		if err != nil || string(out) != in {
			t.Fatalf("withoutWBSKeys(%q) = %q, %v", in, out, err)
		}
	}
	if _, err := withoutWBSKeys(json.RawMessage(`[1]`)); err == nil {
		t.Fatal("expected error for non-object result")
	}
}

// TestUpdateProjectDoesNotOverwriteWBS — то же через хендлер и реальную БД.
func TestUpdateProjectDoesNotOverwriteWBS(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()

	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx,
		`INSERT INTO saved_projects (author, title, requirements, result) VALUES ('a', 't', 'r', $1) RETURNING id`,
		`{"pumlCode":"x","wbsPhases":[{"id":"PH-1","name":"Фаза","orderIndex":0}],"wbsTasks":[{"id":"T-1","storyId":"ST-1","name":"Задача","orderIndex":0}]}`,
	).Scan(&id); err != nil {
		t.Fatalf("insert: %v", err)
	}

	body, _ := json.Marshal(SaveProjectReq{
		Requirements: "r",
		Result:       json.RawMessage(`{"pumlCode":"y","wbsPhases":[],"wbsTasks":[]}`),
	})
	rec := httptest.NewRecorder()
	UpdateProjectHandler(pool)(rec, httptest.NewRequest(http.MethodPut, "/api/projects/"+id, bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", rec.Code, rec.Body.String())
	}

	var result []byte
	if err := pool.QueryRow(ctx, `SELECT result FROM saved_projects WHERE id=$1`, id).Scan(&result); err != nil {
		t.Fatalf("select: %v", err)
	}
	var resp AnalysisResponse
	if err := json.Unmarshal(result, &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.PumlCode != "y" {
		t.Fatalf("pumlCode not updated: %q", resp.PumlCode)
	}
	if len(resp.WBSPhases) != 1 || len(resp.WBSTasks) != 1 {
		t.Fatalf("WBS overwritten: phases=%d tasks=%d", len(resp.WBSPhases), len(resp.WBSTasks))
	}
}

// Паспорт PRD меняется только своим API: снимок из браузера его не затирает.
func TestWithoutWBSKeys_KeepsPassport(t *testing.T) {
	existing := []byte(`{"passport":{"version":1,"decisions":[{"id":"ADR-P1"}]}}`)
	patch, err := withoutWBSKeys(json.RawMessage(`{"passport":{"version":1,"decisions":[]},"pumlCode":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	merged, err := mergeResultJSON(existing, patch)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(merged, []byte("ADR-P1")) {
		t.Fatalf("passport overwritten: %s", merged)
	}
}
