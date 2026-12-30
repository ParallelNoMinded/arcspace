package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"arcspace/backend/internal/llmlog"
	"arcspace/backend/internal/observability"
)

// APIKind — протокол исходящих запросов провайдера:
//   - chat: POST {base}/chat/completions, OpenAI-формат (дефолт);
//   - responses: POST {base}/responses, Responses API (напр. Luna/Grok на opencode.ai/zen);
//   - messages: POST {base}/messages, Anthropic-формат (напр. MiniMax на opencode.ai/zen).
const (
	APIKindChat      = "chat"
	APIKindResponses = "responses"
	APIKindMessages  = "messages"
)

// NormalizeAPIKind приводит значение к допустимому (пусто/мусор → chat).
func NormalizeAPIKind(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case APIKindResponses:
		return APIKindResponses
	case APIKindMessages:
		return APIKindMessages
	default:
		return APIKindChat
	}
}

type OpenAICompatibleProvider struct {
	client  *openai.Client
	httpClient *http.Client
	model   string
	baseURL string
	name    string
	// apiKind — протокол запросов (chat/responses/messages).
	// apiKey хранится для сырых HTTP-вызовов не-chat протоколов
	// (in-memory, как и внутри go-openai клиента).
	apiKind string
	apiKey  string
	// hasKey — ключ задан (для Ollama всегда true: ей ключ не нужен).
	// Без ключа запрос ушёл бы с пустым Authorization и вернулся бы
	// невнятным 401 — лучше явная ошибка.
	hasKey bool
}

// NewOpenAICompatibleProvider создаёт провайдера без площадко-специфичных
// HTTP-заголовков (имя провайдера неизвестно).
func NewOpenAICompatibleProvider(baseURL, apiKey, model string) *OpenAICompatibleProvider {
	return newOpenAICompatibleProvider("", baseURL, apiKey, model)
}

// newOpenAICompatibleProvider — внутренний конструктор с именем провайдера:
// некоторым площадкам нужны фирменные заголовки (см. httpClientForProvider).
func newOpenAICompatibleProvider(name, baseURL, apiKey, model string) *OpenAICompatibleProvider {
	cfg := openai.DefaultConfig(apiKey)
	if baseURL != "" {
		baseURL = strings.TrimRight(baseURL, "/")
		if !strings.HasSuffix(baseURL, "/v1") {
			baseURL = baseURL + "/v1"
		}
		cfg.BaseURL = baseURL
	}
	cfg.HTTPClient = httpClientForProvider(name)
	label := name
	if label == "" {
		label = baseURLHost(baseURL)
	}
	httpClient, _ := cfg.HTTPClient.(*http.Client)
	if httpClient == nil {
		httpClient = &http.Client{Timeout: HTTPClientTimeout}
	}
	return &OpenAICompatibleProvider{
		client:     openai.NewClientWithConfig(cfg),
		httpClient: httpClient,
		model:      model,
		baseURL:    baseURL,
		name:       label,
		hasKey:     apiKey != "",
		apiKey:     apiKey,
	}
}

// httpClientForProvider возвращает HTTP-клиент с площадко-специфичными
// заголовками. AgentRouter (agentrouter.org) пропускает только клиенты с
// User-Agent claude-cli — без них API отвечает 401 "unauthorized client
// detected" (анти-бот фильтр площадки, не проблема ключа).
func httpClientForProvider(name string) *http.Client {
	return &http.Client{
		Timeout:   HTTPClientTimeout,
		Transport: &providerTransport{base: http.DefaultTransport, provider: name},
	}
}

// sessionIDCtxKey — ключ session id в контексте запроса.
// opencode.ai/zen требует стабильный x-opencode-session на диалог
// (без него — MissingSessionID), значение прокидывается вызывающим кодом
// через WithSessionID: job ID для джоб, session ID треда для чата.
type sessionIDCtxKey struct{}

// SessionHeader — имя заголовка сессии opencode-совместимых шлюзов.
const SessionHeader = "x-opencode-session"

// WithSessionID кладёт session id в контекст исходящего запроса.
func WithSessionID(ctx context.Context, sid string) context.Context {
	if sid == "" {
		return ctx
	}
	return context.WithValue(ctx, sessionIDCtxKey{}, sid)
}

// SessionIDFromContext возвращает идентификатор сессии для корреляции запроса с заданием.
func SessionIDFromContext(ctx context.Context) string {
	if sid, ok := ctx.Value(sessionIDCtxKey{}).(string); ok {
		return sid
	}
	return ""
}

// providerTransport добавляет площадко-специфичные заголовки:
// - agentrouter: обязательные claude-cli UA/Originator;
// - x-opencode-session из контекста (для шлюзов вроде opencode.ai/zen,
//   которые без него отвечают MissingSessionID).
type providerTransport struct {
	base     http.RoundTripper
	provider string
}

func (t *providerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	if strings.EqualFold(t.provider, "agentrouter") {
		clone.Header.Set("User-Agent", "claude-cli/2.1.158 (external, sdk-cli)")
		clone.Header.Set("Originator", "claude-cli")
	}
	if sid := SessionIDFromContext(req.Context()); sid != "" {
		clone.Header.Set(SessionHeader, sid)
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}

// requiresSessionID — шлюзам на opencode.ai нужен x-opencode-session,
// без него они отвечают MissingSessionID вместо результата.
func (p *OpenAICompatibleProvider) requiresSessionID() bool {
	return strings.Contains(baseURLHost(p.baseURL), "opencode.ai")
}

// providerLabel — человекочитаемый идентификатор провайдера для метрик:
// хост base URL (api.mistral.ai, openrouter.ai, ...) либо "local".
func (p *OpenAICompatibleProvider) providerLabel() string {
	if label := baseURLHost(p.baseURL); label != "" {
		return label
	}
	return "local"
}

// baseURLHost возвращает хост base URL либо пустую строку.
func baseURLHost(baseURL string) string {
	if baseURL == "" {
		return ""
	}
	if u, err := url.Parse(baseURL); err == nil && u.Host != "" {
		return u.Host
	}
	return ""
}

// wrapUpstream оборачивает ошибку от go-openai, добавляя имя провайдера и
// разобранную строку upstream-ошибки (upstreamErrorHint) для диагностики.
func (p *OpenAICompatibleProvider) wrapUpstream(op string, err error) error {
	if err == nil {
		return nil
	}
	var reqErr *openai.RequestError
	if errors.As(err, &reqErr) {
		hint := upstreamErrorHint(reqErr.Body)
		if hint != "" {
			hint = "; " + hint
		}
		return fmt.Errorf("%s %s: upstream %d%s: %w", op, p.name, reqErr.HTTPStatusCode, hint, err)
	}
	return fmt.Errorf("%s %s: %w", op, p.name, err)
}

// genaiSpan создаёт LLM-спан по OpenInference/GenAI-конвенциям (понятен и
// Tempo, и Arize Phoenix). Промпт/ответ пишутся событиями в обрезанном виде.
func (p *OpenAICompatibleProvider) genaiSpan(ctx context.Context, req CompletionRequest) (context.Context, trace.Span) {
	rt := observability.Global()
	if rt == nil || rt.Tracer == nil {
		return ctx, nil
	}
	attrs := []attribute.KeyValue{
		attribute.String("gen_ai.system", p.providerLabel()),
		attribute.String("gen_ai.request.model", p.model),
		// OpenInference-дубли — чтобы Phoenix показывал спан как LLM.
		attribute.String("openinference.span.kind", "LLM"),
		attribute.String("llm.model_name", p.model),
	}
	if req.Purpose != "" {
		attrs = append(attrs, attribute.String("arcspace.task", req.Purpose))
	}
	if PromptVersion != "" {
		attrs = append(attrs, attribute.String("arcspace.prompt_version", PromptVersion),
			attribute.String("llm.prompt_template.version", PromptVersion))
	}
	if req.MaxTokens > 0 {
		attrs = append(attrs, attribute.Int("gen_ai.request.max_tokens", req.MaxTokens))
	}
	ctx, span := rt.Tracer.Start(ctx, "gen_ai.chat", trace.WithAttributes(attrs...))
	if len(req.Messages) > 0 {
		last := req.Messages[len(req.Messages)-1]
		span.AddEvent("gen_ai.prompt", trace.WithAttributes(
			attribute.String("prompt.role", last.Role),
			attribute.String("prompt.content", truncateForSpan(last.Content, 4096)),
		))
	}
	return ctx, span
}

func (p *OpenAICompatibleProvider) recordAIMetrics(ctx context.Context, duration time.Duration, usage Usage, err error, purpose string) {
	call := llmlog.Call{Provider: p.providerLabel(), Model: p.model, Purpose: purpose, PromptVersion: PromptVersion, Outcome: "ok",
		DurationMs: duration.Milliseconds(), PromptTokens: usage.PromptTokens, CompletionTokens: usage.CompletionTokens}
	price, priced := LookupModelPrice(p.model)
	if err != nil {
		call.Outcome, call.Error = "error", err.Error()
	} else {
		call.CostUSD = CostUSD(price, usage.PromptTokens, usage.CompletionTokens)
		if !priced && usage.PromptTokens+usage.CompletionTokens > 0 {
			warnUnpriced(p.model)
		}
	}
	llmlog.RecordContext(ctx, call)
	m := observability.Global()
	if m == nil || m.Metrics == nil {
		return
	}
	provider, model := p.providerLabel(), p.model
	outcome := "ok"
	if err != nil {
		outcome = "error"
	}
	m.Metrics.AIRequests.WithLabelValues(provider, model, outcome).Inc()
	m.Metrics.AIDuration.WithLabelValues(provider, model).Observe(duration.Seconds())
	if err == nil {
		if usage.PromptTokens > 0 {
			m.Metrics.AITokens.WithLabelValues(provider, model, "prompt").Add(float64(usage.PromptTokens))
		}
		if usage.CompletionTokens > 0 {
			m.Metrics.AITokens.WithLabelValues(provider, model, "completion").Add(float64(usage.CompletionTokens))
		}
		if usage.TotalTokens > 0 {
			m.Metrics.AITokens.WithLabelValues(provider, model, "total").Add(float64(usage.TotalTokens))
		}
		if cost := call.CostUSD; cost > 0 {
			m.Metrics.AICost.WithLabelValues(provider, model, purpose, "USD").Add(cost)
		}
	}
}

// PromptVersion — версия системного промпта (internal/promptcore), задаётся
// при старте сервера: попадает в LLM-спаны и журнал вызовов.
var PromptVersion string

func truncateForSpan(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "...[truncated]"
}

// respUsage безопасно достаёт usage из ответа (nil при ошибке).
func respUsage(resp *CompletionResponse) Usage {
	if resp == nil {
		return Usage{}
	}
	return resp.Usage
} // maxTokensCap — жёсткий клиентский лимит на исходящий max_tokens.
// Ряд API (например, Groq для qwen-моделей) отклоняет запросы с
// max_tokens выше собственного лимита модели ошибкой 400
// "`max_tokens` must be less than or equal to ...".
// Переопределяется переменной окружения AI_MAX_TOKENS_CAP.
var maxTokensCap = func() int {
	if v := os.Getenv("AI_MAX_TOKENS_CAP"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 16384
}()

func clampMaxTokens(n int) int {
	if n <= 0 {
		n = DefaultMaxTokens
	}
	if n > maxTokensCap {
		return maxTokensCap
	}
	return n
}

// requestTokenBudget — примерный бюджет на весь запрос (prompt + completion).
// Некоторые API считают "Requested = prompt_tokens + max_tokens" против
// тарифного лимита (Groq on_demand: TPM 8000 -> HTTP 413 при превышении).
// Задаётся переменной AI_REQUEST_TOKEN_BUDGET; 0 = выключено.
var requestTokenBudget = func() int {
	if v := os.Getenv("AI_REQUEST_TOKEN_BUDGET"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 0
}()

// effectiveMaxTokens ужимает max_tokens так, чтобы примерная сумма
// prompt + completion не превышала requestTokenBudget.
// Оценка промпта грубая: ~4 символа на токен (+ служебные ~100B/сообщение,
// что компенсируем запасом в 64 токена).
func effectiveMaxTokens(reqMax, promptBytes int) int {
	mt := clampMaxTokens(reqMax)
	if requestTokenBudget <= 0 {
		return mt
	}
	promptEst := promptBytes / 4
	if room := requestTokenBudget - promptEst - 64; room < mt {
		if room < 256 {
			// Промпт сам по себе съел бюджет: оставить символный минимум —
			// провайдер вернёт свою ошибку лимита, и сработает фолбэк.
			room = 256
		}
		mt = room
	}
	return mt
}

func messagesByteSize(msgs []Message) int {
	total := 0
	for _, m := range msgs {
		total += len(m.Content) + 100
	}
	return total
}

func NewOllamaProvider(baseURL, model string) *OpenAICompatibleProvider {
	p := NewOpenAICompatibleProvider(baseURL, "", model)
	p.hasKey = true // Ollama локальна, ключ ей не нужен
	return p
}

func (p *OpenAICompatibleProvider) Name() string       { return "openai-compatible" }
func (p *OpenAICompatibleProvider) IsConfigured() bool {
	// Пустой baseURL тоже считается «не настроен»: иначе go-openai молча
	// шлёт запросы на api.openai.com с чужим ключом и отвечает вводящим
	// в заблуждение 401. Пустой ключ — тоже: иначе невнятный 401
	// "Missing Authentication header" вместо явной ошибки.
	return p.client != nil && p.baseURL != "" && p.hasKey
}
func (p *OpenAICompatibleProvider) Models() []string {
	return []string{p.model, "gpt-4o", "gpt-4o-mini", "llama3.2", "mistral"}
}

// responseFormatToOpenAI конвертирует ai.ResponseFormat в openai.ChatCompletionResponseFormat.
// nil или text → nil (режим по умолчанию).
func responseFormatToOpenAI(rf *ResponseFormat) *openai.ChatCompletionResponseFormat {
	if rf == nil || rf.Type == ResponseFormatText {
		return nil
	}
	return &openai.ChatCompletionResponseFormat{
		Type: openai.ChatCompletionResponseFormatTypeJSONObject,
	}
}

func (p *OpenAICompatibleProvider) Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	if !p.IsConfigured() {
		if p.baseURL == "" {
			return nil, fmt.Errorf("openai-compatible provider %q: baseURL not configured", p.name)
		}
		if !p.hasKey {
			return nil, fmt.Errorf("openai-compatible provider %q: no API key configured", p.name)
		}
		return nil, fmt.Errorf("openai-compatible provider not configured")
	}
	if p.requiresSessionID() && SessionIDFromContext(ctx) == "" {
		return nil, fmt.Errorf("openai-compatible provider %q: x-opencode-session required", p.name)
	}

	start := time.Now()
	spanCtx, span := p.genaiSpan(ctx, req)
	resp, err := p.completeOnce(spanCtx, req)
	if span != nil {
		if err != nil {
			span.SetStatus(codes.Error, err.Error())
			span.RecordError(err)
		} else {
			cost := CostUSD(ResolveModelPrice(p.model), resp.Usage.PromptTokens, resp.Usage.CompletionTokens)
			span.SetAttributes(
				attribute.Int("gen_ai.usage.input_tokens", resp.Usage.PromptTokens),
				attribute.Int("gen_ai.usage.output_tokens", resp.Usage.CompletionTokens),
				attribute.Int("gen_ai.usage.total_tokens", resp.Usage.TotalTokens),
				attribute.Int("llm.token_count.prompt", resp.Usage.PromptTokens),
				attribute.Int("llm.token_count.completion", resp.Usage.CompletionTokens),
				attribute.String("gen_ai.response.model", resp.Model),
				// Стоимость для Phoenix: атрибут llm.usage.cost (USD,
				// OpenInference-конвенция) + дубль в gen_ai.usage.cost.
				attribute.Float64("llm.usage.cost", cost),
				attribute.String("llm.usage.cost_currency", "USD"),
				attribute.Float64("gen_ai.usage.cost", cost),
			)
			if req.Purpose != "" {
				span.SetAttributes(attribute.String("arcspace.task", req.Purpose))
			}
			span.AddEvent("gen_ai.choice", trace.WithAttributes(
				attribute.String("response.content", truncateForSpan(resp.Content, 4096)),
			))
		}
		span.End()
	}
	p.recordAIMetrics(ctx, time.Since(start), respUsage(resp), err, req.Purpose)
	if err != nil {
		return nil, p.wrapUpstream("complete", err)
	}
	return resp, nil
}

// completeOnce — тело запроса к провайдеру (вынесено для обвязки спаном).
// Протокол выбирается полем apiKind (chat/responses/messages).
func (p *OpenAICompatibleProvider) completeOnce(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	switch p.apiKind {
	case APIKindResponses:
		return p.completeResponses(ctx, req)
	case APIKindMessages:
		return p.completeAnthropic(ctx, req)
	default:
		return p.completeChat(ctx, req)
	}
}

func (p *OpenAICompatibleProvider) completeChat(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	msgs := truncateCompletionMessages(req.Messages, MaxContextBytes)
	openaiMsgs := make([]openai.ChatCompletionMessage, len(msgs))
	for i, m := range msgs {
		openaiMsgs[i] = openai.ChatCompletionMessage{Role: m.Role, Content: m.Content}
	}

	resp, err := p.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:          p.model,
		Messages:       openaiMsgs,
		Temperature:    chatTemperature(req),
		MaxTokens:      effectiveMaxTokens(req.MaxTokens, messagesByteSize(msgs)),
		ResponseFormat: responseFormatToOpenAI(req.ResponseFormat),
	})
	if err != nil {
		return nil, fmt.Errorf("complete: %w", err)
	}

	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("empty response")
	}

	return &CompletionResponse{
		Content: resp.Choices[0].Message.Content,
		Model:   p.model,
		Usage: Usage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		},
	}, nil
}

// --- Не-chat протоколы: Responses API и Anthropic Messages API ---

// postUpstream выполняет сырой JSON POST к {baseURL}{path} с Authorization
// и возвращает тело ответа. Заголовки площадки (UA/session) добавляет
// транспорт p.httpClient. Не-2xx превращает в ошибку с обрезанным телом.
func (p *OpenAICompatibleProvider) postUpstream(ctx context.Context, path string, payload any, extraHeaders map[string]string) (body []byte, status int, err error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, fmt.Errorf("marshal request: %w", err)
	}
	url := strings.TrimRight(p.baseURL, "/") + path
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, 0, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	for k, v := range extraHeaders {
		httpReq.Header.Set(k, v)
	}
	httpResp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, 0, fmt.Errorf("do request: %w", err)
	}
	defer httpResp.Body.Close()
	body, err = io.ReadAll(io.LimitReader(httpResp.Body, 4<<20))
	if err != nil {
		return nil, httpResp.StatusCode, fmt.Errorf("read response: %w", err)
	}
	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		msg := truncateForSpan(strings.TrimSpace(string(body)), 500)
		if msg == "" {
			msg = httpResp.Status
		}
		return nil, httpResp.StatusCode, fmt.Errorf("upstream %d: %s", httpResp.StatusCode, msg)
	}
	return body, httpResp.StatusCode, nil
}

func upstreamModel(respModel, fallback string) string {
	if respModel != "" {
		return respModel
	}
	return fallback
}

// completeResponses — Responses API: POST {base}/responses,
// тело {model, input, max_output_tokens?}, ответ разбирается из output[].
func (p *OpenAICompatibleProvider) completeResponses(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	msgs := truncateCompletionMessages(req.Messages, MaxContextBytes)
	items := make([]map[string]string, 0, len(msgs))
	for _, m := range msgs {
		items = append(items, map[string]string{"role": m.Role, "content": m.Content})
	}
	payload := map[string]any{
		"model":       p.model,
		"input":       items,
		"temperature": req.Temperature,
	}
	if req.MaxTokens > 0 {
		payload["max_output_tokens"] = req.MaxTokens
	}
	body, _, err := p.postUpstream(ctx, "/responses", payload, nil)
	if err != nil {
		return nil, fmt.Errorf("complete: %w", err)
	}
	var resp struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
			TotalTokens  int `json:"total_tokens"`
		} `json:"usage"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("complete: decode responses body: %w", err)
	}
	if resp.Error != nil && resp.Error.Message != "" {
		return nil, fmt.Errorf("complete: upstream error: %s", resp.Error.Message)
	}
	var sb strings.Builder
	for _, o := range resp.Output {
		for _, c := range o.Content {
			if c.Type == "output_text" && c.Text != "" {
				sb.WriteString(c.Text)
			}
		}
	}
	if sb.Len() == 0 {
		return nil, fmt.Errorf("empty response")
	}
	return &CompletionResponse{
		Content: sb.String(),
		Model:   upstreamModel(resp.Model, p.model),
		Usage: Usage{
			PromptTokens:     resp.Usage.InputTokens,
			CompletionTokens: resp.Usage.OutputTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		},
	}, nil
}

// chatTemperature — temperature для Chat Completions. go-openai опускает 0
// (omitempty), и upstream берёт свою по умолчанию (часто 1.0); для
// детерминированной генерации шлём малое положительное значение (практически
// greedy; не денормал — его шлюзы на float32 могут обнулить и отвергнуть).
const deterministicChatTemperature float32 = 0.001

func chatTemperature(req CompletionRequest) float32 {
	if req.Deterministic && req.Temperature == 0 {
		return deterministicChatTemperature
	}
	return req.Temperature
}

// completeAnthropic — Anthropic Messages API: POST {base}/messages,
// тело {model, max_tokens, system?, messages}. Системные сообщения
// выносятся в поле system, остальные роли маппятся user/assistant.
// temperatureUnsupported сообщает, отверг ли upstream параметр temperature
// (новые модели: 400 "temperature is deprecated ..."). Такие модели молча
// работают без него, поэтому вызывающий повторяет запрос без temperature.
func temperatureUnsupported(status int, text string) bool {
	if status != http.StatusBadRequest {
		return false
	}
	lb := strings.ToLower(text)
	return strings.Contains(lb, "temperature") &&
		(strings.Contains(lb, "deprecat") || strings.Contains(lb, "not supported") || strings.Contains(lb, "unsupported"))
}

func (p *OpenAICompatibleProvider) completeAnthropic(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	msgs := truncateCompletionMessages(req.Messages, MaxContextBytes)
	var system []string
	out := make([]map[string]string, 0, len(msgs))
	for _, m := range msgs {
		switch strings.ToLower(m.Role) {
		case "system":
			system = append(system, m.Content)
		case "assistant":
			out = append(out, map[string]string{"role": "assistant", "content": m.Content})
		default:
			out = append(out, map[string]string{"role": "user", "content": m.Content})
		}
	}
	mt := req.MaxTokens
	if mt <= 0 {
		mt = 1024
	}
	payload := map[string]any{
		"model":      p.model,
		"max_tokens": mt,
		"messages":   out,
	}
	// temperature шлём только если задан: новые модели (напр. Haiku 5.5
	// на zen) отвергают сам факт параметра — 400 "temperature is deprecated".
	// Deterministic с нулём — тоже шлём (ниже есть повтор без параметра).
	if req.Temperature > 0 || req.Deterministic {
		payload["temperature"] = req.Temperature
	}
	if len(system) > 0 {
		payload["system"] = strings.Join(system, "\n\n")
	}
	body, status, err := p.postUpstream(ctx, "/messages", payload, map[string]string{
		"x-api-key":         p.apiKey,
		"anthropic-version": "2023-06-01",
	})
	if err != nil {
		if _, hasTemp := payload["temperature"]; hasTemp && temperatureUnsupported(status, err.Error()) {
			slog.Info("messages temperature rejected, retrying without", "provider", p.name)
			delete(payload, "temperature")
			body, _, err = p.postUpstream(ctx, "/messages", payload, map[string]string{
				"x-api-key":         p.apiKey,
				"anthropic-version": "2023-06-01",
			})
		}
		if err != nil {
			return nil, fmt.Errorf("complete: %w", err)
		}
	}
	var resp struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Model   string `json:"model"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
		Error *struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("complete: decode messages body: %w", err)
	}
	if resp.Type == "error" || resp.Error != nil {
		msg := ""
		if resp.Error != nil {
			msg = resp.Error.Message
		}
		if msg == "" {
			msg = truncateForSpan(strings.TrimSpace(string(body)), 300)
		}
		return nil, fmt.Errorf("complete: upstream error: %s", msg)
	}
	var sb strings.Builder
	for _, c := range resp.Content {
		if c.Type == "text" && c.Text != "" {
			sb.WriteString(c.Text)
		}
	}
	if sb.Len() == 0 {
		return nil, fmt.Errorf("empty response")
	}
	total := resp.Usage.InputTokens + resp.Usage.OutputTokens
	return &CompletionResponse{
		Content: sb.String(),
		Model:   upstreamModel(resp.Model, p.model),
		Usage: Usage{
			PromptTokens:     resp.Usage.InputTokens,
			CompletionTokens: resp.Usage.OutputTokens,
			TotalTokens:      total,
		},
	}, nil
}

// streamUsage — usage потокового вызова: что сообщил провайдер, остальное
// оценивается в токенах (не байтах) по промпту и полученному тексту.
func streamUsage(reported Usage, msgs []Message, completion string) Usage {
	u := reported
	if u.PromptTokens == 0 {
		for _, m := range msgs {
			u.PromptTokens += countTokens(m.Content) + 4
		}
	}
	if u.CompletionTokens == 0 && completion != "" {
		u.CompletionTokens = countTokens(completion)
	}
	u.TotalTokens = u.PromptTokens + u.CompletionTokens
	return u
}

// mergeUsage переносит в dst ненулевые поля, сообщённые провайдером.
func mergeUsage(dst *Usage, src *Usage) {
	if src == nil {
		return
	}
	if src.PromptTokens > 0 {
		dst.PromptTokens = src.PromptTokens
	}
	if src.CompletionTokens > 0 {
		dst.CompletionTokens = src.CompletionTokens
	}
}

// ssePump качает SSE-поток, отдавая текстовые дельты в канал.
// extract разбирает пару (event, data): возвращает текст, признак конца,
// текст фатальной ошибки (пусто — всё штатно) и usage, если провайдер его
// прислал в этом событии.
// Конец потока (EOF) всегда закрывает канал Done.
func (p *OpenAICompatibleProvider) ssePump(
	ctx context.Context,
	httpResp *http.Response,
	start time.Time,
	span trace.Span,
	purpose string,
	msgs []Message,
	extract func(event, data string) (text string, done bool, failed string, usage *Usage),
	ch chan<- StreamChunk,
) {
	defer close(ch)
	defer httpResp.Body.Close()
	if span != nil {
		defer span.End()
	}
	scanner := bufio.NewScanner(httpResp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	var event, data string
	var completion strings.Builder
	var reported Usage
	usage := func() Usage { return streamUsage(reported, msgs, completion.String()) }
	var firstToken bool
	flush := func() bool {
		if event == "" && data == "" {
			return false
		}
		defer func() { event, data = "", "" }()
		if data == "[DONE]" {
			return true
		}
		text, done, failed, u := extract(event, data)
		mergeUsage(&reported, u)
		if failed != "" {
			p.recordAIMetrics(ctx, time.Since(start), usage(), errors.New(failed), purpose)
			ch <- StreamChunk{Done: true, Error: p.wrapUpstream("complete stream", errors.New(failed))}
			return true
		}
		if text != "" {
			if span != nil && !firstToken {
				firstToken = true
				span.AddEvent("gen_ai.first_token", trace.WithAttributes(
					attribute.Int("ttf_ms", int(time.Since(start).Milliseconds())),
				))
			}
			completion.WriteString(text)
			ch <- StreamChunk{Content: text}
		}
		return done
	}
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			p.recordAIMetrics(ctx, time.Since(start), usage(), ctx.Err(), purpose)
			ch <- StreamChunk{Done: true, Error: ctx.Err()}
			return
		default:
		}
		line := scanner.Text()
		if line == "" {
			if flush() {
				p.recordAIMetrics(ctx, time.Since(start), usage(), nil, purpose)
				ch <- StreamChunk{Done: true}
				return
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if v, ok := strings.CutPrefix(line, "event:"); ok {
			event = strings.TrimSpace(v)
			continue
		}
		if v, ok := strings.CutPrefix(line, "data:"); ok {
			d := strings.TrimSpace(v)
			if data != "" {
				data += "\n" + d
			} else {
				data = d
			}
		}
	}
	flush()
	p.recordAIMetrics(ctx, time.Since(start), usage(), nil, purpose)
	ch <- StreamChunk{Done: true}
}

// streamResponses — SSE-вариант Responses API.
func (p *OpenAICompatibleProvider) streamResponses(ctx context.Context, req CompletionRequest, start time.Time, span trace.Span, ch chan<- StreamChunk) {
	msgs := truncateCompletionMessages(req.Messages, MaxContextBytes)
	items := make([]map[string]string, 0, len(msgs))
	for _, m := range msgs {
		items = append(items, map[string]string{"role": m.Role, "content": m.Content})
	}
	payload := map[string]any{
		"model":       p.model,
		"input":       items,
		"temperature": req.Temperature,
		"stream":      true,
	}
	if req.MaxTokens > 0 {
		payload["max_output_tokens"] = req.MaxTokens
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		ch <- StreamChunk{Done: true, Error: fmt.Errorf("marshal request: %w", err)}
		close(ch)
		return
	}
	url := strings.TrimRight(p.baseURL, "/") + "/responses"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		ch <- StreamChunk{Done: true, Error: fmt.Errorf("build request: %w", err)}
		close(ch)
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Accept", "text/event-stream")
	httpResp, err := p.httpClient.Do(httpReq)
	if err != nil {
		if span != nil {
			span.End()
		}
		p.recordAIMetrics(ctx, time.Since(start), Usage{}, err, req.Purpose)
		ch <- StreamChunk{Done: true, Error: p.wrapUpstream("complete stream", err)}
		close(ch)
		return
	}
	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		defer httpResp.Body.Close()
		rawBody, _ := io.ReadAll(io.LimitReader(httpResp.Body, 8192))
	 msg := strings.TrimSpace(string(rawBody))
		if msg == "" {
			msg = httpResp.Status
		}
		if span != nil {
			span.End()
		}
		p.recordAIMetrics(ctx, time.Since(start), Usage{}, fmt.Errorf("upstream %d", httpResp.StatusCode), req.Purpose)
		ch <- StreamChunk{Done: true, Error: fmt.Errorf("complete stream %s: upstream %d: %s", p.name, httpResp.StatusCode, truncateForSpan(msg, 500))}
		close(ch)
		return
	}
	p.ssePump(ctx, httpResp, start, span, req.Purpose, msgs, func(event, data string) (string, bool, string, *Usage) {
		var ev struct {
			Type     string `json:"type"`
			Delta    string `json:"delta"`
			Response *struct {
				Usage *struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
				} `json:"usage"`
			} `json:"response"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return "", false, "", nil
		}
		if ev.Error != nil && ev.Error.Message != "" {
			return "", true, ev.Error.Message, nil
		}
		switch ev.Type {
		case "response.output_text.delta":
			return ev.Delta, false, "", nil
		case "response.completed":
			if ev.Response != nil && ev.Response.Usage != nil {
				return "", true, "", &Usage{PromptTokens: ev.Response.Usage.InputTokens, CompletionTokens: ev.Response.Usage.OutputTokens}
			}
			return "", true, "", nil
		case "response.failed", "response.incomplete":
			msg := ev.Type
			if ev.Error != nil && ev.Error.Message != "" {
				msg += ": " + ev.Error.Message
			}
			return "", true, msg, nil
		default:
			return "", false, "", nil
		}
	}, ch)
}

// streamAnthropic — SSE-вариант Anthropic Messages API.
func (p *OpenAICompatibleProvider) streamAnthropic(ctx context.Context, req CompletionRequest, start time.Time, span trace.Span, ch chan<- StreamChunk) {
	msgs := truncateCompletionMessages(req.Messages, MaxContextBytes)
	var system []string
	out := make([]map[string]string, 0, len(msgs))
	for _, m := range msgs {
		switch strings.ToLower(m.Role) {
		case "system":
			system = append(system, m.Content)
		case "assistant":
			out = append(out, map[string]string{"role": "assistant", "content": m.Content})
		default:
			out = append(out, map[string]string{"role": "user", "content": m.Content})
		}
	}
	mt := req.MaxTokens
	if mt <= 0 {
		mt = 1024
	}
	payload := map[string]any{
		"model":      p.model,
		"max_tokens": mt,
		"messages":   out,
		"stream":     true,
	}
	// См. completeAnthropic: temperature только если задан.
	if req.Temperature > 0 {
		payload["temperature"] = req.Temperature
	}
	if len(system) > 0 {
		payload["system"] = strings.Join(system, "\n\n")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		ch <- StreamChunk{Done: true, Error: fmt.Errorf("marshal request: %w", err)}
		close(ch)
		return
	}
	httpResp, status, msg, transportErr := p.doAnthropicStreamRequest(ctx, raw)
	if transportErr != nil {
		if span != nil {
			span.End()
		}
		p.recordAIMetrics(ctx, time.Since(start), Usage{}, transportErr, req.Purpose)
		ch <- StreamChunk{Done: true, Error: p.wrapUpstream("complete stream", transportErr)}
		close(ch)
		return
	}
	if httpResp == nil {
		if _, hasTemp := payload["temperature"]; hasTemp && temperatureUnsupported(status, msg) {
			slog.Info("messages stream temperature rejected, retrying without", "provider", p.name)
			delete(payload, "temperature")
			if raw2, merr := json.Marshal(payload); merr == nil {
				httpResp, status, msg, transportErr = p.doAnthropicStreamRequest(ctx, raw2)
				if transportErr != nil {
					if span != nil {
						span.End()
					}
					p.recordAIMetrics(ctx, time.Since(start), Usage{}, transportErr, req.Purpose)
					ch <- StreamChunk{Done: true, Error: p.wrapUpstream("complete stream", transportErr)}
					close(ch)
					return
				}
			}
		}
	}
	if httpResp == nil {
		if span != nil {
			span.End()
		}
		p.recordAIMetrics(ctx, time.Since(start), Usage{}, fmt.Errorf("upstream %d", status), req.Purpose)
		ch <- StreamChunk{Done: true, Error: fmt.Errorf("complete stream %s: upstream %d: %s", p.name, status, truncateForSpan(msg, 500))}
		close(ch)
		return
	}
	p.ssePump(ctx, httpResp, start, span, req.Purpose, msgs, func(event, data string) (string, bool, string, *Usage) {
		if event == "message_stop" {
			return "", true, "", nil
		}
		var ev struct {
			Type  string `json:"type"`
			Delta *struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
			// message_start: message.usage.input_tokens; message_delta: usage.output_tokens.
			Message *struct {
				Usage *anthropicUsage `json:"usage"`
			} `json:"message"`
			Usage *anthropicUsage `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return "", false, "", nil
		}
		if ev.Error != nil && ev.Error.Message != "" {
			return "", true, ev.Error.Message, nil
		}
		if ev.Type == "content_block_delta" && ev.Delta != nil && ev.Delta.Type == "text_delta" {
			return ev.Delta.Text, false, "", nil
		}
		if ev.Message != nil && ev.Message.Usage != nil {
			return "", false, "", &Usage{PromptTokens: ev.Message.Usage.InputTokens, CompletionTokens: ev.Message.Usage.OutputTokens}
		}
		if ev.Usage != nil {
			return "", false, "", &Usage{PromptTokens: ev.Usage.InputTokens, CompletionTokens: ev.Usage.OutputTokens}
		}
		return "", false, "", nil
	}, ch)
}

// doAnthropicStreamRequest шлёт POST /messages для стрима. При не-2xx тело
// уже закрыто; возвращаются статус и текст ошибки (transportErr — только
// сетевые/построения запроса).
func (p *OpenAICompatibleProvider) doAnthropicStreamRequest(ctx context.Context, raw []byte) (httpResp *http.Response, status int, msg string, transportErr error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.baseURL, "/")+"/messages", bytes.NewReader(raw))
	if err != nil {
		return nil, 0, "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpResp, err = p.httpClient.Do(httpReq)
	if err != nil {
		return nil, 0, "", err
	}
	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		rawBody, _ := io.ReadAll(io.LimitReader(httpResp.Body, 8192))
		httpResp.Body.Close()
		msg = strings.TrimSpace(string(rawBody))
		if msg == "" {
			msg = httpResp.Status
		}
		return nil, httpResp.StatusCode, msg, nil
	}
	return httpResp, httpResp.StatusCode, "", nil
}

func (p *OpenAICompatibleProvider) CompleteStream(ctx context.Context, req CompletionRequest) (<-chan StreamChunk, error) {
	if !p.IsConfigured() {
		if p.baseURL == "" {
			return nil, fmt.Errorf("openai-compatible provider %q: baseURL not configured", p.name)
		}
		if !p.hasKey {
			return nil, fmt.Errorf("openai-compatible provider %q: no API key configured", p.name)
		}
		return nil, fmt.Errorf("openai-compatible provider not configured")
	}
	if p.requiresSessionID() && SessionIDFromContext(ctx) == "" {
		return nil, fmt.Errorf("openai-compatible provider %q: x-opencode-session required", p.name)
	}

	start := time.Now()
	spanCtx, span := p.genaiSpan(ctx, req)

	// Не-chat протоколы идут своими SSE-путями (форматы ответов разные).
	if p.apiKind == APIKindResponses || p.apiKind == APIKindMessages {
		ch := make(chan StreamChunk, 64)
		go func() {
			if p.apiKind == APIKindResponses {
				p.streamResponses(spanCtx, req, start, span, ch)
			} else {
				p.streamAnthropic(spanCtx, req, start, span, ch)
			}
		}()
		return ch, nil
	}

	msgs := truncateCompletionMessages(req.Messages, MaxContextBytes)
	openaiMsgs := make([]openai.ChatCompletionMessage, len(msgs))
	for i, m := range msgs {
		openaiMsgs[i] = openai.ChatCompletionMessage{Role: m.Role, Content: m.Content}
	}

	stream, err := p.client.CreateChatCompletionStream(spanCtx, openai.ChatCompletionRequest{
		Model:          p.model,
		Messages:       openaiMsgs,
		Temperature:    req.Temperature,
		MaxTokens:      effectiveMaxTokens(req.MaxTokens, messagesByteSize(msgs)),
		ResponseFormat: responseFormatToOpenAI(req.ResponseFormat),
	})
	if err != nil {
		if span != nil {
			span.SetStatus(codes.Error, err.Error())
			span.RecordError(err)
			span.End()
		}
		p.recordAIMetrics(ctx, time.Since(start), Usage{}, err, req.Purpose)
		return nil, p.wrapUpstream("complete stream", err)
	}

	ch := make(chan StreamChunk, 64)
	go func() {
		defer stream.Close()
		defer close(ch)
		defer func() {
			if span != nil {
				span.End()
			}
		}()
		var completion strings.Builder
		var reported Usage
		usage := func() Usage { return streamUsage(reported, msgs, completion.String()) }
		var firstToken bool
		for {
			resp, err := stream.Recv()
			if err != nil {
				if span != nil && err.Error() != "EOF" && err.Error() != "io: EOF" {
					span.SetStatus(codes.Error, err.Error())
				}
				p.recordAIMetrics(ctx, time.Since(start), usage(), err, req.Purpose)
				ch <- StreamChunk{Done: true, Error: p.wrapUpstream("complete stream recv", err)}
				return
			}
			if resp.Usage != nil {
				mergeUsage(&reported, &Usage{PromptTokens: resp.Usage.PromptTokens, CompletionTokens: resp.Usage.CompletionTokens})
			}
			if len(resp.Choices) == 0 {
				p.recordAIMetrics(ctx, time.Since(start), usage(), nil, req.Purpose)
				ch <- StreamChunk{Done: true}
				return
			}
			delta := resp.Choices[0].Delta
			if delta.Content != "" {
				if span != nil && !firstToken {
					firstToken = true
					span.AddEvent("gen_ai.first_token", trace.WithAttributes(
						attribute.Int("ttf_ms", int(time.Since(start).Milliseconds())),
					))
				}
				completion.WriteString(delta.Content)
				ch <- StreamChunk{Content: delta.Content}
			}
			if resp.Choices[0].FinishReason != "" {
				p.recordAIMetrics(ctx, time.Since(start), usage(), nil, req.Purpose)
				ch <- StreamChunk{Done: true}
				return
			}
		}
	}()

	return ch, nil
}

func truncateCompletionMessages(msgs []Message, maxBytes int) []Message {
	total := 0
	for _, m := range msgs {
		total += len(m.Content) + 100
	}
	if total <= maxBytes {
		return msgs
	}

	var system []Message
	var history []Message
	for _, m := range msgs {
		if m.Role == "system" {
			system = append(system, m)
		} else {
			history = append(history, m)
		}
	}

	sysSize := 0
	for _, m := range system {
		sysSize += len(m.Content) + 100
	}
	remaining := maxBytes - sysSize
	if remaining <= 0 {
		return system
	}

	out := make([]Message, 0, len(system)+len(history))
	out = append(out, system...)
	for _, m := range history {
		need := len(m.Content) + 100
		if need <= remaining {
			out = append(out, m)
			remaining -= need
			continue
		}
		// Message too large — truncate content, keep head and tail
		const marker = "\n\n[...truncated...]\n\n"
		avail := remaining - 100 - len(marker)
		if avail <= 100 {
			continue
		}
		b := []byte(m.Content)
		head := avail / 2
		tail := avail - head
		if head+tail >= len(b) {
			out = append(out, m)
			break
		}
		truncated := string(b[:head]) + marker + string(b[len(b)-tail:])
		out = append(out, Message{Role: m.Role, Content: truncated})
		break
	}

	return out
}
