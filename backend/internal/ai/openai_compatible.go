package ai

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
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
}

func NewOpenAICompatibleProvider(baseURL, apiKey, model string) *OpenAICompatibleProvider {
	cfg := openai.DefaultConfig(apiKey)
	if baseURL != "" {
		cfg.BaseURL = baseURL
	}
	cfg.HTTPClient = &http.Client{
		Timeout: HTTPClientTimeout,
	}
	return &OpenAICompatibleProvider{
		client:  openai.NewClientWithConfig(cfg),
		model:   model,
		baseURL: baseURL,
	}
}

// providerLabel — человекочитаемый идентификатор провайдера для метрик:
// хост base URL (api.mistral.ai, openrouter.ai, ...) либо "local".
func (p *OpenAICompatibleProvider) providerLabel() string {
	if p.baseURL == "" {
		return "local"
	}
	if u, err := url.Parse(p.baseURL); err == nil && u.Host != "" {
		return u.Host
	}
	return "unknown"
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

// maxOutputTokensCap — безопасный потолок max_tokens: часть моделей (NVIDIA NIM
// и др.) отклоняет запрос 400-й ошибкой при превышении их лимита вывода.
const maxOutputTokensCap = 16384

func clampMaxTokens(mt int) int {
	if mt > maxOutputTokensCap {
		return maxOutputTokensCap
	}
	return mt
}

var maxTokensLimitRe = regexp.MustCompile("(?:less than or equal to|at most|maximum[ _-]value[^0-9]{0,20})[^0-9]*`?(\\d{3,})`?")

// retryMaxTokensFromError вытаскивает лимит max_tokens из текста 400-ошибки
// (например, "`max_tokens` must be less than or equal to `16384`").
// Возвращает 0, если лимит распознать не удалось или он не меньше текущего.
func retryMaxTokensFromError(err error, current int) int {
	if err == nil || current <= 0 || !strings.Contains(err.Error(), "max_tokens") {
		return 0
	}
	m := maxTokensLimitRe.FindStringSubmatch(err.Error())
	if m == nil {
		return 0
	}
	limit, convErr := strconv.Atoi(m[1])
	if convErr != nil || limit >= current || limit < 256 {
		return 0
	}
	return limit
}

// respUsage безопасно достаёт usage из ответа (nil при ошибке).
func respUsage(resp *CompletionResponse) Usage {
	if resp == nil {
		return Usage{}
	}
	return resp.Usage
}

func NewOllamaProvider(baseURL, model string) *OpenAICompatibleProvider {
	return NewOpenAICompatibleProvider(baseURL, "", model)
}

func (p *OpenAICompatibleProvider) Name() string            { return "openai-compatible" }
func (p *OpenAICompatibleProvider) IsConfigured() bool      { return p.client != nil }
func (p *OpenAICompatibleProvider) Models() []string        { return []string{p.model, "gpt-4o", "gpt-4o-mini", "llama3.2", "mistral"} }

func (p *OpenAICompatibleProvider) Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	if !p.IsConfigured() {
		return nil, fmt.Errorf("openai-compatible provider not configured")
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
	return resp, err
}

// completeOnce — тело запроса к провайдеру (вынесено для обвязки спаном).
func (p *OpenAICompatibleProvider) completeOnce(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	msgs := truncateCompletionMessages(req.Messages, MaxContextBytes)
	openaiMsgs := make([]openai.ChatCompletionMessage, len(msgs))
	for i, m := range msgs {
		openaiMsgs[i] = openai.ChatCompletionMessage{Role: m.Role, Content: m.Content}
	}

	maxTokens := clampMaxTokens(req.MaxTokens)
	resp, err := p.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:       p.model,
		Messages:    openaiMsgs,
		Temperature: req.Temperature,
		MaxTokens:   maxTokens,
	})
	if err != nil {
		// Часть моделей (NVIDIA NIM, Groq) отклоняет max_tokens 400-й ошибкой
		// с указанием лимита — повторяем один раз с разрешённым значением.
		if limit := retryMaxTokensFromError(err, maxTokens); limit > 0 {
			resp, err = p.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
				Model:       p.model,
				Messages:    openaiMsgs,
				Temperature: req.Temperature,
				MaxTokens:   limit,
			})
		}
	}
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
		return nil, fmt.Errorf("openai-compatible provider not configured")
	}

	start := time.Now()
	spanCtx, span := p.genaiSpan(ctx, req)
	msgs := truncateCompletionMessages(req.Messages, MaxContextBytes)
	openaiMsgs := make([]openai.ChatCompletionMessage, len(msgs))
	for i, m := range msgs {
		openaiMsgs[i] = openai.ChatCompletionMessage{Role: m.Role, Content: m.Content}
	}

	stream, err := p.client.CreateChatCompletionStream(spanCtx, openai.ChatCompletionRequest{
		Model:       p.model,
		Messages:    openaiMsgs,
		Temperature: req.Temperature,
		MaxTokens:   clampMaxTokens(req.MaxTokens),
	})
	if err != nil {
		if span != nil {
			span.SetStatus(codes.Error, err.Error())
			span.RecordError(err)
			span.End()
		}
		p.recordAIMetrics(time.Since(start), Usage{}, err, req.Purpose)
		return nil, fmt.Errorf("complete stream: %w", err)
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
				ch <- StreamChunk{Done: true, Error: err}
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
