package tokens

import (
	"strings"
	"testing"
)

func TestCountTokens(t *testing.T) {
	// Пустой текст — 0 токенов.
	if got := CountTokens(""); got != 0 {
		t.Errorf("CountTokens(empty) = %d, want 0", got)
	}
	// Непустой текст — положительное число.
	if got := CountTokens("Hello, world!"); got <= 0 {
		t.Errorf("CountTokens(text) = %d, want > 0", got)
	}
	// Длинный текст — больше токенов, чем короткий.
	short := CountTokens("привет")
	long := CountTokens(strings.Repeat("привет ", 100))
	if long <= short {
		t.Errorf("long (%d) must be > short (%d)", long, short)
	}
}

func TestPlanTokensSmallPrompt(t *testing.T) {
	plan := PlanTokens("короткий промпт")
	if plan.Chunks != 1 {
		t.Errorf("Chunks = %d, want 1", plan.Chunks)
	}
	if plan.MaxTokens != MaxResponseTokens {
		t.Errorf("MaxTokens = %d, want %d", plan.MaxTokens, MaxResponseTokens)
	}
}

// Большой промпт — чанкинг.
func TestPlanTokensLargePrompt(t *testing.T) {
	// Промпт, съедающий почти весь контекст: доступно меньше MinResponseTokens.
	big := strings.Repeat("токен ", MaxContextTokens)
	plan := PlanTokens(big)
	if plan.Chunks < 2 {
		t.Errorf("Chunks = %d, want >= 2", plan.Chunks)
	}
	if plan.Chunks > 4 {
		t.Errorf("Chunks = %d, want <= 4", plan.Chunks)
	}
	if plan.MaxTokens != MinResponseTokens {
		t.Errorf("MaxTokens = %d, want %d", plan.MaxTokens, MinResponseTokens)
	}
}

// Промпт больше контекста — всё равно не паникует.
func TestPlanTokensOverflow(t *testing.T) {
	huge := strings.Repeat("токен ", MaxContextTokens*2)
	plan := PlanTokens(huge)
	if plan.Chunks < 2 || plan.Chunks > 4 {
		t.Errorf("Chunks = %d, want 2..4", plan.Chunks)
	}
	if plan.MaxTokens != MinResponseTokens {
		t.Errorf("MaxTokens = %d, want %d", plan.MaxTokens, MinResponseTokens)
	}
}

// Константы согласованы.
func TestConstants(t *testing.T) {
	if MaxContextTokens <= MaxResponseTokens {
		t.Errorf("MaxContextTokens (%d) must be > MaxResponseTokens (%d)", MaxContextTokens, MaxResponseTokens)
	}
	if MaxResponseTokens < MinResponseTokens {
		t.Errorf("MaxResponseTokens (%d) must be >= MinResponseTokens (%d)", MaxResponseTokens, MinResponseTokens)
	}
	if MaxAPIMapTokens <= 0 {
		t.Errorf("MaxAPIMapTokens = %d, want > 0", MaxAPIMapTokens)
	}
}
