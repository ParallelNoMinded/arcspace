package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"arcspace/backend/internal/auth"
)

func TestParseAccessEmails(t *testing.T) {
	got := ParseAccessEmails([]string{
		"  Ivan@Raftds.Com ",
		"a@x.ru,b@y.ru;c@z.ru\n d@w.ru",
		"a@x.ru",      // дубль
		"not-an-email", // мусор
		"",
	})
	want := []string{"ivan@raftds.com", "a@x.ru", "b@y.ru", "c@z.ru", "d@w.ru"}
	if !slices.Equal(got, want) {
		t.Errorf("ParseAccessEmails = %v, want %v", got, want)
	}

	if got := ParseAccessEmails(nil); len(got) != 0 {
		t.Errorf("nil input = %v, want empty", got)
	}
}

func TestGrafanaAuthHandler(t *testing.T) {
	cases := map[auth.Role]string{
		auth.RoleAdmin:     "Admin",
		auth.RoleDeveloper: "Viewer",
		"":                 "Viewer",
	}
	for role, want := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/internal/grafana-auth/grafana/api/ds/query", nil)
		req = req.WithContext(auth.WithIdentity(context.Background(), "u@raftds.com", role))
		rec := httptest.NewRecorder()
		GrafanaAuthHandler()(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("role %q: status %d, want 200", role, rec.Code)
		}
		if got := rec.Header().Get(HeaderGrafanaRole); got != want {
			t.Errorf("role %q: %s = %q, want %q", role, HeaderGrafanaRole, got, want)
		}
	}
}
