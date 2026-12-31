package api

import "arcspace/backend/internal/tokens"

// Подсчёт токенов вынесен в internal/tokens (ADR-068, B1 MR-9);
// здесь — алиасы и обёртки для совместимости вызовов из internal/api.

const (
	MaxContextTokens  = tokens.MaxContextTokens
	MaxResponseTokens = tokens.MaxResponseTokens
	MinResponseTokens = tokens.MinResponseTokens
	MaxAPIMapTokens   = tokens.MaxAPIMapTokens
)

// TokenPlan — план лимита ответа и числа частей.
type TokenPlan = tokens.TokenPlan

// CountTokens считает токены через tiktoken (cl100k_base), fallback — char/4.
func CountTokens(text string) int { return tokens.CountTokens(text) }

// PlanTokens возвращает max_tokens для ответа AI.
func PlanTokens(prompt string) TokenPlan { return tokens.PlanTokens(prompt) }
