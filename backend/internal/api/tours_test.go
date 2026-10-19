package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arcspace/backend/internal/auth"
)

func toursReq(method, body, email string) *http.Request {
	r := httptest.NewRequest(method, "/api/me/tours", strings.NewReader(body))
	if email == "" {
		return r
	}
	return r.WithContext(auth.WithIdentity(r.Context(), email, auth.RoleDeveloper))
}

func TestTours_Validation(t *testing.T) {
	h := ToursHandler(nil)
	rec := httptest.NewRecorder()
	h(rec, toursReq(http.MethodGet, "", ""))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no identity: %d", rec.Code)
	}
	for _, body := range []string{`nope`, `{"tour":"intro","version":0}`, `{"tour":"Intro","version":1}`, `{"tour":"","version":1}`, `{"tour":"a b","version":1}`} {
		rec = httptest.NewRecorder()
		h(rec, toursReq(http.MethodPost, body, "a@raftds.com"))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, rec.Code)
		}
	}
}

// TestTours_RoundTrip — отметки туров по пользователю; версия не понижается (с БД).
func TestTours_RoundTrip(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	_, _ = pool.Exec(t.Context(), `DELETE FROM user_tours WHERE email IN ('t1@raftds.com','t2@raftds.com')`)
	h := ToursHandler(pool)
	get := func(email string) map[string]tourMark {
		rec := httptest.NewRecorder()
		h(rec, toursReq(http.MethodGet, "", email))
		var out struct{ Tours map[string]tourMark }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Tours
	}
	post := func(email, body string) int {
		rec := httptest.NewRecorder()
		h(rec, toursReq(http.MethodPost, body, email))
		return rec.Code
	}
	if got := get("t1@raftds.com"); len(got) != 0 {
		t.Fatalf("new user: %v", got)
	}
	if post("T1@raftds.com", `{"tour":"intro","version":2}`) != 200 || post("t1@raftds.com", `{"tour":"schemas","version":1}`) != 200 {
		t.Fatal("post failed")
	}
	post("t1@raftds.com", `{"tour":"intro","version":1}`)
	got := get("t1@raftds.com")
	if len(got) != 2 || got["intro"].Version != 2 || got["schemas"].Version != 1 || got["intro"].CompletedAt.IsZero() {
		t.Fatalf("t1: %+v", got)
	}
	if other := get("t2@raftds.com"); len(other) != 0 {
		t.Fatalf("t2 must be empty: %v", other)
	}
	_, _ = pool.Exec(t.Context(), `DELETE FROM user_tours WHERE email IN ('t1@raftds.com','t2@raftds.com')`)
}
