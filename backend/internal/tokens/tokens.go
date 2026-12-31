// Package tokens — подсчёт токенов и планирование лимита ответа AI.
// Вынесено из internal/api (ADR-068, B1 MR-9).
package tokens

import (
	"math"
	"strings"

	"github.com/pkoukk/tiktoken-go"
)

const (
	// MaxContextTokens — максимальный контекст модели.
	MaxContextTokens = 100000
	// MaxResponseTokens — максимальный лимит ответа.
	MaxResponseTokens = 24000
	// MinResponseTokens — минимальный лимит ответа.
	MinResponseTokens = 8000
	// MaxAPIMapTokens — для генерации OpenAPI-спеки: YAML-контент объёмнее
	// PlantUML и часто не умещается в стандартный лимит 24K токенов.
	MaxAPIMapTokens = 24000
)

var tke *tiktoken.Tiktoken

func init() {
	var err error
	tke, err = tiktoken.GetEncoding("cl100k_base")
	if err != nil {
		tke = nil
	}
}

// CountTokens считает токены через tiktoken (cl100k_base), fallback — char/4.
func CountTokens(text string) int {
	if tke != nil {
		return len(tke.Encode(text, nil, nil))
	}
	return len(strings.Fields(text)) + len(text)/4
}

// TokenPlan — план лимита ответа и числа частей.
type TokenPlan struct {
	MaxTokens int
	Chunks    int
}

// PlanTokens возвращает max_tokens для ответа AI.
// Если промпт слишком большой — возвращает части для чанкинга.
func PlanTokens(prompt string) TokenPlan {
	promptTokens := CountTokens(prompt)
	available := MaxContextTokens - promptTokens
	if available > MaxResponseTokens {
		available = MaxResponseTokens
	}
	if available >= MinResponseTokens {
		return TokenPlan{MaxTokens: available, Chunks: 1}
	}
	// Нужен чанкинг: разбиваем промпт на части.
	chunks := int(math.Ceil(float64(MinResponseTokens) / float64(available)))
	if chunks < 2 {
		chunks = 2
	}
	if chunks > 4 {
		chunks = 4
	}
	return TokenPlan{MaxTokens: MinResponseTokens, Chunks: chunks}
}
