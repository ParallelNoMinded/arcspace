package ai

import (
	"context"
	"errors"
	"testing"
	"time"
)

// strictRouter собирает Router с двумя провайдерами: primary всегда падает,
// secondary возвращает успех. Поведение переключается Configure().
func strictRouter() *Router {
	return &Router{
		providers: []providerEntry{
			{name: "primary", p: &mockProvider{name: "primary", models: []string{"m1"}, configured: true,
				err: errors.New("context deadline exceeded")}},
			{name: "secondary", p: &mockProvider{name: "secondary", models: []string{"m2"}, configured: true,
				resp: &CompletionResponse{Content: "fallback success"}}},
		},
		skipProvider: map[string]bool{},
	}
}

// Строгий режим + явно выбранный падающий провайдер → ошибка строго режима,
// а НЕ ответ второго провайдера.
func TestStrict_PreferredFails_NoCrossProviderFallback(t *testing.T) {
	r := strictRouter()
	r.Configure(true, "")
	q := NewRequestQueue(1, time.Millisecond)

	_, err := r.CompleteWithQueuePreferred(context.Background(), q, "primary", CompletionRequest{})
	if !errors.Is(err, ErrProviderRequestFailed) {
		t.Fatalf("want ErrProviderRequestFailed, got %v", err)
	}
}

// Строгий режим без явного провайдера → используется defaultProvider,
// его сбой тоже не маскируется чужим ответом.
func TestStrict_EmptyPreferred_UsesDefaultAndDoesNotFallback(t *testing.T) {
	r := strictRouter()
	r.Configure(true, "primary")
	q := NewRequestQueue(1, time.Millisecond)

	_, err := r.CompleteWithQueuePreferred(context.Background(), q, "", CompletionRequest{})
	if !errors.Is(err, ErrProviderRequestFailed) {
		t.Fatalf("want ErrProviderRequestFailed via default provider, got %v", err)
	}
}

// Строгий режим + неизвестный провайдер → ErrNoProviderConfigured.
func TestStrict_UnknownProvider(t *testing.T) {
	r := strictRouter()
	r.Configure(true, "primary")
	q := NewRequestQueue(1, time.Millisecond)

	_, err := r.CompleteWithQueuePreferred(context.Background(), q, "nope", CompletionRequest{})
	if !errors.Is(err, ErrNoProviderConfigured) {
		t.Fatalf("want ErrNoProviderConfigured, got %v", err)
	}
}

// Строгий выключен + явно выбранный падающий провайдер → ошибка:
// когда пользователь явно выбрал провайдера, fallback на другие НЕ происходит.
func TestNonStrict_PreferredFails_NoFallback(t *testing.T) {
	r := strictRouter()
	r.Configure(false, "")
	q := NewRequestQueue(1, time.Millisecond)

	_, err := r.CompleteWithQueuePreferred(context.Background(), q, "primary", CompletionRequest{})
	if !errors.Is(err, ErrProviderRequestFailed) {
		t.Fatalf("want ErrProviderRequestFailed when preferred provider fails, got %v", err)
	}
}