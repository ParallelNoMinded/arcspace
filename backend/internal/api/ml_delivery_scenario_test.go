package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/mldelivery"
)

// Replay материалов, созданных gpt-6.1-sol через субагента. Проверяет интеграцию;
// качество на других данных и маршрутизацию реального API-провайдера этим не измеряем.
type scenarioLLM struct {
	t          *testing.T
	facts      []mldelivery.Fact
	docs       []mldelivery.Doc
	auditCalls int
}

func scenarioFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "mldelivery", "testdata", "subagent-scenario", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (l *scenarioLLM) Complete(_ context.Context, purpose, prompt string, _ bool) (string, error) {
	switch {
	case purpose == "mldelivery.facts":
		var facts []mldelivery.Fact
		for _, f := range l.facts {
			if strings.Contains(prompt, f.Quote) {
				facts = append(facts, f)
			}
		}
		b, err := json.Marshal(map[string]any{"facts": facts})
		return string(b), err
	case strings.HasPrefix(purpose, "mldelivery.doc."):
		for _, d := range l.docs {
			if purpose == "mldelivery.doc."+d.Num {
				if d.NA {
					return "N/A: " + d.NAReason, nil
				}
				return d.Markdown, nil
			}
		}
	case strings.HasPrefix(purpose, "mldelivery.audit."):
		return `{"findings":[]}`, nil
	case purpose == "mldelivery.audit":
		l.auditCalls++
		name := "audit.json"
		if l.auditCalls > 1 {
			name = "audit-reviewed.json"
		}
		return string(scenarioFile(l.t, name)), nil
	case purpose == "mldelivery.gaps":
		return string(scenarioFile(l.t, "gaps.json")), nil
	case purpose == "mldelivery.tasks":
		return string(scenarioFile(l.t, "tasks.json")), nil
	}
	return "", fmt.Errorf("unexpected purpose %s", purpose)
}

func TestMLDeliverySubagentScenario(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	var source struct{ PRD, Thread, Notes string }
	if err := json.Unmarshal(scenarioFile(t, "source.json"), &source); err != nil {
		t.Fatal(err)
	}
	llm := &scenarioLLM{t: t}
	if err := json.Unmarshal(scenarioFile(t, "facts.json"), &llm.facts); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(scenarioFile(t, "docs.json"), &llm.docs); err != nil {
		t.Fatal(err)
	}
	result := `{"passport":{"version":1,"runs":1,"facts":[],"gaps":[]},"wbsPhases":[{"id":"PH1","name":"MVP"}],"wbsEpics":[{"id":"E1","phaseId":"PH1","name":"Сервис"}],"wbsStories":[{"id":"S1","epicId":"E1","name":"Ответы по PDF"}],"wbsTasks":[]}`
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author,title,requirements,result) VALUES ('ds@test','Synthetic replay',$1,$2::jsonb) RETURNING id`, source.PRD, result).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	msgs := mldelivery.ParseThread(source.Thread)
	if len(msgs) < 2 {
		t.Fatal("fixture thread must have a head and replies")
	}
	var rc []rcMessage
	for i, m := range msgs {
		rc = append(rc, rcMessage{ID: m.ID, Text: strings.TrimPrefix(m.Text, "["+m.ID+"] "), TS: time.Date(2026, 11, 18, 8, i, 0, 0, time.UTC)})
	}
	rocket := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/chat.getMessage":
			_ = json.NewEncoder(w).Encode(map[string]any{"message": rc[0]})
		case "/api/v1/chat.getThreadMessages":
			_ = json.NewEncoder(w).Encode(map[string]any{"messages": rc[1:], "total": len(rc) - 1})
		default:
			http.NotFound(w, r)
		}
	}))
	defer rocket.Close()
	t.Setenv("ROCKETCHAT_BASE_URL", rocket.URL)
	t.Setenv("ROCKETCHAT_API_KEY", "synthetic")
	t.Setenv("ROCKETCHAT_USER_ID", "synthetic")
	wiki, wikiDocs := fakeOutlineWriter(t)
	t.Setenv("SALESWIKI_URL", wiki.URL)
	t.Setenv("SALESWIKI_API_TOKEN", "ol_test")
	h := &ProjectHandler{Pool: pool}
	do := func(method, sub, body string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		h.handleMLDelivery(rec, httptest.NewRequest(method, "/x", strings.NewReader(body)), id, []string{id, "ml-delivery", sub})
		if rec.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, sub, rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	patch, _ := json.Marshal(map[string]any{"hasDS": true, "threadUrl": rocket.URL + "/group/Synthetic?msg=" + msgs[0].ID, "notes": source.Notes})
	do(http.MethodPut, "", string(patch))
	do(http.MethodPost, "thread/fetch", "{}")
	set := &JobProcessorSet{Pool: pool, MLDeliveryLLM: func(context.Context, string, string, string) mldelivery.LLM { return llm }}
	run := func(step string) {
		t.Helper()
		payload, _ := json.Marshal(mlDeliveryJobReq{ProjectID: id, Step: step})
		if _, _, err := set.mlDeliveryProcessor(ctx, &jobs.Job{ID: "scenario", Author: "ds@test", Payload: payload}, func(string, interface{}) {}); err != nil {
			t.Fatalf("step %s: %v", step, err)
		}
	}
	run(mlStepFacts)
	facts, err := loadMLFacts(ctx, pool, id)
	if err != nil || len(facts) == 0 {
		t.Fatalf("facts: %d %v", len(facts), err)
	}
	run(mlStepDocs)
	st, _ := loadMLDelivery(ctx, pool, id)
	if st.Audit == nil || st.Audit.Status != "fail" || len(st.Audit.Findings) == 0 {
		t.Fatalf("audit must catch the known unsupported claim: %+v", st.Audit)
	}
	run(mlStepGaps)
	p, _, err := loadPassport(ctx, pool, id)
	if err != nil || len(p.Gaps) == 0 {
		t.Fatalf("gaps: %v", err)
	}
	gapCount := len(p.Gaps)
	for _, g := range p.Gaps {
		if len(g.Alternatives) < 3 || g.Status != "open" {
			t.Fatalf("gap: %+v", g)
		}
	}
	do(http.MethodPost, "review", "{}")
	var reviewed mldelivery.Doc
	if err := json.Unmarshal(scenarioFile(t, "doc-04-reviewed.json"), &reviewed); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"markdown": reviewed.Markdown})
	do(http.MethodPut, "docs/04", string(body))
	run(mlStepAudit)
	st, _ = loadMLDelivery(ctx, pool, id)
	if st.Audit == nil || st.Audit.Status != "pass" || st.Audit.Version != st.DocsVersion {
		t.Fatalf("reviewed audit: %+v", st.Audit)
	}
	// Явный выбор человека проводится HTTP-эндпоинтом паспорта.
	g := p.Gaps[0]
	for _, candidate := range p.Gaps { // doc 04 is compared with the reviewed fixture below
		if !strings.HasSuffix(candidate.Citation.Section, "04") {
			g = candidate
			break
		}
	}
	choice, _ := json.Marshal(map[string]string{"alternative": g.Alternatives[0].ID, "rationale": "Решение DS в синтетическом тесте"})
	rec := httptest.NewRecorder()
	h.handlePassport(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(string(choice))), id, []string{id, "passport", "gaps/" + g.ID + "/decide"})
	if rec.Code != 200 {
		t.Fatalf("decide: %d %s", rec.Code, rec.Body.String())
	}
	// «Пересоздать выбранные» по документу с решённым TBD подставляет решение в текст, не пересоздавая документ.
	num := strings.TrimPrefix(g.Citation.Section, "ML Delivery ")
	payload, _ := json.Marshal(mlDeliveryJobReq{ProjectID: id, Step: mlStepDocs, Docs: []string{num}})
	if _, _, err := set.mlDeliveryProcessor(ctx, &jobs.Job{ID: "resolve", Author: "ds@test", Payload: payload}, func(string, interface{}) {}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	resolved, err := loadMLDocs(ctx, pool, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range resolved {
		if d.Num == num && !strings.Contains(d.Markdown, "Решение: "+g.Alternatives[0].Name+" (ADR-P") {
			t.Fatalf("decision must replace TBD in %s", num)
		}
	}
	do(http.MethodPost, "approve", "{}")
	published := do(http.MethodPost, "publish", `{"parentUrl":"https://wiki.invalid/doc/p-parent1"}`)
	if published["wikiPublished"] != float64(8) || len(wikiDocs) != 10 {
		t.Fatalf("wiki: %v count=%d", published, len(wikiDocs))
	}
	if c := wbsConstraints(ctx, pool, id); !strings.Contains(c, reviewed.Markdown) || !strings.Contains(c, "ADR-P1") {
		t.Fatal("approved document or human decision missing in WBS context")
	}
	run(mlStepTasks)
	wbs, err := loadWBSResult(ctx, pool, id)
	if err != nil || len(wbs.WBSTasks) == 0 {
		t.Fatalf("WBS: %d %v", len(wbs.WBSTasks), err)
	}
	for _, task := range wbs.WBSTasks {
		if task.Description == "" || task.AcceptanceCriteria == "" || task.MLRef == "" || task.MLBasis != "approved" {
			t.Fatalf("incomplete DS task: %+v", task)
		}
	}
	// DS подтверждает экспертные часы без норматива через тот же WBS API, что вкладка «Риски».
	for i := range wbs.WBSTasks {
		wbs.WBSTasks[i].NormRisk = NormRiskConfirmed
	}
	wbsBody, _ := json.Marshal(WBSFlatPayload{Phases: wbs.WBSPhases, Epics: wbs.WBSEpics, Stories: wbs.WBSStories, Tasks: wbs.WBSTasks, Risks: wbs.WBSRisks})
	wbsRec := httptest.NewRecorder()
	PutWBSFlat(wbsRec, httptest.NewRequest(http.MethodPut, "/x", strings.NewReader(string(wbsBody))), pool, id)
	if wbsRec.Code != 200 {
		t.Fatal(wbsRec.Body.String())
	}
	do(http.MethodPost, "tasks/review", "{}")
	art := do(http.MethodGet, "artifacts", "")
	t.Logf("gpt-6.1-sol synthetic replay: facts=%d docs=8 audit=fail→pass gaps=%d alternatives=%d wikiDocs=8 tasks=%d quality=%v", len(facts), gapCount, gapCount*3, len(wbs.WBSTasks), art["quality"])
}
