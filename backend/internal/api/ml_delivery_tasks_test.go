package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/mldelivery"
)

type tasksFake struct{ answer string }

func (f *tasksFake) Complete(_ context.Context, purpose, _ string, _ bool) (string, error) {
	if purpose != "mldelivery.tasks" {
		return "", context.Canceled
	}
	return f.answer, nil
}

func TestApplyDSChanges(t *testing.T) {
	w := &dsWBS{
		Phases:  []WBSPhase{{ID: "PH1"}},
		Epics:   []WBSEpic{{ID: "E1", PhaseID: "PH1", Name: "Поиск"}},
		Stories: []WBSStory{{ID: "S1", EpicID: "E1", Name: "Ответы"}},
		Tasks:   []WBSTask{{ID: "TSK-0001", StoryID: "S1", EstimatedHours: 10}, {ID: "AIT-0001", StoryID: "S1", EstimatedHours: 4, Track: TrackAI}},
	}
	p := mldelivery.Proposal{Changes: []mldelivery.Change{
		{Kind: "add", Key: "add:0", Task: &mldelivery.DSTask{StoryID: "S1", Name: "Guardrails", Hours: 12, Role: "ML-инженер", MLRef: "02 §5"}},
		{Kind: "add", Key: "add:1", Task: &mldelivery.DSTask{NewStory: "Оценка качества", Name: "Золотой набор", Hours: 16, Role: "ML-инженер", MLRef: "05 §2"}},
		{Kind: "add", Key: "add:2", Task: &mldelivery.DSTask{NewStory: "Оценка качества", Name: "Прогон оценки", Hours: 8, Role: "ML-инженер", MLRef: "05 §3"}},
		{Kind: "add", Key: "add:3", Task: &mldelivery.DSTask{StoryID: "S1", Name: "Не выбрана", Hours: 1, MLRef: "x"}},
	}}
	n, err := applyDSChanges(w, p, map[string]bool{"add:0": true, "add:1": true, "add:2": true}, mldelivery.BasisDraft)
	if err != nil || n != 3 {
		t.Fatalf("n=%d %v", n, err)
	}
	if len(w.Tasks) != 2+3*2 { // у каждой DS-задачи есть AI-двойник, потому что AI-набор уже есть
		t.Errorf("tasks=%d", len(w.Tasks))
	}
	var twin, full int
	for _, x := range w.Tasks {
		if x.MLRef == "" {
			continue
		}
		if x.MLBasis != mldelivery.BasisDraft || x.MLHash == "" {
			t.Errorf("basis/hash: %+v", x)
		}
		if x.Track == TrackAI && x.MLTwin != "" && x.EstimatedHours > 0 {
			twin++
		} else if x.Track == "" {
			full++
		}
	}
	if twin != 3 || full != 3 {
		t.Errorf("twin=%d full=%d", twin, full)
	}
	// Новая история создана один раз на два задания, эпик DS — один, в первой фазе.
	if len(w.Epics) != 2 || w.Epics[1].ID != dsEpicID || w.Epics[1].PhaseID != "PH1" || len(w.Stories) != 2 || w.Stories[1].Name != "Оценка качества" {
		t.Errorf("structure: %+v %+v", w.Epics, w.Stories)
	}
	if w.Tasks[2].ID != "TSK-0002" || w.Tasks[3].ID != "AIT-0002" {
		t.Errorf("ids: %s %s", w.Tasks[2].ID, w.Tasks[3].ID)
	}

	// Изменение обновляет задачу и её двойника, удаление убирает обеих.
	full0 := w.Tasks[2]
	p2 := mldelivery.Proposal{Changes: []mldelivery.Change{
		{Kind: "change", Key: "change:" + full0.ID, Before: &mldelivery.ExistingTask{ID: full0.ID}, Task: &mldelivery.DSTask{StoryID: "S1", Name: "Guardrails v2", Hours: 20, Role: "ML-инженер", MLRef: "02 §5"}},
		{Kind: "remove", Key: "remove:TSK-0003", Before: &mldelivery.ExistingTask{ID: "TSK-0003"}},
	}}
	if n, err := applyDSChanges(w, p2, map[string]bool{"change:" + full0.ID: true, "remove:TSK-0003": true}, mldelivery.BasisApproved); err != nil || n != 2 {
		t.Fatalf("n=%d %v", n, err)
	}
	names := map[string]float64{}
	for _, x := range w.Tasks {
		names[x.ID] = x.EstimatedHours
		if x.Name == "Guardrails v2" && x.MLBasis != mldelivery.BasisApproved {
			t.Errorf("basis must follow the latest apply: %+v", x)
		}
	}
	if names["TSK-0002"] != 20 || names["AIT-0002"] != 20 {
		t.Errorf("change must update both tracks: %v", names)
	}
	if _, ok := names["TSK-0003"]; ok || len(w.Tasks) != 2+3*2-2 {
		t.Errorf("remove must drop both tracks: %v", names)
	}
	// Изменение задачи, которой уже нет в WBS, — конфликт, а не молчаливый пропуск.
	gone := mldelivery.Proposal{Changes: []mldelivery.Change{{Kind: "change", Key: "change:TSK-9999", Before: &mldelivery.ExistingTask{ID: "TSK-9999"},
		Task: &mldelivery.DSTask{StoryID: "S1", Name: "x", Hours: 1, MLRef: "02"}}}}
	if _, err := applyDSChanges(w, gone, map[string]bool{"change:TSK-9999": true}, mldelivery.BasisDraft); err == nil {
		t.Error("change of a missing task must fail")
	}
	if f, a := estimateHours([]WBSTask{{EstimatedHours: 10, AIHours: 3}, {EstimatedHours: 4, Track: TrackAI}}); f != 10 || a != 4 {
		t.Errorf("hours with AI track: %v %v", f, a)
	}
	if f, a := estimateHours([]WBSTask{{EstimatedHours: 10, AIHours: 3}}); f != 10 || a != 3 {
		t.Errorf("hours without AI track: %v %v", f, a)
	}
}

func TestMLDeliveryDSTasksFlow(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	result := `{"wbsPhases":[{"id":"PH1","name":"MVP"}],"wbsEpics":[{"id":"E1","phaseId":"PH1","name":"Поиск"}],
		"wbsStories":[{"id":"S1","epicId":"E1","name":"Ответы по ГОСТ"}],
		"wbsTasks":[{"id":"TSK-0001","storyId":"S1","name":"Поиск по корпусу документов","estimatedHours":40,"aiHours":10}]}`
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author, title, requirements, result) VALUES ('t@x','ds','prd',$1::jsonb) RETURNING id`, result).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	if err := saveMLDocs(ctx, pool, id, 1, []mldelivery.Doc{{Num: "02", Title: "System Design", Markdown: "# 02\nкомпоненты", GeneratedAt: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	if err := saveMLDelivery(ctx, pool, id, mldelivery.State{Version: 1, HasDS: true, DocsVersion: 1, DocsStatus: mldelivery.StatusDraft}); err != nil {
		t.Fatal(err)
	}

	runJob := func(answer string) map[string]any {
		fake := &tasksFake{answer: answer}
		set := &JobProcessorSet{Pool: pool, MLDeliveryLLM: func(context.Context, string, string, string) mldelivery.LLM { return fake }}
		payload, _ := json.Marshal(mlDeliveryJobReq{ProjectID: id, Step: mlStepTasks})
		raw, _, err := set.mlDeliveryProcessor(ctx, &jobs.Job{ID: "j", Author: "ds@x", Payload: payload}, func(string, interface{}) {})
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		return out
	}
	h := &ProjectHandler{Pool: pool}
	do := func(method, sub, body string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		h.handleMLDelivery(rec, httptest.NewRequest(method, "/x", strings.NewReader(body)), id, []string{id, "ml-delivery", sub})
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	// Первый прогон: новые задачи попадают в WBS сами, дубль существующей и задача без описания — нет.
	out := runJob(`{"tasks":[
		{"storyId":"S1","name":"Guardrails","description":"фильтры ответа","hours":12,"role":"ML-инженер","mlRef":"02 §5","rationale":"из 02"},
		{"newStory":"Оценка качества","name":"Золотой набор","description":"размеченный набор","hours":16,"mlRef":"05 §2"},
		{"storyId":"S1","name":"Поиск по корпусу","description":"такая задача уже есть","hours":8,"mlRef":"02 §1"},
		{"storyId":"S1","name":"Без описания","hours":3,"mlRef":"02 §2"}]}`)
	if out["added"] != float64(2) || out["skipped"] != float64(1) || out["pending"] != float64(0) || out["warnings"] != float64(1) {
		t.Fatalf("job result: %v", out)
	}
	_, got := do(http.MethodGet, "tasks", "")
	prop := got["proposal"].(map[string]any)
	if len(prop["changes"].([]any)) != 0 || len(prop["skipped"].([]any)) != 1 || prop["basis"] != "draft" || got["proposalStale"] != false {
		t.Fatalf("proposal after auto-apply: %v", prop)
	}
	est := got["estimate"].(map[string]any)
	if est["before"].(map[string]any)["fullHours"].(float64) != 40 || est["after"].(map[string]any)["fullHours"].(float64) != 40 {
		t.Fatalf("before/after: %v", est)
	}
	res, _ := loadWBSResult(ctx, pool, id)
	if len(res.WBSEpics) != 2 || len(res.WBSStories) != 2 || len(res.WBSTasks) != 3 {
		t.Fatalf("wbs: %d epics %d stories %d tasks", len(res.WBSEpics), len(res.WBSStories), len(res.WBSTasks))
	}
	var guard WBSTask
	for _, x := range res.WBSTasks {
		if x.Name == "Guardrails" {
			guard = x
		}
	}
	if guard.MLRef != "02 §5" || guard.MLBasis != "draft" || guard.Description != "фильтры ответа" || guard.EstimateRationale != "из 02" {
		t.Fatalf("DS task must carry the source, basis and full description: %+v", guard)
	}

	// DS правит задачу руками. Новый прогон: правка не перезаписывается молча (ждёт решения),
	// а пропавшая из ответа DS-задача предлагается к удалению; ничего не применяется само.
	for i := range res.WBSTasks {
		if res.WBSTasks[i].ID == guard.ID {
			res.WBSTasks[i].EstimatedHours = 99
		}
	}
	if err := saveProjectResultKeys(ctx, pool, id, map[string]any{"wbsTasks": res.WBSTasks}); err != nil {
		t.Fatal(err)
	}
	out = runJob(`{"tasks":[{"id":"` + guard.ID + `","storyId":"S1","name":"Guardrails","description":"фильтры ответа","hours":14,"mlRef":"02 §5"}]}`)
	if out["added"] != float64(0) || out["changed"] != float64(0) || out["pending"] != float64(2) {
		t.Fatalf("second job: %v", out)
	}
	_, got = do(http.MethodGet, "tasks", "")
	changes := got["proposal"].(map[string]any)["changes"].([]any)
	kinds := map[string]bool{}
	for _, c := range changes {
		m := c.(map[string]any)
		kinds[m["kind"].(string)] = true
		if m["kind"] == "change" && m["manual"] != true {
			t.Errorf("manual edit must be flagged: %v", m)
		}
	}
	if !kinds["change"] || !kinds["remove"] || len(changes) != 2 {
		t.Fatalf("pending changes: %v", changes)
	}

	// Проверки входа.
	if code, _ := do(http.MethodPost, "tasks/apply", `{"keys":[]}`); code != 400 {
		t.Errorf("empty keys: %d", code)
	}
	if code, _ := do(http.MethodPost, "tasks/apply", `{"keys":["add:99"]}`); code != 400 {
		t.Errorf("unknown key: %d", code)
	}
	// DS решает: применить правку модели поверх своей.
	code, out := do(http.MethodPost, "tasks/apply", `{"keys":["change:`+guard.ID+`"]}`)
	if code != 200 || out["applied"] != float64(1) {
		t.Fatalf("apply: %d %v", code, out)
	}
	res, _ = loadWBSResult(ctx, pool, id)
	for _, x := range res.WBSTasks {
		if x.ID == guard.ID && x.EstimatedHours != 14 {
			t.Errorf("accepted change must set hours: %+v", x)
		}
	}
	est = out["estimate"].(map[string]any)
	if est["before"].(map[string]any)["fullHours"].(float64) != 40 {
		t.Errorf("before snapshot must not be overwritten: %v", est)
	}

	// Отметка DS «оценка проверена»: после применения можно, новое применение её сбрасывает.
	stReady, _ := loadMLDelivery(ctx, pool, id)
	stReady.DocsStatus = mldelivery.StatusApproved
	if err := saveMLDelivery(ctx, pool, id, stReady); err != nil {
		t.Fatal(err)
	}
	res, _ = loadWBSResult(ctx, pool, id)
	for i := range res.WBSTasks {
		if res.WBSTasks[i].MLRef != "" {
			res.WBSTasks[i].NormRisk = NormRiskConfirmed
		}
	}
	if err := saveProjectResultKeys(ctx, pool, id, map[string]any{"wbsTasks": res.WBSTasks}); err != nil {
		t.Fatal(err)
	}
	if code, out = do(http.MethodPost, "tasks/review", ``); code != 200 || out["state"].(map[string]any)["estimateReview"] == nil {
		t.Fatalf("review: %d %v", code, out)
	}
	if code, out = do(http.MethodPost, "tasks/unreview", ``); code != 200 || out["state"].(map[string]any)["estimateReview"] != nil {
		t.Fatalf("unreview: %d %v", code, out)
	}
	do(http.MethodPost, "tasks/review", ``)
	if st2, _ := loadMLDelivery(ctx, pool, id); st2.EstimateReview == nil {
		t.Fatal("review not saved")
	}
	// Без применённых DS-задач отметку ставить не к чему.
	var other string
	_ = pool.QueryRow(ctx, `INSERT INTO saved_projects (author, title, requirements, result) VALUES ('t@x','o','p','{}') RETURNING id`).Scan(&other)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, other) })
	rec := httptest.NewRecorder()
	h.handleMLDelivery(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("")), other, []string{other, "ml-delivery", "tasks/review"})
	if rec.Code != 409 {
		t.Errorf("review without applied DS tasks: %d", rec.Code)
	}
	// Без очереди постановка шага отвечает 503.
	if code, _ := do(http.MethodPost, "tasks", `{}`); code != 503 {
		t.Errorf("enqueue without job manager: %d", code)
	}
}

func TestMLDeliveryRemovesDuplicateDSTasks(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	hash := func(story, name, desc string, h float64, role string) string {
		return mldelivery.TaskHash(story, name, desc, h, role)
	}
	result := `{"wbsPhases":[{"id":"PH1","name":"MVP"}],"wbsEpics":[{"id":"E1","phaseId":"PH1","name":"Поиск"}],
		"wbsStories":[{"id":"S1","epicId":"E1","name":"Оценка"}],
		"wbsTasks":[
		 {"id":"TSK-0001","storyId":"S1","name":"Эталонный набор вопросов и ответов","description":"д","estimatedHours":80,"aiHours":80,"roleName":"ML-инженер","mlRef":"05 §3","mlHash":"` + hash("S1", "Эталонный набор вопросов и ответов", "д", 80, "ML-инженер") + `"},
		 {"id":"TSK-0002","storyId":"S1","name":"Создание эталонного набора","description":"д","estimatedHours":60,"aiHours":60,"roleName":"ML-инженер","mlRef":"05 §3","mlHash":"` + hash("S1", "Создание эталонного набора", "д", 60, "ML-инженер") + `"}]}`
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author, title, requirements, result) VALUES ('t@x','ds','prd',$1::jsonb) RETURNING id`, result).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	if err := saveMLDocs(ctx, pool, id, 1, []mldelivery.Doc{{Num: "05", Title: "Evaluation Plan", Markdown: "# 05\nнабор", GeneratedAt: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	if err := saveMLDelivery(ctx, pool, id, mldelivery.State{Version: 1, HasDS: true, DocsVersion: 1, DocsStatus: mldelivery.StatusApproved, Approval: &mldelivery.Approval{By: "ds@x"}}); err != nil {
		t.Fatal(err)
	}
	// Модель вернула обе задачи без изменений.
	answer := `{"tasks":[
		{"id":"TSK-0001","storyId":"S1","name":"Эталонный набор вопросов и ответов","description":"д","hours":80,"role":"ML-инженер","mlRef":"05 §3"},
		{"id":"TSK-0002","storyId":"S1","name":"Создание эталонного набора","description":"д","hours":60,"role":"ML-инженер","mlRef":"05 §3"}]}`
	set := &JobProcessorSet{Pool: pool, MLDeliveryLLM: func(context.Context, string, string, string) mldelivery.LLM { return &tasksFake{answer: answer} }}
	payload, _ := json.Marshal(mlDeliveryJobReq{ProjectID: id, Step: mlStepTasks})
	raw, _, err := set.mlDeliveryProcessor(ctx, &jobs.Job{ID: "j", Author: "ds@x", Payload: payload}, func(string, interface{}) {})
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if out["removedDuplicates"] != float64(1) || out["pending"] != float64(0) {
		t.Fatalf("job result: %v", out)
	}
	res, _ := loadWBSResult(ctx, pool, id)
	if len(res.WBSTasks) != 1 || res.WBSTasks[0].ID != "TSK-0001" {
		t.Fatalf("the newer duplicate must be gone: %+v", res.WBSTasks)
	}
	p, _ := loadMLProposal(ctx, pool, id)
	if p == nil || len(p.Removed) != 1 || p.Removed[0].Name != "Создание эталонного набора" {
		t.Fatalf("removed list: %+v", p)
	}
}
