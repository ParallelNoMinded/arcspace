package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"arcspace/backend/internal/mldelivery"
)

func completeMLTestDocs() []mldelivery.Doc {
	var docs []mldelivery.Doc
	for _, dt := range mldelivery.DocTypes {
		docs = append(docs, mldelivery.Doc{Num: dt.Num, Title: dt.Title, Markdown: "# " + dt.Num + "\nТестовый документ", GeneratedAt: time.Now()})
	}
	return docs
}

func TestMLDeliveryRevisionGuards(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	t.Setenv("SALESWIKI_API_TOKEN", "")
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author,title,requirements,result) VALUES ('ds@test','revision','prd','{}') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	h := &ProjectHandler{Pool: pool}
	do := func(method, sub, body string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		h.handleMLDelivery(r, httptest.NewRequest(method, "/x", strings.NewReader(body)), id, []string{id, "ml-delivery", sub})
		return r
	}
	st := mldelivery.State{HasDS: true, DocsVersion: 1, DocsStatus: mldelivery.StatusDraft}
	if err := saveMLDelivery(ctx, pool, id, st); err != nil {
		t.Fatal(err)
	}
	if err := saveMLDocs(ctx, pool, id, 1, []mldelivery.Doc{{Num: "01", Markdown: "# 01\nPartial", GeneratedAt: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	t.Run("incomplete set cannot be approved", func(t *testing.T) {
		if r := do(http.MethodPost, "approve", "{}"); r.Code != http.StatusConflict {
			t.Fatalf("want 409, got %d: %s", r.Code, r.Body.String())
		}
	})
	t.Run("manual edit creates revision and invalidates estimate review", func(t *testing.T) {
		st.EstimateReview = &mldelivery.Approval{By: "ds@test", Version: 1}
		if err := saveMLDelivery(ctx, pool, id, st); err != nil {
			t.Fatal(err)
		}
		r := do(http.MethodPut, "docs/01", `{"markdown":"# 01\nChanged by DS"}`)
		if r.Code != 200 {
			t.Fatal(r.Body.String())
		}
		saved, err := loadMLDelivery(ctx, pool, id)
		if err != nil || saved.DocsVersion != 2 || saved.EstimateReview != nil {
			t.Fatalf("edit did not invalidate revision: %+v %v", saved, err)
		}
	})
	t.Run("stale proposal cannot change WBS", func(t *testing.T) {
		st.DocsVersion = 3
		if err := saveMLDelivery(ctx, pool, id, st); err != nil {
			t.Fatal(err)
		}
		p := mldelivery.Proposal{DocsVersion: 1, Changes: []mldelivery.Change{{Kind: "remove", Key: "remove:old", Before: &mldelivery.ExistingTask{ID: "old"}}}}
		if err := saveMLProposal(ctx, pool, id, "ds@test", p); err != nil {
			t.Fatal(err)
		}
		r := do(http.MethodPost, "tasks/apply", `{"keys":["remove:old"]}`)
		if r.Code != http.StatusConflict {
			t.Fatalf("want 409, got %d: %s", r.Code, r.Body.String())
		}
	})
}

func TestMLDeliveryProtectsManualAcceptanceCriteria(t *testing.T) {
	var task WBSTask
	if err := json.Unmarshal([]byte(`{"id":"TSK-1","storyId":"S1","name":"Проверка качества","description":"набор","acceptanceCriteria":"Исправлено DS","estimatedHours":8,"roleName":"ML-инженер","mlRef":"05 §2"}`), &task); err != nil {
		t.Fatal(err)
	}
	task.MLHash = mldelivery.TaskHash(task.StoryID, task.Name, task.Description, task.EstimatedHours, task.RoleName)
	p := mldelivery.BuildProposal([]mldelivery.DSTask{{ID: task.ID, StoryID: "S1", Name: task.Name, Description: task.Description, AcceptanceCriteria: "От модели", Hours: 10, Role: task.RoleName, MLRef: task.MLRef}}, existingDSTasks([]WBSTask{task}), nil, []mldelivery.StoryRef{{ID: "S1"}})
	if len(p.Changes) != 1 || !p.Changes[0].Manual {
		t.Fatalf("manual acceptance criteria must be protected: %+v", p.Changes)
	}
}

func TestMLDeliveryApprovedContextAndReview(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	t.Setenv("SALESWIKI_API_TOKEN", "")
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author,title,requirements,result) VALUES ('ds@test','review','prd','{}') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	if err := saveMLDocs(ctx, pool, id, 1, completeMLTestDocs()); err != nil {
		t.Fatal(err)
	}
	if err := saveMLDelivery(ctx, pool, id, mldelivery.State{HasDS: true, DocsVersion: 1, DocsStatus: mldelivery.StatusDraft}); err != nil {
		t.Fatal(err)
	}
	h := &ProjectHandler{Pool: pool}
	do := func(method, sub, body string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		h.handleMLDelivery(r, httptest.NewRequest(method, "/x", strings.NewReader(body)), id, []string{id, "ml-delivery", sub})
		return r
	}
	if c := wbsConstraints(ctx, pool, id); c != "" {
		t.Fatalf("draft leaked into generation: %s", c)
	}
	if r := do(http.MethodPost, "review", "{}"); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	st, _ := loadMLDelivery(ctx, pool, id)
	if st.DocsStatus != mldelivery.StatusInReview || st.ReviewStartedAt == nil {
		t.Fatalf("review: %+v", st)
	}
	if r := do(http.MethodPut, "docs/01", `{"markdown":"# 01\nУточнённый контракт сервиса"}`); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if r := do(http.MethodPost, "approve", "{}"); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if c := wbsConstraints(ctx, pool, id); !strings.Contains(c, "Уточнённый контракт сервиса") {
		t.Fatalf("approved docs missing without passport: %s", c)
	}
	var art struct {
		Quality mldelivery.Quality `json:"quality"`
	}
	if r := do(http.MethodGet, "artifacts", ""); r.Code != 200 {
		t.Fatal(r.Body.String())
	} else if err := json.Unmarshal(r.Body.Bytes(), &art); err != nil {
		t.Fatal(err)
	}
	if art.Quality.TrackedDocs != 8 || art.Quality.EditedDocs != 1 || art.Quality.ReviewSeconds == nil {
		t.Fatalf("quality: %+v", art.Quality)
	}
	st, _ = loadMLDelivery(ctx, pool, id)
	snap := mlCalibrationSnapshot(st)
	if !snap.Approved || snap.DocsVersion != 2 {
		t.Fatalf("snapshot: %+v", snap)
	}
	st.Stale = true
	if err := saveMLDelivery(ctx, pool, id, st); err != nil {
		t.Fatal(err)
	}
	if c := wbsConstraints(ctx, pool, id); c != "" {
		t.Fatalf("stale docs leaked: %s", c)
	}
	if mlCalibrationSnapshot(st).Approved || !snap.Approved {
		t.Fatal("calibration snapshot must remain independent of later state")
	}
}

func TestMLDeliveryConcurrentEditsHaveDistinctVersions(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author,title,requirements,result) VALUES ('ds@test','concurrent','prd','{}') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	if err := saveMLDocs(ctx, pool, id, 1, completeMLTestDocs()); err != nil {
		t.Fatal(err)
	}
	if err := saveMLDelivery(ctx, pool, id, mldelivery.State{HasDS: true, DocsVersion: 1, DocsStatus: mldelivery.StatusApproved}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, num := range []string{"01", "02"} {
		wg.Add(1)
		go func(num string) {
			defer wg.Done()
			if _, err := editMLDoc(ctx, pool, id, num, "# "+num+"\nИзменено DS", "ds@test"); err != nil {
				t.Error(err)
			}
		}(num)
	}
	wg.Wait()
	st, err := loadMLDelivery(ctx, pool, id)
	if err != nil || st.DocsVersion != 3 || st.DocsStatus != mldelivery.StatusDraft {
		t.Fatalf("concurrent edits lost a revision: %+v %v", st, err)
	}
	old := st
	old.DocsVersion = 2
	old.DocsStatus = mldelivery.StatusApproved
	if err := saveMLDelivery(ctx, pool, id, old, 2); !errors.Is(err, errMLRevision) {
		t.Fatalf("stale approval must conflict: %v", err)
	}
	st.DocsStatus = mldelivery.StatusApproved
	st.Approval = &mldelivery.Approval{By: "ds@test", Version: st.DocsVersion}
	if err := saveMLDelivery(ctx, pool, id, st, st.DocsVersion); err != nil {
		t.Fatal(err)
	}
	if err := saveMLAudit(ctx, pool, id, mldelivery.Audit{Version: st.DocsVersion, Status: "pass"}); err != nil {
		t.Fatal(err)
	}
	after, err := loadMLDelivery(ctx, pool, id)
	if err != nil || after.DocsStatus != mldelivery.StatusApproved || after.Approval == nil {
		t.Fatalf("audit erased human approval: %+v %v", after, err)
	}
}
