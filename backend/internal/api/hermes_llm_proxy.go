package api

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
)

// Прокси модели для Hermes (ADR-034): Hermes обращается к LLM не напрямую в
// OpenRouter, а через ArcSpace — POST /hermes-llm/v1/chat/completions и т.п.
// с Bearer ARCSPACE_MCP_TOKEN. ArcSpace подставляет ключ и модель группы
// «Hermes» из администрирования (ADR-036), без назначения — глобальный
// openrouter (хранилище ключей → настройки провайдера → OPENROUTER_API_KEY) и
// модель, выбранную Hermes, и проксирует запрос, включая стриминг.
// Ключ в Hermes не попадает, смена ключа в ArcSpace действует сразу.

const HermesLLMPrefix = "/hermes-llm/v1"

type hermesUpstreamKey struct{}

// HermesUpstream — куда и с каким ключом проксировать запросы модели Hermes.
type HermesUpstream struct {
	BaseURL string
	Key     string
	Source  string // откуда ключ — для логов
	Model   string // модель провайдера; пусто — модель из запроса Hermes
}

var hermesModelResolver func(ctx context.Context) string

// SetHermesModelResolver — модель, назначенная группе «Hermes» (ADR-036),
// для задач Runs API и сведений о генерации.
func SetHermesModelResolver(f func(ctx context.Context) string) { hermesModelResolver = f }

// hermesModel — модель Hermes: назначенная в администрировании или HERMES_MODEL.
func hermesModel(ctx context.Context) string {
	if hermesModelResolver != nil {
		if m := strings.TrimSpace(hermesModelResolver(ctx)); m != "" {
			return m
		}
	}
	return HermesConfigFromEnv().Model
}

// keyHint — последние символы ключа для логов (сам ключ не пишем).
func keyHint(key string) string {
	if len(key) <= 4 {
		return "…"
	}
	return "…" + key[len(key)-4:]
}

// withModel — тело запроса с моделью провайдера вместо модели Hermes.
func withModel(body []byte, model string) []byte {
	var m map[string]json.RawMessage
	if model == "" || json.Unmarshal(body, &m) != nil {
		return body
	}
	if _, ok := m["model"]; !ok {
		return body
	}
	m["model"], _ = json.Marshal(model)
	out, err := json.Marshal(m)
	if err != nil {
		return body
	}
	return out
}

type hermesUpstream struct {
	base   *url.URL
	key    string
	source string
}

// HermesLLMProxy — зависимости прокси.
type HermesLLMProxy struct {
	Token string
	// Upstream — адрес, ключ, его источник и модель на момент запроса.
	Upstream func(ctx context.Context) HermesUpstream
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
				up, _ := resp.Request.Context().Value(hermesUpstreamKey{}).(hermesUpstream)
				slog.Warn("hermes llm upstream error", "path", resp.Request.URL.Path, "status", resp.StatusCode,
					"key_source", up.source, "key", keyHint(up.key), "body", strings.TrimSpace(string(head)))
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
		up := p.Upstream(r.Context())
		base, err := url.Parse(up.BaseURL)
		if err != nil || base.Host == "" || up.Key == "" {
			JSONError(w, "ключ модели для Hermes не настроен в ArcSpace (Администрирование → Модели для задач, хранилище ключей или OPENROUTER_API_KEY)", http.StatusServiceUnavailable)
			return
		}
		if r.Body != nil && r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/chat/completions") {
			body, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
			if err != nil {
				JSONError(w, "bad request body", http.StatusBadRequest)
				return
			}
			body = withModel(body, up.Model)
			// Кеш промпта Claude: Hermes через прокси метки не ставит (ADR-037).
			if promptCacheApplies(up.BaseURL, requestModel(body)) {
				body = withPromptCache(body)
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			r.ContentLength = int64(len(body))
			r.Header.Set("Content-Length", strconv.Itoa(len(body)))
		}
		ctx := context.WithValue(r.Context(), hermesUpstreamKey{}, hermesUpstream{base: base, key: up.Key, source: up.Source})
		rp.ServeHTTP(w, r.WithContext(ctx))
	})
}
