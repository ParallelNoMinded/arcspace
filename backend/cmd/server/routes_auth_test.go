package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"arcspace/backend/internal/auth"
)

func TestCheckRoleRWAllowsDeveloperToReadButNotConfigure(t *testing.T) {
	handler := checkRoleRW(auth.RoleDeveloper, auth.RoleAdmin, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	for _, tc := range []struct {
		name   string
		method string
		role   auth.Role
		want   int
	}{
		{name: "developer reads configuration", method: http.MethodGet, role: auth.RoleDeveloper, want: http.StatusNoContent},
		{name: "developer cannot change configuration", method: http.MethodPost, role: auth.RoleDeveloper, want: http.StatusForbidden},
		{name: "admin changes configuration", method: http.MethodPost, role: auth.RoleAdmin, want: http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/api/fcc/providers", nil)
			req = req.WithContext(auth.WithIdentity(req.Context(), "user@example.test", tc.role))
			rr := httptest.NewRecorder()

			handler(rr, req)
			if rr.Code != tc.want {
				t.Fatalf("status = %d, want %d", rr.Code, tc.want)
			}
		})
	}
}
