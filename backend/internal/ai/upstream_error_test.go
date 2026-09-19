package ai

import (
	"errors"
	"strings"
	"testing"

	"github.com/sashabaranov/go-openai"
)

func TestUpstreamErrorHint(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"plain", "Insufficient credits", "Insufficient credits"},
		{"openai json", `{"error":{"message":"You exceeded your quota","code":402}}`, "You exceeded your quota"},
		{"openrouter raw", `{"error":{"message":"Provider returned error","code":502,"metadata":{"raw":"upstream error: 402"}}}`, "Provider returned error; raw: upstream error: 402"},
		{"error as string", `{"error":"flat message"}`, `"flat message"`},
		{"long truncated", strings.Repeat("х", 400), strings.Repeat("х", 300) + "..."},
	}
	for _, c := range cases {
		if got := upstreamErrorHint([]byte(c.in)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestKeyLast4(t *testing.T) {
	if got := keyLast4("sk-or-v1-abcdef1234567890"); got != "7890" {
		t.Errorf("keyLast4 tail: got %q", got)
	}
	if got := keyLast4("abc"); got != "****" {
		t.Errorf("keyLast4 short: got %q", got)
	}
}

func TestWrapUpstream_RequestError(t *testing.T) {
	p := &OpenAICompatibleProvider{name: "groq"}
	err := &openai.RequestError{
		HTTPStatusCode: 402,
		Body:           []byte(`{"error":{"message":"You exceeded your quota","code":"insufficient_quota"}}`),
	}
	wrapped := p.wrapUpstream("complete", err)
	if !strings.Contains(wrapped.Error(), "groq") {
		t.Errorf("missing provider name in %q", wrapped)
	}
	if !strings.Contains(wrapped.Error(), "402") {
		t.Errorf("missing status code in %q", wrapped)
	}
	if !strings.Contains(wrapped.Error(), "You exceeded your quota") {
		t.Errorf("missing upstream hint in %q", wrapped)
	}
	if !errors.Is(wrapped, err) {
		t.Error("wrapUpstream must preserve the original error chain")
	}
}

func TestWrapUpstream_PlainError(t *testing.T) {
	p := &OpenAICompatibleProvider{name: "ollama"}
	base := errors.New("connection refused")
	wrapped := p.wrapUpstream("complete stream", base)
	if !strings.Contains(wrapped.Error(), "ollama") || !strings.Contains(wrapped.Error(), "connection refused") {
		t.Errorf("unexpected wrapped message: %q", wrapped)
	}
	if !errors.Is(wrapped, base) {
		t.Error("wrapUpstream must preserve the original error chain")
	}
}
