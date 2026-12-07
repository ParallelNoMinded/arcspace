package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arcspace/backend/internal/mldelivery"
)

func TestMLDeliveryInputChangesInvalidateDocuments(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author,title,requirements,result) VALUES ('ds@test','sources','prd','{}') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	st := mldelivery.State{HasDS: true, ThreadID: rcTestTmid, ThreadURL: "https://chat.invalid/group/demo?msg=" + rcTestTmid, DocsVersion: 1, DocsStatus: mldelivery.StatusApproved, Approval: &mldelivery.Approval{Version: 1}, FactsCount: 1, Wiki: &mldelivery.Wiki{ParentID: "old-parent"}}
	if err := saveMLDelivery(ctx, pool, id, st); err != nil {
		t.Fatal(err)
	}
	if err := saveMLFacts(ctx, pool, id, "ds@test", []mldelivery.Fact{{ID: "F1", Statement: "Старый факт"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ml_delivery_sources (project_id,kind,ref,content) VALUES ($1,'rocketchat',$2,'old thread')`, id, rcTestTmid); err != nil {
		t.Fatal(err)
	}
	h := &ProjectHandler{Pool: pool}
	put := func(body string) mldelivery.State {
		t.Helper()
		r := httptest.NewRecorder()
		h.handleMLDelivery(r, httptest.NewRequest(http.MethodPut, "/x", strings.NewReader(body)), id, []string{id, "ml-delivery"})
		if r.Code != 200 {
			t.Fatalf("put: %d %s", r.Code, r.Body.String())
		}
		var out struct {
			State mldelivery.State `json:"state"`
		}
		if err := json.Unmarshal(r.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.State
	}
	st = put(`{"notes":"Уточнено ограничение клиента"}`)
	if st.DocsStatus != mldelivery.StatusDraft || st.Approval != nil || !st.Stale || st.DocsVersion != 2 {
		t.Fatalf("notes kept old approval: %+v", st)
	}
	if err := saveMLDelivery(ctx, pool, id, mldelivery.State{HasDS: true, ThreadID: st.ThreadID, ThreadURL: st.ThreadURL, FactsCount: 1, InputsVersion: st.InputsVersion,
		DocsVersion: 3, DocsStatus: mldelivery.StatusApproved, Approval: &mldelivery.Approval{Version: 3}}); err != nil {
		t.Fatal(err)
	}
	if st = put(`{"hasDS":true}`); st.Approval == nil {
		t.Fatalf("same flag must keep approval: %+v", st)
	}
	inputs := st.InputsVersion
	if st = put(`{"hasDS":false}`); st.Approval != nil || st.DocsStatus != mldelivery.StatusDraft || st.InputsVersion != inputs+1 {
		t.Fatalf("turning DS off must drop approval: %+v", st)
	}
	if st = put(`{"hasDS":true}`); st.Approval != nil || st.DocsStatus == mldelivery.StatusApproved {
		t.Fatalf("turning DS on again must not restore approval: %+v", st)
	}
	st = put(`{"threadUrl":"https://chat.invalid/group/demo?msg=abcdefghij1234567"}`)
	if st.FactsCount != 0 || st.Wiki != nil || st.ThreadID != "abcdefghij1234567" {
		t.Fatalf("thread kept old facts/wiki: %+v", st)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ml_delivery_sources WHERE project_id=$1 AND kind IN ('rocketchat','facts')`, id).Scan(&n); err != nil || n != 0 {
		t.Fatalf("old thread sources remain: n=%d %v", n, err)
	}
	if _, err := storeMLFacts(ctx, pool, id, "ds@test", st.InputsVersion-1, []mldelivery.Fact{{ID: "F1"}}); err != errMLRevision {
		t.Fatalf("outdated extraction was saved: %v", err)
	}
}

func TestMLDeliveryInitialGenerationRejectsChangedNotes(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author,title,requirements,result) VALUES ('ds@test','inflight','prd','{}') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	old := mldelivery.State{}
	notes := "Изменено во время генерации"
	if _, err := patchMLInputs(ctx, pool, id, "ds@test", mlInputPatch{Notes: &notes}); err != nil {
		t.Fatal(err)
	}
	if err := saveGeneratedMLDocs(ctx, pool, id, "ds@test", &old, 1, completeMLTestDocs()); err != errMLRevision {
		t.Fatalf("initial generation ignored changed inputs: %v", err)
	}
}
