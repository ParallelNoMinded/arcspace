package ai

import (
	"context"
	"errors"
	"fmt"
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

	"arcspace/backend/internal/observability"
)

type OpenAICompatibleProvider struct {
	client  *openai.Client
	model   string
	baseURL string
	name    string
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
	return &OpenAICompatibleProvider{
		client:  openai.NewClientWithConfig(cfg),
		model:   model,
		baseURL: baseURL,
		name:    label,
		hasKey:  apiKey != "",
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

func sessionIDFromContext(ctx context.Context) string {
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
	if sid := sessionIDFromContext(req.Context()); sid != "" {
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

func (p *OpenAICompatibleProvider) recordAIMetrics(duration time.Duration, usage Usage, err error, purpose string) {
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
		cost := CostUSD(ResolveModelPrice(p.model), usage.PromptTokens, usage.CompletionTokens)
		if cost > 0 {
			m.Metrics.AICost.WithLabelValues(provider, model, purpose, "USD").Add(cost)
		}
	}
}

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
	if p.requiresSessionID() && sessionIDFromContext(ctx) == "" {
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
	p.recordAIMetrics(time.Since(start), respUsage(resp), err, req.Purpose)
	if err != nil {
		return nil, p.wrapUpstream("complete", err)
	}
	return resp, nil
}

// completeOnce — тело запроса к провайдеру (вынесено для обвязки спаном).
func (p *OpenAICompatibleProvider) completeOnce(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	msgs := truncateCompletionMessages(req.Messages, MaxContextBytes)
	openaiMsgs := make([]openai.ChatCompletionMessage, len(msgs))
	for i, m := range msgs {
		openaiMsgs[i] = openai.ChatCompletionMessage{Role: m.Role, Content: m.Content}
	}

	resp, err := p.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:          p.model,
		Messages:       openaiMsgs,
		Temperature:    req.Temperature,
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
	if p.requiresSessionID() && sessionIDFromContext(ctx) == "" {
		return nil, fmt.Errorf("openai-compatible provider %q: x-opencode-session required", p.name)
	}

	start := time.Now()
	spanCtx, span := p.genaiSpan(ctx, req)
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
		p.recordAIMetrics(time.Since(start), Usage{}, err, req.Purpose)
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
		var completionLen int
		var firstToken bool
		for {
			resp, err := stream.Recv()
			if err != nil {
				if span != nil && err.Error() != "EOF" && err.Error() != "io: EOF" {
					span.SetStatus(codes.Error, err.Error())
				}
				p.recordAIMetrics(time.Since(start), Usage{CompletionTokens: completionLen}, err, req.Purpose)
				ch <- StreamChunk{Done: true, Error: p.wrapUpstream("complete stream recv", err)}
				return
			}
			if len(resp.Choices) == 0 {
				p.recordAIMetrics(time.Since(start), Usage{CompletionTokens: completionLen}, nil, req.Purpose)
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
				completionLen += len(delta.Content)
				ch <- StreamChunk{Content: delta.Content}
			}
			if resp.Choices[0].FinishReason != "" {
				p.recordAIMetrics(time.Since(start), Usage{CompletionTokens: completionLen}, nil, req.Purpose)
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
