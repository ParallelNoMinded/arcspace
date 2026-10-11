package api

import (
	"context"
	"log/slog"

	"arcspace/backend/internal/ai"
)

const systemMessage = `You are a senior system architect.
Generate C4 architecture diagrams (PlantUML), WBS structure (phases, epics, stories), and tasks.
All artifacts of one project describe ONE architecture: reuse element identifiers exactly as given in the architecture registry.
All text values in responses must be in Russian. Все текстовые значения — на русском языке.
JSON keys must remain in English. All output must be valid JSON.`

func callAI(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, promptText string, maxTokens int, providerName ...string) (*ai.CompletionResponse, error) {
	return callAIPurpose(ctx, queue, router, promptText, maxTokens, "", providerName...)
}

// callAIPurpose — то же, но с меткой задачи для метрик/трейсов расхода.
func callAIPurpose(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, promptText string, maxTokens int, purpose string, providerName ...string) (*ai.CompletionResponse, error) {
	provider := ""
	if len(providerName) > 0 {
		provider = providerName[0]
	}
	return router.CompleteWithQueuePreferred(ctx, queue, provider, ai.CompletionRequest{
		Messages: []ai.Message{
			{Role: "system", Content: systemMessage},
			{Role: "user", Content: promptText},
		},
		Temperature:   GenerationTemperature,
		Deterministic: true,
		MaxTokens:     maxTokens,
		Purpose:       purpose,
	})
}

// callAIWithChunkingPurposeWithResponseFormat — версия с JSON object mode
// (для OpenAPI-генерации). Использует MaxAPIMapTokens токенов и json_object.
func callAIWithChunkingPurposeWithResponseFormat(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, promptText string, purpose string, maxTokens int, rf *ai.ResponseFormat, providerName ...string) (*ai.CompletionResponse, error) {
	provider := ""
	if len(providerName) > 0 {
		provider = providerName[0]
	}
	return router.CompleteWithQueuePreferred(ctx, queue, provider, ai.CompletionRequest{
		Messages: []ai.Message{
			{Role: "system", Content: systemMessage},
			{Role: "user", Content: promptText},
		},
		Temperature:    GenerationTemperature,
		Deterministic:  true,
		MaxTokens:    maxTokens,
		Purpose:      purpose,
		ResponseFormat: rf,
	})
}

func callAIWithChunking(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, promptText string, providerName ...string) (*ai.CompletionResponse, error) {
	return callAIWithChunkingPurpose(ctx, queue, router, promptText, "", providerName...)
}

// callAIWithChunkingPurpose — версия с меткой задачи (diagram.c1, wbs.tasks и т.д.).
func callAIWithChunkingPurpose(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, promptText string, purpose string, providerName ...string) (*ai.CompletionResponse, error) {
	plan := PlanTokens(promptText)
	maxTokens := plan.MaxTokens
	if plan.Chunks > 1 {
		slog.Warn("prompt exceeds context limit — sending as single call with reduced max_tokens",
			"prompt_tokens", CountTokens(promptText),
			"max_context", MaxContextTokens,
			"max_tokens", MinResponseTokens)
		maxTokens = MinResponseTokens
	}
	return callAIPurpose(ctx, queue, router, promptText, maxTokens, purpose, providerName...)
}
