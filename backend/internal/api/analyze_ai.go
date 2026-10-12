package api

import (
	"context"
	"log/slog"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/promptcore"
)

// systemMessage — единый системный промпт генерации архитектуры (internal/promptcore).
const systemMessage = promptcore.System

// callAIPurpose — то же, но с меткой задачи для метрик/трейсов расхода.
func callAIPurpose(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, promptText string, maxTokens int, purpose string, providerName ...string) (*ai.CompletionResponse, error) {
	provider := ""
	if len(providerName) > 0 {
		provider = providerName[0]
	}
	return completeGeneration(ctx, queue, router, provider, ai.CompletionRequest{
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
	return completeGeneration(ctx, queue, router, provider, ai.CompletionRequest{
		Messages: []ai.Message{
			{Role: "system", Content: systemMessage},
			{Role: "user", Content: promptText},
		},
		Temperature:    GenerationTemperature,
		Deterministic:  true,
		MaxTokens:      maxTokens,
		Purpose:        purpose,
		ResponseFormat: rf,
	})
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
