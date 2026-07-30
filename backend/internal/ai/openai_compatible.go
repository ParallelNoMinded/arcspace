package ai

import (
	"context"
	"fmt"
	"net/http"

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
		MaxTokens:   req.MaxTokens,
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
		MaxTokens:   req.MaxTokens,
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
