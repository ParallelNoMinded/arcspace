package ai

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"time"
)

var (
	ErrQueueFull      = errors.New("request queue is full, try again later")
	ErrQueueTimeout   = errors.New("request queue wait timed out")
)

type RequestQueue struct {
	sem      chan struct{}
	timeout  time.Duration
}

func NewRequestQueueFromEnv() *RequestQueue {
	concurrency := getEnvInt("AI_QUEUE_CONCURRENCY", 2)
	timeoutSec := getEnvInt("AI_QUEUE_TIMEOUT", 30)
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
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(q.timeout):
		slog.Warn("request queue wait timed out", "timeout", q.timeout)
		return ErrQueueTimeout
	}
}

func (q *RequestQueue) Release() {
	<-q.sem
}

// Cap возвращает максимальное количество одновременных запросов.
func (q *RequestQueue) Cap() int {
	return cap(q.sem)
}

// CompleteWithQueue wraps CompleteWithFallback with queue acquire/release.
func (r *Router) CompleteWithQueue(ctx context.Context, q *RequestQueue, req CompletionRequest) (*CompletionResponse, error) {
	if err := q.Acquire(ctx); err != nil {
		return nil, err
	}
	defer q.Release()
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
