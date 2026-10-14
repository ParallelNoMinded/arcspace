package api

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
	c := urlComponent(ctx, "grafana", "Grafana", "GRAFANA_URL", "/api/health", "Обзор", "grafana")
	if c.State != stateNotConfigured || !strings.Contains(c.Detail, "GRAFANA_URL") || !strings.Contains(c.Fix, "docker compose") {
		t.Fatalf("not configured: %+v", c)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/health" {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Setenv("GRAFANA_URL", srv.URL+"/")
	if c = urlComponent(ctx, "grafana", "Grafana", "GRAFANA_URL", "/api/health", "Обзор", "grafana"); c.State != stateOK {
		t.Fatalf("ok: %+v", c)
	}

	srv.Close()
	c = urlComponent(ctx, "grafana", "Grafana", "GRAFANA_URL", "/api/health", "Обзор", "grafana")
	if c.State != stateUnreachable || !strings.Contains(c.Detail, "не отвечает") || !strings.Contains(c.Fix, "ps grafana") {
		t.Fatalf("unreachable: %+v", c)
	}

	comps := checkObservability(ctx, true)
	if len(comps) != 5 || comps[4].ID != "builtin" || comps[4].State != stateOK {
		t.Fatalf("components: %+v", comps)
	}
}
