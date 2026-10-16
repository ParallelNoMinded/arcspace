package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arcspace/backend/internal/auth"
)

func onboardingReq(method, body, email string) *http.Request {
	r := httptest.NewRequest(method, "/api/me/onboarding", strings.NewReader(body))
	if email == "" {
		return r
	}
	return r.WithContext(auth.WithIdentity(r.Context(), email, auth.RoleDeveloper))
}

func TestOnboarding_Validation(t *testing.T) {
	h := OnboardingHandler(nil)
	rec := httptest.NewRecorder()
	h(rec, onboardingReq(http.MethodGet, "", ""))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no identity: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h(rec, onboardingReq(http.MethodPost, `{"version":0}`, "a@raftds.com"))
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale version: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h(rec, onboardingReq(http.MethodPost, `nope`, "a@raftds.com"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json: %d", rec.Code)
	}
}

// TestOnboarding_RoundTrip — новый пользователь не прошёл, после отметки прошёл (с БД).
func TestOnboarding_RoundTrip(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	_, _ = pool.Exec(t.Context(), `DELETE FROM user_onboarding WHERE email='onb@raftds.com'`)
	h := OnboardingHandler(pool)
	get := func() onboardingStatus {
		rec := httptest.NewRecorder()
		h(rec, onboardingReq(http.MethodGet, "", "Onb@Raftds.com"))
		var st onboardingStatus
		_ = json.Unmarshal(rec.Body.Bytes(), &st)
		return st
	}
	if st := get(); st.Completed || st.Current != OnboardingVersion || st.CompletedAt != nil {
		t.Fatalf("new user: %+v", st)
	}
	rec := httptest.NewRecorder()
	h(rec, onboardingReq(http.MethodPost, fmt.Sprintf(`{"version":%d}`, OnboardingVersion), "onb@raftds.com"))
	if rec.Code != 200 {
		t.Fatalf("complete: %d %s", rec.Code, rec.Body.String())
	}
	if st := get(); !st.Completed || st.Version != OnboardingVersion || st.CompletedAt == nil {
		t.Fatalf("after: %+v", st)
	}
	// Старая версия в БД — тур снова обязателен.
	_, _ = pool.Exec(t.Context(), `UPDATE user_onboarding SET version=$1 WHERE email='onb@raftds.com'`, OnboardingVersion-1)
	if st := get(); st.Completed {
		t.Fatalf("stale version must require tour: %+v", st)
	}
	_, _ = pool.Exec(t.Context(), `DELETE FROM user_onboarding WHERE email='onb@raftds.com'`)
}
