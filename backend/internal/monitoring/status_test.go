package monitoring

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestURLComponentStates(t *testing.T) {
	ctx := context.Background()
	t.Setenv("GRAFANA_URL", "")
	c := URLComponent(ctx, "grafana", "Grafana", "GRAFANA_URL", "/api/health", "Обзор", "grafana")
	if c.State != StateNotConfigured || !strings.Contains(c.Detail, "GRAFANA_URL") || !strings.Contains(c.Fix, "docker compose") {
		t.Fatalf("not configured: %+v", c)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/health" {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Setenv("GRAFANA_URL", srv.URL+"/")
	if c = URLComponent(ctx, "grafana", "Grafana", "GRAFANA_URL", "/api/health", "Обзор", "grafana"); c.State != StateOK {
		t.Fatalf("ok: %+v", c)
	}

	srv.Close()
	c = URLComponent(ctx, "grafana", "Grafana", "GRAFANA_URL", "/api/health", "Обзор", "grafana")
	if c.State != StateUnreachable || !strings.Contains(c.Detail, "не отвечает") || !strings.Contains(c.Fix, "ps grafana") {
		t.Fatalf("unreachable: %+v", c)
	}

	comps := CheckObservability(ctx, true)
	if len(comps) != 5 || comps[4].ID != "builtin" || comps[4].State != StateOK {
		t.Fatalf("components: %+v", comps)
	}
}

// Внутренний адрес (_INTERNAL_URL) используется для проверки, если задан.
func TestURLComponentInternalURL(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	t.Setenv("GRAFANA_URL", "https://public.example.com")
	t.Setenv("GRAFANA_INTERNAL_URL", srv.URL)
	c := URLComponent(ctx, "grafana", "Grafana", "GRAFANA_URL", "/api/health", "Обзор", "grafana")
	if c.State != StateOK {
		t.Fatalf("internal url must be probed: %+v", c)
	}
	// Detail — публичный адрес.
	if c.Detail != "https://public.example.com" {
		t.Errorf("detail = %q, want public url", c.Detail)
	}
}

// Без базы встроенный мониторинг — not_configured.
func TestCheckObservabilityNoBuiltin(t *testing.T) {
	comps := CheckObservability(context.Background(), false)
	if len(comps) != 5 {
		t.Fatalf("components = %d, want 5", len(comps))
	}
	if comps[4].State != StateNotConfigured {
		t.Errorf("builtin without db = %q, want not_configured", comps[4].State)
	}
}

// HTTP 500 считается недоступностью.
func TestProbeHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	if err := probeHTTP(context.Background(), srv.URL); err == nil {
		t.Error("HTTP 500 must be an error")
	}
}

// HTTP 404 — сервис отвечает (не ошибка).
func TestProbeHTTP404IsOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	if err := probeHTTP(context.Background(), srv.URL); err != nil {
		t.Errorf("HTTP 404 must not be an error: %v", err)
	}
}

// probeTCP: закрытый порт — ошибка.
func TestProbeTCPClosed(t *testing.T) {
	if err := probeTCP("127.0.0.1:1"); err == nil {
		t.Error("closed port must be an error")
	}
}
