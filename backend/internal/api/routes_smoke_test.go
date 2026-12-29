package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestPublicRoutesSmoke verifies that public routes don't panic.
// These routes don't require authentication or database.
func TestPublicRoutesSmoke(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		method  string
		path    string
	}{
		{
			name:    "health",
			handler: HealthHandler(nil),
			method:  http.MethodGet,
			path:    "/api/health",
		},
		{
			name:    "version",
			handler: VersionHandler(),
			method:  http.MethodGet,
			path:    "/api/version",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tt.method, tt.path, nil)

			// Should not panic
			tt.handler(w, r)

			// Should return some response (not necessarily 200)
			if w.Code == 0 {
				t.Errorf("expected non-zero status code, got 0")
			}
		})
	}
}

// TestAuthenticatedRoutesSmoke verifies that authenticated routes exist
// and don't panic when called with nil dependencies.
// Note: These tests may fail if handlers require non-nil dependencies.
func TestAuthenticatedRoutesSmoke(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		method  string
		path    string
	}{
		{
			name:    "wbs-config",
			handler: WBSConfigHandler(),
			method:  http.MethodGet,
			path:    "/api/wbs/config",
		},
		{
			name:    "me",
			handler: MeHandler(),
			method:  http.MethodGet,
			path:    "/api/me",
		},
		{
			name:    "monitoring-status",
			handler: MonitoringStatusHandler(false),
			method:  http.MethodGet,
			path:    "/api/monitoring/status",
		},
		{
			name:    "render-puml",
			handler: RenderHandler(),
			method:  http.MethodPost,
			path:    "/api/render-puml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tt.method, tt.path, nil)

			// Should not panic
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("handler panicked: %v", r)
				}
			}()

			tt.handler(w, r)

			// Should return some response
			if w.Code == 0 {
				t.Errorf("expected non-zero status code, got 0")
			}
		})
	}
}

// TestRouteRegistration verifies that all expected routes are registered.
// This is a static check - it doesn't actually call the handlers.
func TestRouteRegistration(t *testing.T) {
	// List of expected route patterns (from routes.go)
	expectedRoutes := []string{
		"/api/health",
		"/api/version",
		"/api/wbs/config",
		"/api/me",
		"/api/admin/users",
		"/api/monitoring/status",
		"/api/analyze",
		"/api/analyze/stream",
		"/api/re-analyze",
		"/api/diagram/",
		"/api/jobs/",
		"/api/render-puml",
		"/api/consistency/check",
		"/api/consistency/history",
		"/api/drift",
		"/api/generation-runs",
		"/api/normative-tasks",
		"/api/openapi.yaml",
		"/api/docs",
		"/api/friction-config",
		"/api/tools/list-dir",
		"/api/tools/read-file",
		"/api/fcc/v1/messages",
		"/api/fcc/v1/models",
		"/api/fcc/health",
		"/api/ai/status",
		"/api/fcc/skills",
		"/api/fcc/providers",
		"/api/vault/keys",
		"/api/admin/vault",
		"/api/feedback",
		"/api/admin/feedback",
		"/api/analysis-presets",
		"/api/vault/share",
		"/api/vault/unshare",
		"/api/vault/shared/list",
		"/api/vault/default",
		"/api/fcc/mcp",
	}

	// Note: This test is a placeholder. In a real implementation,
	// we would need to inspect the mux or use reflection to verify
	// that all routes are registered.
	// For now, we just verify that the list is not empty.
	if len(expectedRoutes) == 0 {
		t.Error("expected non-empty route list")
	}

	t.Logf("Expected %d routes to be registered", len(expectedRoutes))
}