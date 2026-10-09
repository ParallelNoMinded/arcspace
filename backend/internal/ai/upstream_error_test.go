package ai

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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

func TestNormalizeAPIKind(t *testing.T) {
	cases := map[string]string{
		"":          APIKindChat,
		"chat":      APIKindChat,
		"CHAT":      APIKindChat,
		"responses": APIKindResponses,
		"Responses": APIKindResponses,
		"messages":  APIKindMessages,
		"grpc":      APIKindChat,
		"soap":      APIKindChat,
	}
	for in, want := range cases {
		if got := NormalizeAPIKind(in); got != want {
			t.Errorf("NormalizeAPIKind(%q) = %q, want %q", in, got, want)
		}
	}
}

func newKindTestProvider(srvURL, kind string) *OpenAICompatibleProvider {
	// Как в проде: baseURL уже с суффиксом /v1.
	p := newOpenAICompatibleProvider("", srvURL+"/v1", "k", "m")
	p.apiKind = kind
	return p
}

func TestCompleteResponses_OK(t *testing.T) {
	var gotPath, gotAuth, gotSession string
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		gotSession = r.Header.Get(SessionHeader)
		b := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(b)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"r1","model":"srv-model","output":[{"type":"message","content":[{"type":"output_text","text":"hello"}]}],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}`))
	}))
	defer srv.Close()

	ctx := WithSessionID(context.Background(), "sess-9")
	p := newKindTestProvider(srv.URL, APIKindResponses)
	resp, err := p.Complete(ctx, CompletionRequest{
		Messages:  []Message{{Role: "user", Content: "hi"}},
		MaxTokens: 7,
	})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if gotPath != "/v1/responses" {
		t.Errorf("path = %q, want /v1/responses", gotPath)
	}
	if gotAuth != "Bearer k" {
		t.Errorf("auth = %q, want Bearer k", gotAuth)
	}
	if gotSession != "sess-9" {
		t.Errorf("session = %q, want sess-9", gotSession)
	}
	if !strings.Contains(gotBody, `"max_output_tokens":7`) {
		t.Errorf("max_tokens not mapped to max_output_tokens: %s", gotBody)
	}
	if resp.Content != "hello" || resp.Model != "srv-model" {
		t.Errorf("unexpected resp: %+v", resp)
	}
	if resp.Usage.PromptTokens != 10 || resp.Usage.CompletionTokens != 5 || resp.Usage.TotalTokens != 15 {
		t.Errorf("unexpected usage: %+v", resp.Usage)
	}
}

func TestCompleteResponses_UpstreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":{"message":"bad model"}}`))
	}))
	defer srv.Close()

	p := newKindTestProvider(srv.URL, APIKindResponses)
	_, err := p.Complete(WithSessionID(context.Background(), "s"), CompletionRequest{})
	if err == nil || !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "bad model") {
		t.Errorf("expected 400 with body hint, got %v", err)
	}
}

func TestCompleteAnthropic_OK(t *testing.T) {
	var gotPath, gotKey, gotVersion string
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey, gotVersion = r.Header.Get("x-api-key"), r.Header.Get("anthropic-version")
		b := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(b)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"m1","type":"message","model":"srv-m","content":[{"type":"text","text":"hi there"}],"usage":{"input_tokens":3,"output_tokens":4}}`))
	}))
	defer srv.Close()

	p := newKindTestProvider(srv.URL, APIKindMessages)
	resp, err := p.Complete(WithSessionID(context.Background(), "s"), CompletionRequest{
		Messages: []Message{
			{Role: "system", Content: "be nice"},
			{Role: "user", Content: "hi"},
		},
	})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if gotPath != "/v1/messages" {
		t.Errorf("path = %q, want /v1/messages", gotPath)
	}
	if gotKey != "k" || gotVersion != "2023-06-01" {
		t.Errorf("headers key=%q version=%q", gotKey, gotVersion)
	}
	if !strings.Contains(gotBody, `"system":"be nice"`) {
		t.Errorf("system message not extracted: %s", gotBody)
	}
	if strings.Contains(gotBody, `"role":"system"`) {
		t.Errorf("system role leaked into messages: %s", gotBody)
	}
	// temperature по умолчанию не задан — параметр слать нельзя:
	// новые модели отвечают 400 "temperature is deprecated".
	if strings.Contains(gotBody, "temperature") {
		t.Errorf("temperature must be omitted when unset: %s", gotBody)
	}
	if resp.Content != "hi there" || resp.Model != "srv-m" {
		t.Errorf("unexpected resp: %+v", resp)
	}
	if resp.Usage.PromptTokens != 3 || resp.Usage.CompletionTokens != 4 {
		t.Errorf("unexpected usage: %+v", resp.Usage)
	}
}

func TestCompleteAnthropic_TemperatureSentWhenSet(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(b)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"type":"message","model":"m","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":1,"output_tokens":1}}`))
	}))
	defer srv.Close()

	p := newKindTestProvider(srv.URL, APIKindMessages)
	_, err := p.Complete(WithSessionID(context.Background(), "s"), CompletionRequest{
		Messages:    []Message{{Role: "user", Content: "hi"}},
		Temperature: 0.7,
	})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if !strings.Contains(gotBody, `"temperature":0.7`) {
		t.Errorf("explicit temperature must be sent: %s", gotBody)
	}
}

func TestCompleteAnthropic_TemperatureRetry(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(b)
		bodies = append(bodies, string(b))
		if strings.Contains(string(b), "temperature") {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"type":"error","error":{"type":"api_error","message":"temperature is deprecated for this model"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"type":"message","model":"m","content":[{"type":"text","text":"retry-ok"}],"usage":{"input_tokens":1,"output_tokens":1}}`))
	}))
	defer srv.Close()

	p := newKindTestProvider(srv.URL, APIKindMessages)
	resp, err := p.Complete(WithSessionID(context.Background(), "s"), CompletionRequest{
		Messages:    []Message{{Role: "user", Content: "hi"}},
		Temperature: 0.3,
	})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if len(bodies) != 2 {
		t.Fatalf("expected 2 upstream attempts, got %d", len(bodies))
	}
	if !strings.Contains(bodies[0], "temperature") || strings.Contains(bodies[1], "temperature") {
		t.Errorf("first attempt must carry temperature, retry must not: %v", bodies)
	}
	if resp.Content != "retry-ok" {
		t.Errorf("unexpected content: %q", resp.Content)
	}
}

func TestStreamAnthropic_TemperatureRetry(t *testing.T) {
	var n int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		b := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(b)
		if strings.Contains(string(b), "temperature") {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"type":"error","error":{"type":"api_error","message":"temperature is deprecated"}}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		w.WriteHeader(http.StatusOK)
		fl.Flush()
		w.Write([]byte("event: content_block_delta\ndata: " + `{"type":"content_block_delta","delta":{"type":"text_delta","text":"s-ok"}}` + "\n\n"))
		fl.Flush()
		w.Write([]byte("event: message_stop\ndata: {}\n\n"))
		fl.Flush()
	}))
	defer srv.Close()

	p := newKindTestProvider(srv.URL, APIKindMessages)
	ch, err := p.CompleteStream(WithSessionID(context.Background(), "s"),
		CompletionRequest{Messages: []Message{{Role: "user", Content: "hi"}}, Temperature: 0.3})
	if err != nil {
		t.Fatalf("stream start: %v", err)
	}
	var sb strings.Builder
	for c := range ch {
		if c.Error != nil {
			t.Fatalf("stream chunk error: %v", c.Error)
		}
		sb.WriteString(c.Content)
	}
	if n != 2 {
		t.Errorf("expected 2 upstream attempts, got %d", n)
	}
	if sb.String() != "s-ok" {
		t.Errorf("stream content = %q, want s-ok", sb.String())
	}
}

func TestStreamResponses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		w.WriteHeader(http.StatusOK)
		fl.Flush()
		for _, d := range []string{
			`{"type":"response.output_text.delta","delta":"he"}`,
			`{"type":"response.output_text.delta","delta":"llo"}`,
			`{"type":"response.completed"}`,
		} {
			w.Write([]byte("event: x\ndata: " + d + "\n\n"))
			fl.Flush()
		}
	}))
	defer srv.Close()

	p := newKindTestProvider(srv.URL, APIKindResponses)
	ch, err := p.CompleteStream(WithSessionID(context.Background(), "s"),
		CompletionRequest{Messages: []Message{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("stream start: %v", err)
	}
	var sb strings.Builder
	done := false
	for c := range ch {
		if c.Error != nil {
			t.Fatalf("stream chunk error: %v", c.Error)
		}
		sb.WriteString(c.Content)
		if c.Done {
			done = true
		}
	}
	if !done {
		t.Error("stream never closed with Done")
	}
	if sb.String() != "hello" {
		t.Errorf("stream content = %q, want hello", sb.String())
	}
}

func TestStreamAnthropic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		w.WriteHeader(http.StatusOK)
		fl.Flush()
		w.Write([]byte("event: content_block_delta\ndata: " + `{"type":"content_block_delta","delta":{"type":"text_delta","text":"yo"}}` + "\n\n"))
		fl.Flush()
		w.Write([]byte("event: message_stop\ndata: {}\n\n"))
		fl.Flush()
	}))
	defer srv.Close()

	p := newKindTestProvider(srv.URL, APIKindMessages)
	ch, err := p.CompleteStream(WithSessionID(context.Background(), "s"),
		CompletionRequest{Messages: []Message{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("stream start: %v", err)
	}
	var sb strings.Builder
	done := false
	for c := range ch {
		if c.Error != nil {
			t.Fatalf("stream chunk error: %v", c.Error)
		}
		sb.WriteString(c.Content)
		if c.Done {
			done = true
		}
	}
	if !done {
		t.Error("stream never closed with Done")
	}
	if sb.String() != "yo" {
		t.Errorf("stream content = %q, want yo", sb.String())
	}
}
