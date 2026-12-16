package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Прокси модели Hermes: токен ArcSpace, подмена ключа на глобальный ключ
// OpenRouter, путь /hermes-llm/v1/... → <base>/..., стриминг ответа.
func TestHermesLLMProxy(t *testing.T) {
	var gotAuth, gotPath, gotBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[]}\n\n"))
		w.(http.Flusher).Flush()
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	t.Cleanup(upstream.Close)

	key, model := "sk-or-global", ""
	p := &HermesLLMProxy{Token: "tok", Upstream: func(context.Context) HermesUpstream {
		return HermesUpstream{BaseURL: upstream.URL + "/api/v1", Key: key, Source: "test", Model: model}
	}}
	srv := httptest.NewServer(p.Handler())
	t.Cleanup(srv.Close)

	post := func(auth, path string) (*http.Response, string) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(`{"model":"anthropic/claude-sonnet-5.5","stream":true}`))
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}

	if resp, _ := post("wrong", "/hermes-llm/v1/chat/completions"); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("wrong token: %d", resp.StatusCode)
	}
	resp, body := post("tok", "/hermes-llm/v1/chat/completions")
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "[DONE]") {
		t.Fatalf("proxy: %d %s", resp.StatusCode, body)
	}
	if gotAuth != "Bearer sk-or-global" || gotPath != "/api/v1/chat/completions" || !strings.Contains(gotBody, "claude-sonnet-5.5") {
		t.Errorf("upstream got auth=%q path=%q body=%q", gotAuth, gotPath, gotBody)
	}

	// Провайдер задан явно — в запросе его модель вместо модели Hermes.
	model = "claude-haiku-5-5"
	if resp, _ := post("tok", "/hermes-llm/v1/chat/completions"); resp.StatusCode != http.StatusOK ||
		!strings.Contains(gotBody, `"model":"claude-haiku-5-5"`) || strings.Contains(gotBody, "sonnet") || !strings.Contains(gotBody, `"stream":true`) {
		t.Errorf("model override: %d %s", resp.StatusCode, gotBody)
	}
	model = ""

	// Отказ OpenRouter доходит до клиента без изменений.
	upstream.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"bad model"}}`))
	})
	if resp, body := post("tok", "/hermes-llm/v1/chat/completions"); resp.StatusCode != http.StatusBadRequest || body != `{"error":{"message":"bad model"}}` {
		t.Errorf("upstream error passthrough: %d %s", resp.StatusCode, body)
	}

	key = ""
	if resp, body := post("tok", "/hermes-llm/v1/chat/completions"); resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "ключ модели") {
		t.Errorf("no key: %d %s", resp.StatusCode, body)
	}
	if h := (&HermesLLMProxy{Upstream: p.Upstream}).Handler(); h == nil {
		t.Fatal("nil handler")
	} else {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/hermes-llm/v1/chat/completions", nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("without token proxy must be off: %d", rec.Code)
		}
	}
}

func TestDiagramLLMProxy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer shared" || r.Header.Get("X-Title") != "ArcSpace Diagrams" {
			t.Error("unexpected upstream path or credentials")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	proxy := HermesLLMProxy{Token: "internal", Upstream: func(context.Context) HermesUpstream {
		return HermesUpstream{BaseURL: upstream.URL + "/api/v1", Key: "shared"}
	}}
	mux := http.NewServeMux()
	proxy.RegisterDiagrams(mux)
	for _, tc := range []struct {
		path, token string
		want        int
	}{
		{"/chat/completions", "Bearer external", 401},
		{"/chat/completions", "internal", 401},
		{"/chat/completions", "Bearer internal", 204},
		{"/models", "Bearer internal", 404},
	} {
		req := httptest.NewRequest(http.MethodPost, DiagramsLLMPrefix+tc.path, strings.NewReader(`{"model":"test"}`))
		req.Header.Set("Authorization", tc.token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("%s: got %d want %d", tc.path, w.Code, tc.want)
		}
	}
}
