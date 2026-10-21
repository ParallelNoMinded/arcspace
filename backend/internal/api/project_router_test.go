package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"arcspace/backend/internal/auth"
)

func TestProjectHandlerRejectsWBSForDeveloper(t *testing.T) {
	h := &ProjectHandler{}
	req := httptest.NewRequest(http.MethodGet, "/api/projects/00000000-0000-0000-0000-000000000001/wbs-flat", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), "developer@example.test", auth.RoleDeveloper))
	res := httptest.NewRecorder()

	h.ServeHTTP(res, req)

	if res.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusForbidden)
	}
}
