package ai

import "context"

type Message struct {
	Role    string
	Content string
}

type CompletionRequest struct {
	Messages    []Message
	Temperature float32
	MaxTokens   int
	// Purpose — семантическая метка вызова («diagram.c1», «wbs.tasks»,
	// «analyze», «chat»...). Используется в метриках и LLM-трейсах (Phoenix)
	// для разбивки расходов по задачам.
	Purpose string
}

type CompletionResponse struct {
	Content string
	Model   string
	Usage   Usage
}

type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

type ProviderStatus struct {
	Name       string   `json:"name"`
	Configured bool     `json:"configured"`
	Model      string   `json:"model"`
	LastError  string   `json:"lastError,omitempty"`
	Models     []string `json:"models"`
}

type StreamChunk struct {
	Content string
	Done    bool
	Error   error
}

type Provider interface {
	Name() string
	Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error)
	CompleteStream(ctx context.Context, req CompletionRequest) (<-chan StreamChunk, error)
	Models() []string
	IsConfigured() bool
}