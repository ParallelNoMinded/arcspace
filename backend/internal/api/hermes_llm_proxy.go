package api

import (
	"bytes"
	"context"
	"crypto/subtle"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// Прокси модели для Hermes (ADR-034): Hermes обращается к LLM не напрямую в
// OpenRouter, а через ArcSpace — POST /hermes-llm/v1/chat/completions и т.п.
// с Bearer ARCSPACE_MCP_TOKEN. ArcSpace подставляет глобальный ключ OpenRouter
// (тот же, что для генерации схем: хранилище ключей → настройки провайдера →
// OPENROUTER_API_KEY) и проксирует запрос как есть, включая стриминг. Ключ
// OpenRouter в Hermes не попадает, смена ключа в ArcSpace действует сразу.

const HermesLLMPrefix = "/hermes-llm/v1"

type hermesUpstreamKey struct{}

type hermesUpstream struct {
	base *url.URL
	key  string
}

// HermesLLMProxy — зависимости прокси.
type HermesLLMProxy struct {
	Token string
	// Upstream — базовый URL OpenRouter (…/api/v1) и ключ на момент запроса.
	Upstream func(ctx context.Context) (baseURL, apiKey string)
}

// Handler — HTTP-обработчик; без токена прокси выключен (404).
func (p *HermesLLMProxy) Handler() http.Handler {
	if p.Token == "" || p.Upstream == nil {
		return http.NotFoundHandler()
	}
	rp := &httputil.ReverseProxy{
		// Стриминг ответа модели (SSE) — без буферизации.
		FlushInterval: -1,
		Rewrite: func(r *httputil.ProxyRequest) {
			up := r.In.Context().Value(hermesUpstreamKey{}).(hermesUpstream)
			r.SetURL(up.base)
			r.Out.URL.Path = strings.TrimRight(up.base.Path, "/") + strings.TrimPrefix(r.In.URL.Path, HermesLLMPrefix)
			r.Out.URL.RawPath = ""
			r.Out.Header.Set("Authorization", "Bearer "+up.key)
			r.Out.Header.Set("X-Title", "ArcSpace Hermes")
		},
		// Отказы OpenRouter — в лог с началом тела ответа (тело клиенту не меняется).
		ModifyResponse: func(resp *http.Response) error {
			if resp.StatusCode >= 400 {
				head, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
				resp.Body = struct {
					io.Reader
					io.Closer
				}{io.MultiReader(bytes.NewReader(head), resp.Body), resp.Body}
				slog.Warn("hermes llm upstream error", "path", resp.Request.URL.Path, "status", resp.StatusCode, "body", strings.TrimSpace(string(head)))
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.Warn("hermes llm proxy", "path", r.URL.Path, "error", err)
			JSONError(w, "upstream unavailable", http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(p.Token)) != 1 {
			JSONError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if !strings.HasPrefix(r.URL.Path, HermesLLMPrefix+"/") {
			JSONError(w, "not found", http.StatusNotFound)
			return
		}
		baseURL, key := p.Upstream(r.Context())
		base, err := url.Parse(baseURL)
		if err != nil || base.Host == "" || key == "" {
			JSONError(w, "ключ OpenRouter не настроен в ArcSpace (хранилище ключей или OPENROUTER_API_KEY)", http.StatusServiceUnavailable)
			return
		}
		ctx := context.WithValue(r.Context(), hermesUpstreamKey{}, hermesUpstream{base: base, key: key})
		rp.ServeHTTP(w, r.WithContext(ctx))
	})
}
