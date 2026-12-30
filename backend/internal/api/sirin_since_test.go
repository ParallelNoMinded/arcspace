package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/sirin"
)

func TestParseSirinSince(t *testing.T) {
	now := time.Date(2026, 10, 14, 9, 0, 0, 0, time.UTC)
	if d, err := sirin.ParseSince(" 2026-08-01 ", now); err != nil || d.Format("2006-01-02") != "2026-08-01" {
		t.Fatalf("valid: %v %v", d, err)
	}
	for _, bad := range []string{"01.08.2026", "2019-12-31", "2026-10-15", ""} {
		if _, err := sirin.ParseSince(bad, now); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func sirinReq(method, path, body, email string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	return r.WithContext(auth.WithIdentity(r.Context(), email, auth.RoleDeveloper))
}

// TestSirinUserSince — личная дата: синхронизация и список у пользователя с его
// даты, у остальных — с общей (с БД).
func TestSirinUserSince(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := t.Context()
	_, _ = pool.Exec(ctx, `DELETE FROM sirin_documents WHERE document_id LIKE 'us-%'`)
	_, _ = pool.Exec(ctx, `DELETE FROM sirin_user_since WHERE email IN ('a@raftds.com','b@raftds.com')`)

	srv := fakeOutline(t, []map[string]any{
		sirinDoc("us-new", "PRD: Новый", "2026-10-10T12:00:00Z", nil),
		sirinDoc("us-old", "PRD: Летний", "2026-08-15T12:00:00Z", nil),
	})
	t.Setenv("SALESWIKI_URL", srv.URL)
	t.Setenv("SALESWIKI_API_TOKEN", "ol_test")
	t.Setenv("SIRIN_SYNC_SINCE", "2026-09-06")
	h := SirinHandler(pool)

	call := func(method, path, body, email string, out any) int {
		rec := httptest.NewRecorder()
		h(rec, sirinReq(method, path, body, email))
		if out != nil {
			_ = json.Unmarshal(rec.Body.Bytes(), out)
		}
		return rec.Code
	}
	docIDs := func(email string) string {
		var l struct {
			Since     string
			Documents []SirinDocument
		}
		call(http.MethodGet, "/api/sirin/documents", "", email, &l)
		var ids []string
		for _, d := range l.Documents {
			if strings.HasPrefix(d.DocumentID, "us-") {
				ids = append(ids, d.DocumentID)
			}
		}
		return l.Since + ":" + strings.Join(ids, ",")
	}

	if code := call(http.MethodPut, "/api/sirin/since", `{"since":"2030-01-01"}`, "a@raftds.com", nil); code != http.StatusBadRequest {
		t.Fatalf("future date: %d", code)
	}
	var st map[string]any
	if code := call(http.MethodPut, "/api/sirin/since", `{"since":"2026-08-01"}`, "a@raftds.com", &st); code != 200 || st["userSince"] != "2026-08-01" || st["since"] != "2026-08-01" || st["defaultSince"] != "2026-09-06" {
		t.Fatalf("put since: %d %v", code, st)
	}
	var res SirinSyncResult
	if code := call(http.MethodPost, "/api/sirin/sync", "", "a@raftds.com", &res); code != 200 || res.Since != "2026-08-01" || res.Created < 2 {
		t.Fatalf("sync a: %d %+v", code, res)
	}
	if got := docIDs("a@raftds.com"); got != "2026-08-01:us-new,us-old" {
		t.Errorf("a list: %s", got)
	}
	if got := docIDs("b@raftds.com"); got != "2026-09-06:us-new" {
		t.Errorf("b list: %s", got)
	}
	call(http.MethodGet, "/api/sirin", "", "b@raftds.com", &st)
	if st["userSince"] != nil || st["since"] != "2026-09-06" {
		t.Errorf("b status: %v", st)
	}

	// Сброс — снова общая дата.
	if code := call(http.MethodPut, "/api/sirin/since", `{"since":""}`, "a@raftds.com", &st); code != 200 || st["userSince"] != nil {
		t.Fatalf("reset: %d %v", code, st)
	}
	if got := docIDs("a@raftds.com"); got != "2026-09-06:us-new" {
		t.Errorf("a after reset: %s", got)
	}
	_, _ = pool.Exec(ctx, `DELETE FROM sirin_documents WHERE document_id LIKE 'us-%'`)
}
