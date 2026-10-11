package ai

import "context"

type Message struct {
	Role    string
	Content string
}
// ResponseFormatType определяет режим ответа модели.
// json_object заставляет модель гарантированно возвращать валидный JSON
// (независимо от max_tokens), что критично для объёмных OpenAPI-спек.
type ResponseFormatType string

const (
	ResponseFormatJSONObject ResponseFormatType = "json_object"
	ResponseFormatText       ResponseFormatType = "text"
)

type ResponseFormat struct {
	Type ResponseFormatType
}



type CompletionRequest struct {
	Messages    []Message
	ResponseFormat *ResponseFormat

	Temperature float32
	// Deterministic — генерация артефактов (ADR-040): Temperature 0 уходит
	// провайдеру явно, а не опускается как «не задано».
	Deterministic bool
	MaxTokens     int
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