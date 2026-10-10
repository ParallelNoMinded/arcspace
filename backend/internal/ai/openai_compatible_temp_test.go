package ai

import "testing"

func TestChatTemperature(t *testing.T) {
	if got := chatTemperature(CompletionRequest{Temperature: 0, Deterministic: true}); got <= 0 {
		t.Fatalf("deterministic zero must be sent as positive epsilon, got %v", got)
	}
	if got := chatTemperature(CompletionRequest{Temperature: 0}); got != 0 {
		t.Fatalf("unset temperature must stay 0 (omitted), got %v", got)
	}
	if got := chatTemperature(CompletionRequest{Temperature: 0.3, Deterministic: true}); got != 0.3 {
		t.Fatalf("explicit temperature kept, got %v", got)
	}
}
