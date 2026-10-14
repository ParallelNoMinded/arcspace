package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arcspace/backend/internal/auth"
)

var tinyPNG = "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nrest"))

func feedbackReq(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	return r.WithContext(auth.WithIdentity(r.Context(), "Dev@Raftds.com", auth.RoleDeveloper))
}

func TestDecodeScreenshot(t *testing.T) {
	if b, typ, err := decodeScreenshot(""); err != nil || b != nil || typ != "" {
		t.Fatalf("empty: %v %v %q", b, err, typ)
	}
	if _, typ, err := decodeScreenshot(tinyPNG); err != nil || typ != "image/png" {
		t.Fatalf("png: %v %q", err, typ)
	}
	bad := []string{
		"data:image/gif;base64,R0lGOD",
		"data:image/png,abc",
		"data:image/png;base64,!!!",
		"data:image/jpeg;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n")),
		"data:image/png;base64," + strings.Repeat("A", feedbackMaxScreenshot/3*4+100),
	}
	for i, s := range bad {
		if _, _, err := decodeScreenshot(s); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

// TestFeedbackSubmit_Validation — ошибки тела отсекаются до обращения к БД.
func TestFeedbackSubmit_Validation(t *testing.T) {
	h := FeedbackSubmitHandler(nil)
	cases := []string{
		`{"kind":"other","text":"x"}`,
		`{"kind":"idea","text":"   "}`,
		`{"kind":"bug","text":"` + strings.Repeat("я", feedbackMaxText+1) + `"}`,
		`{"kind":"ux","text":"ok","screenshot":"data:text/html;base64,PGI+"}`,
		`not json`,
	}
	for i, body := range cases {
		rec := httptest.NewRecorder()
		h(rec, feedbackReq(http.MethodPost, "/api/feedback", body))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("case %d: status %d, want 400", i, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/api/feedback", strings.NewReader(`{"kind":"idea","text":"x"}`)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no identity: status %d, want 401", rec.Code)
	}
}

func TestAdminFeedback_Validation(t *testing.T) {
	h := AdminFeedbackHandler(nil)
	rec := httptest.NewRecorder()
	h(rec, feedbackReq(http.MethodGet, "/api/admin/feedback?status=bogus", ""))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad status filter: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h(rec, feedbackReq(http.MethodPatch, "/api/admin/feedback/x", `{"status":"bogus"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad status patch: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h(rec, feedbackReq(http.MethodPatch, "/api/admin/feedback/x", `{}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty patch: %d", rec.Code)
	}
	for _, body := range []string{`{"area":"kitchen"}`, `{"priority":"p0"}`} {
		rec = httptest.NewRecorder()
		h(rec, feedbackReq(http.MethodPatch, "/api/admin/feedback/x", body))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d", body, rec.Code)
		}
	}
}

// TestFeedback_RoundTrip — отправка, список, скриншот, смена статуса (с БД).
func TestFeedback_RoundTrip(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	_, _ = pool.Exec(t.Context(), `DELETE FROM feedback WHERE author = 'dev@raftds.com'`)

	submit := FeedbackSubmitHandler(pool)
	admin := AdminFeedbackHandler(pool)

	rec := httptest.NewRecorder()
	submit(rec, feedbackReq(http.MethodPost, "/api/feedback",
		fmt.Sprintf(`{"kind":"bug","text":" Кнопка не работает ","page":"/p/1","projectId":"p1","projectTitle":"Демо","screenshot":%q}`, tinyPNG)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit: %d %s", rec.Code, rec.Body.String())
	}
	var created struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	rec = httptest.NewRecorder()
	admin(rec, feedbackReq(http.MethodGet, "/api/admin/feedback?status=new", ""))
	var list struct {
		Items  []Feedback
		Counts map[string]int
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != 200 {
		t.Fatalf("list: %d %v", rec.Code, err)
	}
	var got *Feedback
	for i := range list.Items {
		if list.Items[i].ID == created.ID {
			got = &list.Items[i]
		}
	}
	if got == nil || got.Author != "dev@raftds.com" || got.Text != "Кнопка не работает" || !got.HasScreenshot || got.ProjectTitle != "Демо" {
		t.Fatalf("item: %+v", got)
	}
	if list.Counts["new"] < 1 {
		t.Fatalf("counts: %v", list.Counts)
	}

	rec = httptest.NewRecorder()
	admin(rec, feedbackReq(http.MethodGet, "/api/admin/feedback/"+created.ID+"/screenshot", ""))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("screenshot: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	admin(rec, feedbackReq(http.MethodPatch, "/api/admin/feedback/"+created.ID, `{"status":"in_progress","note":"берём"}`))
	var upd Feedback
	_ = json.Unmarshal(rec.Body.Bytes(), &upd)
	if rec.Code != 200 || upd.Status != "in_progress" || upd.AdminNote != "берём" || upd.UpdatedBy != "dev@raftds.com" {
		t.Fatalf("patch: %d %+v", rec.Code, upd)
	}

	// Автор видит своё обращение и статус, но не заметку админа.
	rec = httptest.NewRecorder()
	submit(rec, feedbackReq(http.MethodGet, "/api/feedback", ""))
	var mine struct{ Items []Feedback }
	_ = json.Unmarshal(rec.Body.Bytes(), &mine)
	if rec.Code != 200 || len(mine.Items) != 1 || mine.Items[0].ID != created.ID ||
		mine.Items[0].Status != "in_progress" || mine.Items[0].AdminNote != "" {
		t.Fatalf("mine: %d %+v", rec.Code, mine.Items)
	}

	// Сортировка входящих: раздел, приоритет, исполнитель, перенос в бэклог.
	rec = httptest.NewRecorder()
	admin(rec, feedbackReq(http.MethodPatch, "/api/admin/feedback/"+created.ID,
		`{"status":"backlog","area":"schemas","priority":"high","assignee":" Lead@Raftds.com "}`))
	upd = Feedback{}
	_ = json.Unmarshal(rec.Body.Bytes(), &upd)
	if rec.Code != 200 || upd.Status != "backlog" || upd.Area != "schemas" || upd.Priority != "high" ||
		upd.Assignee != "lead@raftds.com" || upd.AdminNote != "берём" {
		t.Fatalf("triage: %d %+v", rec.Code, upd)
	}

	rec = httptest.NewRecorder()
	admin(rec, feedbackReq(http.MethodPatch, "/api/admin/feedback/00000000-0000-0000-0000-000000000000", `{"status":"done"}`))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing: %d", rec.Code)
	}
	_, _ = pool.Exec(t.Context(), `DELETE FROM feedback WHERE author = 'dev@raftds.com'`)
}
