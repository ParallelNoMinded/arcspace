package api

import (
	"math"
	"strings"

	"github.com/pkoukk/tiktoken-go"
)

const (
	MaxContextTokens  = 100000
	MaxResponseTokens = 24000
	MinResponseTokens = 8000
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

// CalculateMaxTokens возвращает max_tokens для ответа AI.
// Если промпт слишком большой — возвращает части для чанкинга.
type TokenPlan struct {
	MaxTokens int
	Chunks    int
}

func PlanTokens(prompt string) TokenPlan {
	promptTokens := CountTokens(prompt)
	available := MaxContextTokens - promptTokens
	if available > MaxResponseTokens {
		available = MaxResponseTokens
	}
	if available >= MinResponseTokens {
		return TokenPlan{MaxTokens: available, Chunks: 1}
	}
	// Нужен чанкинг: разбиваем промпт на части
	chunks := int(math.Ceil(float64(MinResponseTokens) / float64(available)))
	if chunks < 2 {
		chunks = 2
	}
	if chunks > 4 {
		chunks = 4
	}
	return TokenPlan{MaxTokens: MinResponseTokens, Chunks: chunks}
}

// SplitPrompt разбивает промпт на N частей для последовательной генерации.
func SplitPrompt(prompt string, chunks int) []string {
	if chunks <= 1 {
		return []string{prompt}
	}
	// Делим по секциям (## ), чтобы не ломать структуру промпта
	sections := strings.Split(prompt, "\n## ")
	if len(sections) <= 1 {
		// Fallback: нет секций — режем по словам
		words := strings.Fields(prompt)
		if len(words) == 0 {
			return []string{prompt}
		}
		chunkSize := (len(words) + chunks - 1) / chunks
		parts := make([]string, 0, chunks)
		for i := 0; i < len(words); i += chunkSize {
			end := i + chunkSize
			if end > len(words) {
				end = len(words)
			}
			parts = append(parts, strings.Join(words[i:end], " "))
		}
		return parts
	}
	// Восстанавливаем "## " для всех секций, кроме первой
	for i := 1; i < len(sections); i++ {
		sections[i] = "## " + sections[i]
	}
	chunkSize := (len(sections) + chunks - 1) / chunks
	parts := make([]string, 0, chunks)
	for i := 0; i < len(sections); i += chunkSize {
		end := i + chunkSize
		if end > len(sections) {
			end = len(sections)
		}
		parts = append(parts, strings.Join(sections[i:end], "\n"))
	}
	return parts
}

// PlanForPrompt returns a simple TokenPlan without chunking analysis.
func PlanForPrompt(typ string) TokenPlan {
	return TokenPlan{MaxTokens: 8000, Chunks: 1}
}

// StitchResults склеивает результаты чанкированного ответа.
func StitchResults(parts []string) string {
	var result strings.Builder
	for i, part := range parts {
		if i > 0 {
			// Убираем продублированный overlap
			if idx := strings.Index(part, "[ПРОДОЛЖЕНИЕ]"); idx >= 0 {
				part = part[idx+len("[ПРОДОЛЖЕНИЕ]"):]
			}
		}
		result.WriteString(strings.TrimSpace(part))
		result.WriteString("\n")
	}
	return strings.TrimSpace(result.String())
}
