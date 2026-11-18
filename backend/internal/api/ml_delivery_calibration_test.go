package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"arcspace/backend/internal/mldelivery"
)

func TestMLDeliveryCalibrationSnapshot(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	var id string
	result := `{"wbsStories":[{"id":"S1","name":"Ответы"}],"wbsTasks":[{"id":"TSK-1","storyId":"S1","name":"Поиск","estimatedHours":8}]}`
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author,title,requirements,result) VALUES ('ds@test','csv','prd',$1::jsonb) RETURNING id`, result).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM calibration_runs WHERE project_id=$1`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id)
	})
	st := mldelivery.State{HasDS: true, DocsVersion: 1, DocsStatus: mldelivery.StatusApproved, Approval: &mldelivery.Approval{By: "ds@test", Version: 1}}
	if err := saveMLDelivery(ctx, pool, id, st); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("projectId", id); err != nil {
		t.Fatal(err)
	}
	f, err := writer.CreateFormFile("file", "synthetic.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("story_name,task_name,hours\nОтветы,Поиск,10\n")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/calibration/runs", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	h := &CalibrationHandler{Pool: pool}
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var run CalibrationRun
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil {
		t.Fatal(err)
	}
	if run.Comparison == nil || run.Comparison.MLDelivery == nil || !run.Comparison.MLDelivery.Approved {
		t.Fatalf("snapshot not stored: %+v", run.Comparison)
	}
	st.DocsVersion = 2
	st.DocsStatus = mldelivery.StatusDraft
	if err := saveMLDelivery(ctx, pool, id, st); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/calibration/runs?projectId="+id, nil))
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	var list []CalibrationRun
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Comparison == nil || list[0].Comparison.MLDelivery == nil || !list[0].Comparison.MLDelivery.Approved || list[0].Comparison.MLDelivery.DocsVersion != 1 {
		t.Fatalf("list lost historical snapshot: %+v", list)
	}
}
