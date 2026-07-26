package api

import (
	"context"
	"log/slog"

	"arcspace/backend/internal/ai"
)

const systemMessage = `You are GLM-5.2, running in "Max-Effort System Architect" mode.
Generate C4 architecture diagrams (PlantUML), WBS structure (phases, epics, stories), and tasks.
All text values in responses must be in Russian. Все текстовые значения — на русском языке.
JSON keys must remain in English. All output must be valid JSON.`

func callAI(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, promptText string, maxTokens int) (*ai.CompletionResponse, error) {
	return router.CompleteWithQueue(ctx, queue, ai.CompletionRequest{
		Messages: []ai.Message{
			{Role: "system", Content: systemMessage},
			{Role: "user", Content: promptText},
		},
		Temperature: 0.3,
		MaxTokens:   maxTokens,
	})
}

func callAIWithChunking(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, promptText string) (*ai.CompletionResponse, error) {
	plan := PlanTokens(promptText)
	if plan.Chunks <= 1 {
		return callAI(ctx, queue, router, promptText, plan.MaxTokens)
	}

	slog.Warn("prompt chunking", "chunks", plan.Chunks)
	parts := SplitPrompt(promptText, plan.Chunks)
	var results []string
	for i, part := range parts {
		resp, err := callAI(ctx, queue, router, part, plan.MaxTokens)
		if err != nil {
			slog.Warn("chunk failed", "chunk", i, "error", err)
			return nil, err
		}
		results = append(results, resp.Content)
	}
	full := StitchResults(results)
	return &ai.CompletionResponse{Content: full}, nil
}
