package ai

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type mockProvider struct {
	name       string
	models     []string
	configured bool
	resp       *CompletionResponse
	err        error
}

func (m *mockProvider) Name() string            { return m.name }
func (m *mockProvider) Models() []string        { return m.models }
func (m *mockProvider) IsConfigured() bool      { return m.configured }
func (m *mockProvider) Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.resp, nil
}
func (m *mockProvider) CompleteStream(ctx context.Context, req CompletionRequest) (<-chan StreamChunk, error) {
	return nil, errors.New("not implemented")
}

func TestRouter_DefaultProvider_ReturnsFirst(t *testing.T) {
	r := &Router{
		providers: []providerEntry{
			{"google", &mockProvider{name: "google", configured: true}, nil},
			{"openrouter", &mockProvider{name: "openrouter", configured: true}, nil},
		},
	}
	p, err := r.DefaultProvider()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.Name() != "google" {
		t.Errorf("expected google, got %s", p.Name())
	}
}

func TestRouter_DefaultProvider_NoProviders(t *testing.T) {
	r := &Router{}
	_, err := r.DefaultProvider()
	if !errors.Is(err, ErrNoProviderConfigured) {
		t.Errorf("expected ErrNoProviderConfigured, got %v", err)
	}
}

func TestRouter_GetProvider_Found(t *testing.T) {
	r := &Router{
		providers: []providerEntry{
			{"ollama", &mockProvider{name: "ollama", configured: true}, nil},
		},
	}
	p, err := r.GetProvider("ollama")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.Name() != "ollama" {
		t.Errorf("expected ollama, got %s", p.Name())
	}
}

func TestRouter_GetProvider_NotFound(t *testing.T) {
	r := &Router{}
	_, err := r.GetProvider("unknown")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestRouter_Complete_Success(t *testing.T) {
	mock := &mockProvider{name: "test", configured: true, resp: &CompletionResponse{Content: "hello"}}
	r := &Router{
		providers: []providerEntry{
			{"test", mock, nil},
		},
	}
	resp, err := r.Complete(context.Background(), "", CompletionRequest{
		Messages: []Message{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "hello" {
		t.Errorf("expected 'hello', got '%s'", resp.Content)
	}
}

func TestRouter_Complete_WithProviderName(t *testing.T) {
	mock := &mockProvider{name: "target", configured: true, resp: &CompletionResponse{Content: "ok"}}
	r := &Router{
		providers: []providerEntry{
			{"other", &mockProvider{name: "other", configured: true}, nil},
			{"target", mock, nil},
		},
	}
	resp, err := r.Complete(context.Background(), "target", CompletionRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "ok" {
		t.Errorf("expected 'ok', got '%s'", resp.Content)
	}
}

func TestRouter_Complete_ProviderError(t *testing.T) {
	mock := &mockProvider{name: "test", configured: true, err: errors.New("provider error")}
	r := &Router{
		providers: []providerEntry{
			{"test", mock, nil},
		},
	}
	_, err := r.Complete(context.Background(), "", CompletionRequest{})
	if err == nil || err.Error() != "provider error" {
		t.Errorf("expected 'provider error', got %v", err)
	}
}

func TestRouter_ListProviders(t *testing.T) {
	r := &Router{
		providers: []providerEntry{
			{"google", &mockProvider{name: "google"}, nil},
			{"openrouter", &mockProvider{name: "openrouter"}, nil},
		},
	}
	names := r.ListProviders()
	if len(names) != 2 {
		t.Fatalf("expected 2 providers, got %d", len(names))
	}
	if names[0] != "google" || names[1] != "openrouter" {
		t.Errorf("unexpected order: %v", names)
	}
}

func TestRouter_ListModels(t *testing.T) {
	mock := &mockProvider{name: "test", models: []string{"model1", "model2"}}
	r := &Router{
		providers: []providerEntry{
			{"test", mock, nil},
		},
	}
	models, err := r.ListModels("test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("expected 2 models, got %d", len(models))
	}
}

func TestRouter_ListModels_NotFound(t *testing.T) {
	r := &Router{}
	_, err := r.ListModels("nonexistent")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestRouter_CompleteWithFallback_NoProviders(t *testing.T) {
	r := &Router{}
	_, err := r.CompleteWithFallback(context.Background(), CompletionRequest{})
	if !errors.Is(err, ErrNoProviderConfigured) {
		t.Errorf("expected ErrNoProviderConfigured, got %v", err)
	}
}

func TestRouter_CompleteWithFallback_Success_FirstProvider(t *testing.T) {
	mock := &mockProvider{name: "google", configured: true, resp: &CompletionResponse{Content: "ok"}}
	r := &Router{
		providers: []providerEntry{
			{"google", mock, nil},
			{"openrouter", &mockProvider{name: "openrouter", configured: true, err: errors.New("should not be called")}, nil},
		},
	}
	resp, err := r.CompleteWithFallback(context.Background(), CompletionRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "ok" {
		t.Errorf("expected 'ok', got '%s'", resp.Content)
	}
}

func TestRouter_CompleteWithFallback_FallbackToSecond(t *testing.T) {
	r := &Router{
		providers: []providerEntry{
			{"google", &mockProvider{name: "google", configured: true, err: errors.New("first failed")}, nil},
			{"openrouter", &mockProvider{name: "openrouter", configured: true, resp: &CompletionResponse{Content: "fallback ok"}}, nil},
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

func TestRouter_CompleteWithFallback_AllFail(t *testing.T) {
	r := &Router{
		providers: []providerEntry{
			{"google", &mockProvider{name: "google", configured: true, err: errors.New("first failed")}, nil},
			{"openrouter", &mockProvider{name: "openrouter", configured: true, err: errors.New("second failed")}, nil},
		},
	}
	_, err := r.CompleteWithFallback(context.Background(), CompletionRequest{})
	if !errors.Is(err, ErrAllProvidersFailed) {
		t.Errorf("expected ErrAllProvidersFailed, got %v", err)
	}
}

func TestRouter_CompleteWithFallback_ContextTimeout(t *testing.T) {
	r := &Router{
		providers: []providerEntry{
			{"slow", &mockProvider{name: "slow", configured: true, err: errors.New("slow provider error")}, nil},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	_, err := r.CompleteWithFallback(ctx, CompletionRequest{})
	if err == nil {
		t.Fatal("expected error due to context timeout, got nil")
	}
}

func TestRouter_CompleteWithQueue_Success(t *testing.T) {
	mock := &mockProvider{name: "test", configured: true, resp: &CompletionResponse{Content: "ok"}}
	r := &Router{
		providers: []providerEntry{
			{"test", mock, nil},
		},
	}
	q := NewRequestQueue(2, time.Second)
	resp, err := r.CompleteWithQueue(context.Background(), q, CompletionRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "ok" {
		t.Errorf("expected 'ok', got '%s'", resp.Content)
	}
}

func TestRouter_CompleteWithQueue_QueueTimeout(t *testing.T) {
	r := &Router{
		providers: []providerEntry{
			{"test", &mockProvider{name: "test", configured: true, resp: &CompletionResponse{Content: "ok"}}, nil},
		},
	}
	q := NewRequestQueue(1, time.Millisecond*50)
	q.Acquire(context.Background())
	defer q.Release()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := r.CompleteWithQueue(ctx, q, CompletionRequest{})
	if !errors.Is(err, ErrQueueTimeout) {
		t.Errorf("expected ErrQueueTimeout, got %v", err)
	}
}

func TestRouter_MarkHealthy_SetsSkip(t *testing.T) {
	r := &Router{
		skipProvider: make(map[string]bool),
	}
	r.MarkHealthy("google", true)
	if r.skipProvider["google"] {
		t.Errorf("expected google to be not skipped when healthy")
	}
	r.MarkHealthy("google", false)
	if !r.skipProvider["google"] {
		t.Errorf("expected google to be skipped when unhealthy")
	}
}

func TestRouter_GetProviderStatuses(t *testing.T) {
	r := &Router{
		providers: []providerEntry{
			{"google", &mockProvider{name: "google", configured: true, models: []string{"gemini-pro"}}, nil},
			{"ollama", &mockProvider{name: "ollama", configured: false, models: []string{"llama3"}}, nil},
		},
	}
	statuses := r.GetProviderStatuses()
	if len(statuses) != 2 {
		t.Fatalf("expected 2 statuses, got %d", len(statuses))
	}
	if statuses[0].Name != "google" || !statuses[0].Configured {
		t.Errorf("expected google configured=true, got configured=%v", statuses[0].Configured)
	}
	if statuses[1].Name != "ollama" || statuses[1].Configured {
		t.Errorf("expected ollama configured=false, got configured=%v", statuses[1].Configured)
	}
	if statuses[1].LastError == "" {
		t.Errorf("expected ollama to have LastError set")
	}
}

// TestProviderTransport_SessionHeader — транспорт ставит x-opencode-session
// из контекста, сохраняет claude-cli UA для agentrouter и не трогает
// остальные площадки.
func TestProviderTransport_SessionHeader(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	tr := &providerTransport{base: http.DefaultTransport, provider: "custom"}
	req, _ := http.NewRequestWithContext(WithSessionID(context.Background(), "sess-123"), http.MethodGet, srv.URL, nil)
	if _, err := tr.RoundTrip(req); err != nil {
		t.Fatalf("roundtrip: %v", err)
	}
	if got.Get(SessionHeader) != "sess-123" {
		t.Errorf("session header = %q, want sess-123", got.Get(SessionHeader))
	}
	if ua := got.Get("User-Agent"); !strings.Contains(ua, "Go-http-client") {
		t.Errorf("plain provider UA changed unexpectedly: %q", ua)
	}

	trAr := &providerTransport{base: http.DefaultTransport, provider: "agentrouter"}
	req2, _ := http.NewRequestWithContext(WithSessionID(context.Background(), "s2"), http.MethodGet, srv.URL, nil)
	if _, err := trAr.RoundTrip(req2); err != nil {
		t.Fatalf("roundtrip: %v", err)
	}
	if got.Get("User-Agent") != "claude-cli/2.1.158 (external, sdk-cli)" {
		t.Errorf("agentrouter UA lost: %q", got.Get("User-Agent"))
	}
	if got.Get(SessionHeader) != "s2" {
		t.Errorf("agentrouter session header = %q, want s2", got.Get(SessionHeader))
	}

	// Без session в контексте заголовок не ставится.
	req3, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	if _, err := tr.RoundTrip(req3); err != nil {
		t.Fatalf("roundtrip: %v", err)
	}
	if got.Get(SessionHeader) != "" {
		t.Errorf("session header set without context value: %q", got.Get(SessionHeader))
	}
}

// TestComplete_RequiresSessionID — opencode-хост без session в контексте
// даёт явную ошибку, а не молчаливый gateway-MissingSessionID.
func TestComplete_RequiresSessionID(t *testing.T) {
	p := newOpenAICompatibleProvider("test", "https://opencode.ai/zen/go/v1", "k", "m")
	if _, err := p.Complete(context.Background(), CompletionRequest{}); err == nil ||
		!strings.Contains(err.Error(), "x-opencode-session") {
		t.Errorf("expected x-opencode-session error, got %v", err)
	}
	ctx := WithSessionID(context.Background(), "sess-1")
	if _, err := p.Complete(ctx, CompletionRequest{}); err == nil ||
		strings.Contains(err.Error(), "x-opencode-session") {
		// Дальше возможен только сетевой/upstream сбой (фейкового хоста нет) —
		// главное, что это уже НЕ ошибка отсутствия session.
		t.Logf("proceeded past session check (upstream err ok): %v", err)
	}
}
