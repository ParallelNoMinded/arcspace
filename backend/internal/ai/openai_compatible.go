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

	msgs := make([]openai.ChatCompletionMessage, len(req.Messages))
	for i, m := range req.Messages {
		msgs[i] = openai.ChatCompletionMessage{Role: m.Role, Content: m.Content}
	}

	resp, err := p.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:       p.model,
		Messages:    msgs,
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

	msgs := make([]openai.ChatCompletionMessage, len(req.Messages))
	for i, m := range req.Messages {
		msgs[i] = openai.ChatCompletionMessage{Role: m.Role, Content: m.Content}
	}

	stream, err := p.client.CreateChatCompletionStream(ctx, openai.ChatCompletionRequest{
		Model:       p.model,
		Messages:    msgs,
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
