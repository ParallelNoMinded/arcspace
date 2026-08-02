package ai

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestIsRetryableUpstreamError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"timeout", errors.New("context deadline exceeded"), true},
		{"503", errors.New("upstream error: 503"), true},
		{"504", errors.New("upstream error: 504"), true},
		{"429", errors.New("rate limited: 429"), true},
		{"connection reset", errors.New("read: connection reset by peer"), true},
		{"400", errors.New("invalid request: 400"), false},
		{"401", errors.New("unauthorized: 401"), false},
		{"parse error", errors.New("json: cannot unmarshal"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isRetryableUpstreamError(c.err); got != c.want {
				t.Errorf("isRetryableUpstreamError(%v) = %v, want %v", c.err, got, c.want)
			}
		})
	}
}

func TestIsRetryableStatus(t *testing.T) {
	for _, code := range []int{429, 500, 502, 503, 504} {
		if !isRetryableStatus(code) {
			t.Errorf("isRetryableStatus(%d) = false, want true", code)
		}
	}
	for _, code := range []int{400, 401, 403, 404, 422} {
		if isRetryableStatus(code) {
			t.Errorf("isRetryableStatus(%d) = true, want false", code)
		}
	}
}

func TestRouter_CompleteWithFallback_ModelFallback(t *testing.T) {
	oldDelay := providerRetryDelay
	providerRetryDelay = time.Millisecond
	defer func() { providerRetryDelay = oldDelay }()

	primary := &mockProvider{name: "primary", models: []string{"model-550b"}, configured: true,
		err: errors.New("upstream error: 503")}
	fallback := &mockProvider{name: "fallback", models: []string{"model-120b"}, configured: true,
		resp: &CompletionResponse{Content: "fallback ok"}}
	r := &Router{
		providers: []providerEntry{
			{"nvidia", primary, fallback},
		},
	}

	resp, err := r.CompleteWithFallback(context.Background(), CompletionRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "fallback ok" {
		t.Errorf("expected 'fallback ok', got '%s'", resp.Content)
	}
}

func TestRouter_CompleteWithFallback_ModelFallback_SkipNonRetryable(t *testing.T) {
	fallback := &mockProvider{name: "fallback", models: []string{"model-120b"}, configured: true,
		err: errors.New("fallback should not be called")}
	primary := &mockProvider{name: "primary", models: []string{"model-550b"}, configured: true,
		err: errors.New("invalid request: 400")}
	r := &Router{
		providers: []providerEntry{
			{"nvidia", primary, fallback},
		},
	}

	_, err := r.CompleteWithFallback(context.Background(), CompletionRequest{})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "invalid request: 400") {
		t.Errorf("expected primary error, got %v", err)
	}
}

func TestRouter_CompleteWithFallback_ModelFallback_Timeout(t *testing.T) {
	primary := &mockProvider{name: "primary", models: []string{"model-550b"}, configured: true,
		err: errors.New("context deadline exceeded")}
	fallback := &mockProvider{name: "fallback", models: []string{"model-120b"}, configured: true,
		resp: &CompletionResponse{Content: "fallback ok"}}
	r := &Router{
		providers: []providerEntry{
			{"nvidia", primary, fallback},
		},
	}

	resp, err := r.CompleteWithFallback(context.Background(), CompletionRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "fallback ok" {
		t.Errorf("expected 'fallback ok', got '%s'", resp.Content)
	}
}

func TestRouter_CompleteWithFallback_ModelFallback_AllFail(t *testing.T) {
	primary := &mockProvider{name: "primary", models: []string{"model-550b"}, configured: true,
		err: errors.New("context deadline exceeded")}
	fallback := &mockProvider{name: "fallback", models: []string{"model-120b"}, configured: true,
		err: errors.New("context deadline exceeded")}
	r := &Router{
		providers: []providerEntry{
			{"nvidia", primary, fallback},
		},
	}

	_, err := r.CompleteWithFallback(context.Background(), CompletionRequest{})
	if !errors.Is(err, ErrAllProvidersFailed) {
		t.Errorf("expected ErrAllProvidersFailed, got %v", err)
	}
}

func TestRouter_Complete_ModelFallback(t *testing.T) {
	primary := &mockProvider{name: "primary", models: []string{"model-550b"}, configured: true,
		err: errors.New("context deadline exceeded")}
	fallback := &mockProvider{name: "fallback", models: []string{"model-120b"}, configured: true,
		resp: &CompletionResponse{Content: "fallback ok"}}
	r := &Router{
		providers: []providerEntry{
			{"nvidia", primary, fallback},
		},
	}

	resp, err := r.Complete(context.Background(), "nvidia", CompletionRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "fallback ok" {
		t.Errorf("expected 'fallback ok', got '%s'", resp.Content)
	}
}
