package api

import (
	"math"
	"strings"
)

const (
	MaxContextTokens  = 16000
	MaxResponseTokens = 12000
	MinResponseTokens = 4000
)

// CountTokens приблизительно считает токены (char/4).
func CountTokens(text string) int {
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
	// Делим по словам (пробелам)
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
		part := strings.Join(words[i:end], " ")
		if i > 0 {
			// Добавляем перекрытие с предыдущей частью (20% контекста)
			overlapStart := i - chunkSize/5
			if overlapStart < 0 {
				overlapStart = 0
			}
			overlap := strings.Join(words[overlapStart:i], " ")
			part = overlap + "\n[ПРОДОЛЖЕНИЕ]\n" + part
		}
		parts = append(parts, part)
	}
	return parts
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
