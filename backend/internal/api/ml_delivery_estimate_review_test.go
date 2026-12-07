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

func TestMLDeliveryReviewsExistingEstimateAndKeepsArtifacts(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author,title,requirements,result) VALUES ('ds@test','review existing','prd','{"passport":{"version":1,"runs":1},"codeModel":{"marker":"keep"}}') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	st := mldelivery.State{HasDS: true, DocsVersion: 1, DocsStatus: mldelivery.StatusApproved}
	if err := saveMLDelivery(ctx, pool, id, st); err != nil {
		t.Fatal(err)
	}
	tasks := []WBSTask{{ID: "T1", Name: "Существующая работа", EstimatedHours: 8}}
	if err := saveProjectResultKeys(ctx, pool, id, map[string]any{"wbsTasks": tasks}); err != nil {
		t.Fatal(err)
	}
	if got, err := reviewMLEstimate(ctx, pool, id, "ds@test", true); err != nil || got.EstimateReview == nil {
		t.Fatalf("existing estimate cannot be reviewed: %+v %v", got, err)
	}
	tasks[0].EstimatedHours = 12
	body, _ := json.Marshal(WBSFlatPayload{Tasks: tasks})
	r := httptest.NewRecorder()
	PutWBSFlat(r, httptest.NewRequest(http.MethodPut, "/x", strings.NewReader(string(body))), pool, id)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	got, err := loadMLDelivery(ctx, pool, id)
	if err != nil || !got.HasDS || got.DocsVersion != 1 || got.EstimateReview != nil {
		t.Fatalf("WBS save damaged ML Delivery or kept old review: %+v %v", got, err)
	}
	var keep bool
	if err := pool.QueryRow(ctx, `SELECT result->'passport' IS NOT NULL AND result->'codeModel'->>'marker'='keep' FROM saved_projects WHERE id=$1`, id).Scan(&keep); err != nil || !keep {
		t.Fatalf("WBS save removed server artifacts: %v", err)
	}
	tasks[0].MLRef, tasks[0].NormRisk = "02 §2", NormRiskPending
	if err := saveProjectResultKeys(ctx, pool, id, map[string]any{"wbsTasks": tasks}); err != nil {
		t.Fatal(err)
	}
	if _, err := reviewMLEstimate(ctx, pool, id, "ds@test", true); err != errMLEstimateNotReady {
		t.Fatalf("pending DS hours must be confirmed first: %v", err)
	}
	if f, a := estimateHours(tasks); f != 0 || a != 0 {
		t.Fatalf("pending hours counted: %v %v", f, a)
	}
}
