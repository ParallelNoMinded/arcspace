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
