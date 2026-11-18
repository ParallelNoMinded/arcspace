package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/mldelivery"
)

// mlFake отвечает на факты JSON с реальными цитатами и на документы Markdown (07 — N/A).
type mlFake struct{ calls map[string]int }

func (f *mlFake) Complete(_ context.Context, purpose, _ string, _ bool) (string, error) {
	f.calls[purpose]++
	switch {
	case purpose == "mldelivery.facts":
		return `{"facts":[` +
			`{"topic":"scope","statement":"Ассистент по ГОСТ","quote":"ассистент по ГОСТ"},` +
			`{"topic":"data","statement":"Около 100 PDF","quote":"около 100 PDF-файлов"}]}`, nil
	case purpose == "mldelivery.doc.07":
		return "N/A: персональных данных нет", nil
	default:
		num := strings.TrimPrefix(purpose, "mldelivery.doc.")
		return "# Документ " + num + "\n\n" + strings.Repeat("Описание со ссылкой [F1]. ", 12) +
			"\n\nTBD: Какой объём запросов? (владелец: Продакт; влияние: сайзинг, +8–16 ч)\n", nil
	}
}

func TestMLDeliveryPipeline(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author, title, requirements, result) VALUES ('t@x', 'ML', $1, '{}') RETURNING id`,
		"# PRD\nПроект: ассистент по ГОСТ для сайта").Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	thread := fmt.Sprintf("[%s] 2026-11-01 10:00 ivan: Клиент даёт около 100 PDF-файлов в закрытом контуре", rcTestTmid)
	if _, err := pool.Exec(ctx, `INSERT INTO ml_delivery_sources (project_id, kind, ref, title, content, messages) VALUES ($1,'rocketchat',$2,'t',$3,1)`, id, rcTestTmid, thread); err != nil {
		t.Fatal(err)
	}

	fake := &mlFake{calls: map[string]int{}}
	set := &JobProcessorSet{Pool: pool, MLDeliveryLLM: func(context.Context, string, string, string) mldelivery.LLM { return fake }}
	run := func(req mlDeliveryJobReq) error {
		req.ProjectID = id
		payload, _ := json.Marshal(req)
		_, _, err := set.mlDeliveryProcessor(ctx, &jobs.Job{ID: "j1", Author: "ds@x", Payload: payload}, func(string, interface{}) {})
		return err
	}
	h := &ProjectHandler{Pool: pool}
	do := func(method, sub, body string) (int, map[string]any) {
		parts := []string{id, "ml-delivery"}
		if sub != "" {
			parts = append(parts, sub)
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/x", strings.NewReader(body))
		h.handleMLDelivery(rec, req, id, parts)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	state := func() map[string]any { _, out := do(http.MethodGet, "", ""); return out["state"].(map[string]any) }

	// Документы до фактов и подтверждение до документов нельзя.
	if code, _ := do(http.MethodPost, "docs", `{}`); code != 400 {
		t.Errorf("docs without facts: %d", code)
	}
	if code, _ := do(http.MethodPost, "approve", ``); code != 400 {
		t.Errorf("approve without docs: %d", code)
	}
	if code, _ := do(http.MethodPost, "docs", `{"docs":["99"]}`); code != 400 {
		t.Errorf("unknown doc: %d", code)
	}

	// Факты: PRD и тред, цитаты проверены.
	if err := run(mlDeliveryJobReq{Step: mlStepFacts}); err != nil {
		t.Fatal(err)
	}
	if fake.calls["mldelivery.facts"] != 2 { // PRD и тред — по одному запросу
		t.Errorf("facts calls: %v", fake.calls)
	}
	_, art := do(http.MethodGet, "artifacts", "")
	facts := art["facts"].([]any)
	if len(facts) != 2 || state()["factsCount"].(float64) != 2 {
		t.Fatalf("facts: %v state=%v", facts, state())
	}
	// Тред дал факт про PDF (id сообщения проставлен по тексту), PRD — про ГОСТ (строка).
	f0, f1 := facts[0].(map[string]any), facts[1].(map[string]any)
	if f0["source"] != "prd" || f0["line"].(float64) != 2 || f1["source"] != "thread" || f1["msgId"] != rcTestTmid {
		t.Errorf("fact locations: %v %v", f0, f1)
	}

	// Документы: все восемь, 07 — N/A.
	if err := run(mlDeliveryJobReq{Step: mlStepDocs}); err != nil {
		t.Fatal(err)
	}
	_, art = do(http.MethodGet, "artifacts", "")
	docs := art["docs"].([]any)
	if len(docs) != 8 || docs[6].(map[string]any)["na"] != true {
		t.Fatalf("docs: %d", len(docs))
	}
	if s := state(); s["docsStatus"] != "draft" || s["docsVersion"].(float64) != 1 || s["openTbd"].(float64) != 7 || s["approval"] != nil {
		t.Fatalf("state after docs: %v", s)
	}

	// Подтверждение: фиксируются автор и версия.
	_, out := do(http.MethodPost, "approve", ``)
	ap := out["state"].(map[string]any)["approval"].(map[string]any)
	if out["state"].(map[string]any)["docsStatus"] != "approved" || ap["version"].(float64) != 1 {
		t.Fatalf("approve: %v", out)
	}

	// Правка снимает подтверждение и пересчитывает TBD (в документе 01 TBD убран).
	code, out := do(http.MethodPut, "docs/01", `{"markdown":"# Документ 01\n\n`+strings.Repeat("Исправлено DS. ", 20)+`"}`)
	st := out["state"].(map[string]any)
	if code != 200 || st["docsStatus"] != "draft" || st["approval"] != nil || st["openTbd"].(float64) != 6 {
		t.Fatalf("edit: %d %v", code, st)
	}
	if code, _ := do(http.MethodPut, "docs/01", `{"markdown":" "}`); code != 400 {
		t.Errorf("empty edit: %d", code)
	}
	if code, _ := do(http.MethodPut, "docs/09", `{"markdown":"x"}`); code != 400 {
		t.Errorf("unknown doc edit: %d", code)
	}

	// Повторное создание одного документа: остальные не теряются, версия растёт, подтверждение снято.
	do(http.MethodPost, "approve", ``)
	if err := run(mlDeliveryJobReq{Step: mlStepDocs, Docs: []string{"05"}}); err != nil {
		t.Fatal(err)
	}
	_, art = do(http.MethodGet, "artifacts", "")
	if len(art["docs"].([]any)) != 8 {
		t.Error("regenerating one document must keep the rest")
	}
	if s := state(); s["docsVersion"].(float64) != 3 || s["docsStatus"] != "draft" || s["approval"] != nil {
		t.Errorf("state after partial regeneration: %v", s)
	}
	// Документ 01 с правкой DS остался как есть (его не создавали заново).
	var md string
	_ = pool.QueryRow(ctx, `SELECT markdown FROM ml_delivery_docs WHERE project_id=$1 AND num='01'`, id).Scan(&md)
	if !strings.Contains(md, "Исправлено DS") {
		t.Error("edited document 01 was overwritten")
	}

	// Без очереди постановка задачи отвечает 503, а не падает.
	if code, _ := do(http.MethodPost, "docs", `{"docs":["01"]}`); code != 503 {
		t.Errorf("enqueue without job manager: %d", code)
	}
}
