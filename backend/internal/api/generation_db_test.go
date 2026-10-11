package api

// Интеграционные тесты SQL кэша генерации, ревизии модели и истории прогонов
// (ADR-042). Нужна пустая БД: TEST_DATABASE_URL=postgres://… go test -run DB
// Без переменной — пропуск.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.RunMigrations(ctx, pool); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	return pool
}

func newTestProject(t *testing.T, pool *pgxpool.Pool, result any) string {
	t.Helper()
	b, _ := json.Marshal(result)
	var id string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO saved_projects (author, title, requirements, result) VALUES ('t@e.st', 'test', '- Менеджер должен создавать кампанию обзвона', $1) RETURNING id`,
		string(b)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDBGenerationCache(t *testing.T) {
	pool := testDB(t)
	SetGenerationCache(pool)
	t.Cleanup(func() { SetGenerationCache(nil) })
	srv, reqs := fakeDolyaProvider(t, false)
	router := newFakeRouter(t, srv.URL)
	queue := ai.NewRequestQueue(2, time.Minute)
	prd := "PRD: Фаза 1 — MVP " + time.Now().String() // уникальный промпт на прогон теста

	run := func(ctx context.Context) []WBSStory {
		_, _, stories, _, err := analyzePrdLikeDolya(ctx, queue, router, prd, "fake")
		if err != nil {
			t.Fatal(err)
		}
		return stories
	}
	first := run(context.Background())
	second := run(context.Background())
	if len(*reqs) != 1 {
		t.Fatalf("same prompt must hit the cache: %d upstream requests", len(*reqs))
	}
	if len(first) != len(second) || first[0].Name != second[0].Name {
		t.Fatal("cached result differs")
	}
	run(WithFreshGeneration(context.Background()))
	if len(*reqs) != 2 {
		t.Fatalf("fresh must bypass the cache: %d upstream requests", len(*reqs))
	}
}

func TestDBModelRevision(t *testing.T) {
	pool := testDB(t)
	s := &JobProcessorSet{Pool: pool}
	pid := newTestProject(t, pool, map[string]any{})
	m := fixtureModel()
	tabs := renderAllModelTabs(m)
	ctx := context.Background()
	if err := saveModelPatch(ctx, s, pid, 0, m, tabs); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := saveModelPatch(ctx, s, pid, 0, m.clone(), tabs); !errors.Is(err, errModelConflict) {
		t.Fatalf("stale revision must conflict, got %v", err)
	}
	stored, in, err := s.loadProjectModel(ctx, pid)
	if err != nil || stored.Rev != 1 || in.Diagrams["c2"] != tabs["c2"].PumlCode {
		t.Fatalf("stored rev=%v err=%v", stored, err)
	}
	if err := saveModelPatch(ctx, s, pid, 1, stored, tabs); err != nil {
		t.Fatalf("save on current revision: %v", err)
	}
}

func TestDBGenerationRuns(t *testing.T) {
	pool := testDB(t)
	s := &JobProcessorSet{Pool: pool}
	m := fixtureModel()
	patch := modelResultPatch(m, renderAllModelTabs(m))
	pid := newTestProject(t, pool, patch)
	srv, _ := fakeDolyaProvider(t, false)
	router := newFakeRouter(t, srv.URL)
	ctx := context.Background()
	s.recordGenerationRun(ctx, router, pid, "diagram_all", "fake", false)
	s.recordGenerationRun(ctx, router, pid, "diagram_all", "fake", false)
	s.recordGenerationRun(ctx, router, pid, "diagram:c3", "fake", true)

	var n int
	var drift []byte
	var kind string
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM generation_runs WHERE project_id=$1`, pid).Scan(&n); err != nil || n != 3 {
		t.Fatalf("runs = %d, err %v", n, err)
	}
	if err := pool.QueryRow(ctx,
		`SELECT kind, COALESCE(drift_prev, 'null'::jsonb) FROM generation_runs WHERE project_id=$1 AND kind='diagram_all' ORDER BY created_at DESC LIMIT 1`,
		pid).Scan(&kind, &drift); err != nil {
		t.Fatal(err)
	}
	var d RunDriftSummary
	if err := json.Unmarshal(drift, &d); err != nil || d.PrevRunID == "" || d.Drift != 0 || len(d.InputsChanged) != 0 {
		t.Fatalf("second run must have zero drift to the first: %s (%v)", drift, err)
	}
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(drift_prev, 'null'::jsonb) FROM generation_runs WHERE project_id=$1 AND kind='diagram:c3'`, pid).Scan(&drift); err != nil || string(drift) != "null" {
		t.Fatalf("first run of a kind has no previous run: %s", drift)
	}
}

// ADR-039/040: история консистентности с мерой Q и поиск сжатия PRD по хэшу.
func TestDBConsistencyHistoryAndDigest(t *testing.T) {
	pool := testDB(t)
	ctx := context.Background()
	long := strings.Repeat("Система должна принимать заявки клиентов через веб-форму. ", 4000)
	pid := newTestProject(t, pool, map[string]any{"requirementsDigest": newRequirementsDigest(long, "сжатый PRD")})
	if d := findDigestByHash(ctx, pool, long); d == nil || d.Text != "сжатый PRD" {
		t.Fatalf("digest by hash = %+v", d)
	}
	rep := CheckConsistency(fewShotInput())
	if err := saveConsistencyReport(ctx, pool, pid, rep); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	ConsistencyHistoryHandler(pool)(rec, httptest.NewRequest(http.MethodGet, "/api/consistency/history?projectId="+pid, nil))
	var out struct {
		Reports []struct {
			Score   int            `json:"score"`
			Quality *QualityReport `json:"quality"`
		} `json:"reports"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Reports) != 1 || out.Reports[0].Quality == nil || out.Reports[0].Quality.Q != 100 {
		t.Fatalf("history = %s (%v)", rec.Body.String(), err)
	}
}
