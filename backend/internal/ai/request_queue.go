package ai

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"arcspace/backend/internal/observability"
)

var (
	ErrQueueFull      = errors.New("request queue is full, try again later")
	ErrQueueTimeout   = errors.New("request queue wait timed out")
)

type RequestQueue struct {
	sem      chan struct{}
	timeout  time.Duration
	rejected atomic.Int64
}

func NewRequestQueueFromEnv() *RequestQueue {
	concurrency := getEnvInt("AI_QUEUE_CONCURRENCY", 8)
	timeoutSec := getEnvInt("AI_QUEUE_TIMEOUT", 2)
	return &RequestQueue{
		sem:     make(chan struct{}, concurrency),
		timeout: time.Duration(timeoutSec) * time.Second,
	}
}

func NewRequestQueue(maxConcurrency int, queueTimeout time.Duration) *RequestQueue {
	return &RequestQueue{
		sem:     make(chan struct{}, maxConcurrency),
		timeout: queueTimeout,
	}
}

func (q *RequestQueue) Acquire(ctx context.Context) error {
	select {
	case q.sem <- struct{}{}:
		q.logDepth()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		q.logDepth()
	}

	select {
	case q.sem <- struct{}{}:
		q.logDepth()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(q.timeout):
		slog.Warn("request queue full, rejected", "busy", cap(q.sem), "cap", cap(q.sem), "timeout", q.timeout)
		q.rejected.Add(1)
		return ErrQueueTimeout
	}
}

func (q *RequestQueue) Release() {
	<-q.sem
	q.logDepth()
}

func (q *RequestQueue) logDepth() {
	depth := len(q.sem)
	if m := observability.Global(); m != nil && m.Metrics != nil {
		m.Metrics.AIQueueWaiting.Set(float64(depth))
	}
	slog.Debug("queue depth", "busy", depth, "cap", cap(q.sem))
}

// Cap возвращает максимальное количество одновременных запросов.
func (q *RequestQueue) Cap() int {
	return cap(q.sem)
}

// Rejected возвращает количество отклонённых запросов (HTTP 429).
func (q *RequestQueue) Rejected() int64 {
	return q.rejected.Load()
}

// IsFull возвращает true, если все слоты заняты.
func (q *RequestQueue) IsFull() bool {
	return len(q.sem) >= cap(q.sem)
}

// CompleteWithQueue wraps CompleteWithFallback with queue acquire/release.
func (r *Router) CompleteWithQueue(ctx context.Context, q *RequestQueue, req CompletionRequest) (*CompletionResponse, error) {
	// Ключ и модель, назначенные группе задач в администрировании, важнее
	// провайдера по умолчанию.
	if resp, handled, err := r.completeRouted(ctx, q, req); handled {
		return resp, err
	}
	if err := q.Acquire(ctx); err != nil {
		return nil, err
	}
	defer q.Release()
	return r.CompleteWithFallback(ctx, req)
}

// CompleteWithQueuePreferred tries the preferred provider first; on failure falls back to CompleteWithFallback.
// In strict mode (r.strict=true), no cross-provider fallback occurs: if the preferred/default provider fails,
// returns ErrProviderRequestFailed instead of falling through to other providers.
// Queue (q) is used only in strict mode to limit concurrent calls to the same provider.
func (r *Router) CompleteWithQueuePreferred(ctx context.Context, q *RequestQueue, preferredProvider string, req CompletionRequest) (*CompletionResponse, error) {
	// Ключ и модель, назначенные группе задач в администрировании, важнее
	// провайдера запроса и провайдера по умолчанию.
	if resp, handled, err := r.completeRouted(ctx, q, req); handled {
		return resp, err
	}
	r.mu.RLock()
	strict := r.strict
	defaultProvider := r.defaultProvider
	r.mu.RUnlock()

	if strict {
		// Limit concurrent calls to a single provider under strict mode.
		if q != nil {
			if err := q.Acquire(ctx); err != nil {
				return nil, err
			}
			defer q.Release()
		}

		target := preferredProvider
		if target == "" {
			target = defaultProvider
		}
		if target == "" {
			// Читать r.providers только под RLock: SyncFromStore пересоздаёт
			// слайс (nil + append), незащищённое чтение видит пустой список
			// и анализ падает с голым ErrNoProviderConfigured.
			r.mu.RLock()
			if len(r.providers) > 0 {
				target = r.providers[0].name
			}
			r.mu.RUnlock()
		}
		resp, err := r.Complete(ctx, target, req)
		if err != nil {
			if errors.Is(err, ErrNoProviderConfigured) {
				return nil, err
			}
			return nil, ErrProviderRequestFailed
		}
		return resp, nil
	}

	// Non-strict mode: when a specific provider is requested, use it exclusively.
	// When preferredProvider is empty, use defaultProvider (like strict mode).
	// NO automatic fallback to other providers - generation uses ONLY the chosen model.
	if preferredProvider == "" {
		target := defaultProvider
		if target == "" {
			r.mu.RLock()
			if len(r.providers) > 0 {
				target = r.providers[0].name
			}
			r.mu.RUnlock()
		}
		if target != "" {
			resp, err := r.Complete(ctx, target, req)
			if err == nil {
				return resp, nil
			}
			slog.Warn("default provider failed", "provider", target, "error", err)
		}
		return r.CompleteWithFallback(ctx, req)
	}

	r.mu.RLock()
	var matchedProvider Provider
	for _, entry := range r.providers {
		if entry.name == preferredProvider {
			matchedProvider = entry.p
			break
		}
	}
	r.mu.RUnlock()

	// User explicitly chose a provider — use ONLY this provider, no fallback.
	// If it fails, return the error so the user knows what went wrong.
	if matchedProvider != nil {
		resp, err := matchedProvider.Complete(ctx, req)
		if err == nil {
			return resp, nil
		}
		// Return the error from the user's chosen provider — do NOT fall back.
		slog.Warn("user's chosen provider failed", "provider", preferredProvider, "error", err)
		return nil, fmt.Errorf("%w: %v", ErrProviderRequestFailed, err)
	}

	// No matching provider found — fall back to default behavior.
	return r.CompleteWithFallback(ctx, req)
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}
