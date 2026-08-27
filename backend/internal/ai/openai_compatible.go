package ai

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"

	"github.com/sashabaranov/go-openai"
)

type OpenAICompatibleProvider struct {
	client *openai.Client
	model  string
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
		client: openai.NewClientWithConfig(cfg),
		model:  model,
	}
}

// maxTokensCap — жёсткий клиентский лимит на исходящий max_tokens.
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
	return NewOpenAICompatibleProvider(baseURL, "", model)
}

func (p *OpenAICompatibleProvider) Name() string            { return "openai-compatible" }
func (p *OpenAICompatibleProvider) IsConfigured() bool      { return p.client != nil }
func (p *OpenAICompatibleProvider) Models() []string        { return []string{p.model, "gpt-4o", "gpt-4o-mini", "llama3.2", "mistral"} }

func (p *OpenAICompatibleProvider) Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	if !p.IsConfigured() {
		return nil, fmt.Errorf("openai-compatible provider not configured")
	}

	msgs := truncateCompletionMessages(req.Messages, MaxContextBytes)
	openaiMsgs := make([]openai.ChatCompletionMessage, len(msgs))
	for i, m := range msgs {
		openaiMsgs[i] = openai.ChatCompletionMessage{Role: m.Role, Content: m.Content}
	}

	resp, err := p.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:       p.model,
		Messages:    openaiMsgs,
		Temperature: req.Temperature,
		MaxTokens:   effectiveMaxTokens(req.MaxTokens, messagesByteSize(msgs)),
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
		return nil, fmt.Errorf("openai-compatible provider not configured")
	}

	msgs := truncateCompletionMessages(req.Messages, MaxContextBytes)
	openaiMsgs := make([]openai.ChatCompletionMessage, len(msgs))
	for i, m := range msgs {
		openaiMsgs[i] = openai.ChatCompletionMessage{Role: m.Role, Content: m.Content}
	}

	stream, err := p.client.CreateChatCompletionStream(ctx, openai.ChatCompletionRequest{
		Model:       p.model,
		Messages:    openaiMsgs,
		Temperature: req.Temperature,
		MaxTokens:   effectiveMaxTokens(req.MaxTokens, messagesByteSize(msgs)),
	})
	if err != nil {
		return nil, fmt.Errorf("complete stream: %w", err)
	}

	ch := make(chan StreamChunk, 64)
	go func() {
		defer stream.Close()
		defer close(ch)

		for {
			resp, err := stream.Recv()
			if err != nil {
				ch <- StreamChunk{Done: true, Error: err}
				return
			}
			if len(resp.Choices) == 0 {
				ch <- StreamChunk{Done: true}
				return
			}
			delta := resp.Choices[0].Delta
			if delta.Content != "" {
				ch <- StreamChunk{Content: delta.Content}
			}
			if resp.Choices[0].FinishReason != "" {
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
