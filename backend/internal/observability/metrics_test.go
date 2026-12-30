package observability

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

// TestNewMetrics verifies that metrics are created and registered correctly.
func TestNewMetrics(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)

	if m == nil {
		t.Fatal("expected non-nil metrics")
	}
	if m.HTTPDuration == nil {
		t.Error("expected non-nil HTTPDuration")
	}
	if m.HTTPRequests == nil {
		t.Error("expected non-nil HTTPRequests")
	}
	if m.JobsEnqueued == nil {
		t.Error("expected non-nil JobsEnqueued")
	}
	if m.AICost == nil {
		t.Error("expected non-nil AICost")
	}
}

// TestMetricsRecording verifies that metrics can be recorded without panic.
func TestMetricsRecording(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)

	// Record HTTP metrics
	m.HTTPDuration.WithLabelValues("/api/test", "GET", "200").Observe(0.1)
	m.HTTPRequests.WithLabelValues("/api/test", "GET", "200").Inc()

	// Record job metrics
	m.JobsEnqueued.WithLabelValues("analysis").Inc()
	m.JobsFinished.WithLabelValues("analysis", "success").Inc()
	m.JobDuration.WithLabelValues("analysis").Observe(1.5)

	// Record AI metrics
	m.AIRequests.WithLabelValues("openai", "gpt-4", "success").Inc()
	m.AIDuration.WithLabelValues("openai", "gpt-4").Observe(2.0)
	m.AITokens.WithLabelValues("openai", "gpt-4", "input").Add(100)
	m.AICost.WithLabelValues("openai", "gpt-4", "chat", "USD").Add(0.05)

	// Record drift and alert metrics
	m.DriftFindings.WithLabelValues("breaking", "api").Set(3)
	m.AlertsFiring.WithLabelValues("warning").Set(1)

	t.Log("all metrics recorded successfully")
}

// TestStartMetricsServer verifies that metrics server can be started and stopped.
func TestStartMetricsServer(t *testing.T) {
	rt := &Runtime{
		Registry: prometheus.NewRegistry(),
	}
	rt.Metrics = NewMetrics(rt.Registry)

	// Start server on random port
	srv := rt.StartMetricsServer(":0")
	if srv == nil {
		t.Fatal("expected non-nil server")
	}

	// Give server time to start
	// Note: In real test, we'd wait for server to be ready
	// For now, just verify it doesn't panic

	// Stop server
	if err := srv.Close(); err != nil {
		t.Errorf("failed to close server: %v", err)
	}
}

// TestStartMetricsServerOff verifies that server is not started when addr is "off".
func TestStartMetricsServerOff(t *testing.T) {
	rt := &Runtime{
		Registry: prometheus.NewRegistry(),
	}
	rt.Metrics = NewMetrics(rt.Registry)

	srv := rt.StartMetricsServer("off")
	if srv != nil {
		t.Error("expected nil server when addr is 'off'")
	}

	srv = rt.StartMetricsServer("")
	if srv != nil {
		t.Error("expected nil server when addr is empty")
	}
}

// TestWrapHTTP verifies that WrapHTTP doesn't panic.
func TestWrapHTTP(t *testing.T) {
	rt := &Runtime{
		Registry: prometheus.NewRegistry(),
	}
	rt.Metrics = NewMetrics(rt.Registry)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	wrapped := rt.WrapHTTP(handler)
	if wrapped == nil {
		t.Fatal("expected non-nil wrapped handler")
	}

	req := httptest.NewRequest("GET", "/api/test", nil)
	w := httptest.NewRecorder()

	// Should not panic
	wrapped.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
}