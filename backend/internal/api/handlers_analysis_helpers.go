package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"arcspace/backend/internal/ai"
)

func cleanAIJSON(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

func callAI(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, promptText string, maxTokens int) (*ai.CompletionResponse, error) {
	return router.CompleteWithQueue(ctx, queue, ai.CompletionRequest{
		Messages:    []ai.Message{{Role: "user", Content: promptText}},
		Temperature: 0.3,
		MaxTokens:   maxTokens,
	})
}

func parseC4Response(raw string) *C4Diagram {
	cleaned := cleanAIJSON(raw)

	var parsed struct {
		D2Code  string `json:"d2Code"`
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		slog.Warn("parseC4Response failed", "error", err)
		return nil
	}
	if parsed.D2Code == "" {
		return nil
	}
	return &C4Diagram{D2Code: parsed.D2Code, Summary: parsed.Summary}
}

func parseArrayResponse[T any](raw string, key string) []T {
	cleaned := cleanAIJSON(raw)

	var parsed map[string]json.RawMessage
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return nil
	}
	rawArr, ok := parsed[key]
	if !ok {
		return nil
	}
	var result []T
	if err := json.Unmarshal(rawArr, &result); err != nil {
		return nil
	}
	return result
}
