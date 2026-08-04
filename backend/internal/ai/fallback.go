package ai

import (
	"context"
	"errors"
	"strings"
	"time"
)

// providerRetryDelay — пауза между повторами на перегрузку (429/503/504).
var providerRetryDelay = 15 * time.Second

// retryableErrorFragments — подстроки ошибок, после которых имеет смысл
// повторить запрос на запасной модели: таймауты, перегрузка, сетевые сбои.
// 4xx (кроме 429) сюда не попадают — повторять их бессмысленно.
var retryableErrorFragments = []string{
	"503", "504", "429",
	"ResourceExhausted",
	"timeout",
	"deadline exceeded",
	"connection refused",
	"connection reset",
	"broken pipe",
	"EOF",
	"temporarily unavailable",
}

// isRetryableUpstreamError возвращает true, если ошибка допускает повтор
// запроса на запасной модели (перегрузка, таймаут, сетевой сбой).
func isRetryableUpstreamError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	s := err.Error()
	for _, frag := range retryableErrorFragments {
		if strings.Contains(s, frag) {
			return true
		}
	}
	return false
}

// isRetryableStatus возвращает true для HTTP-кодов, после которых запрос
// стоит повторить на запасной модели.
func isRetryableStatus(code int) bool {
	switch code {
	case 410, 429, 500, 502, 503, 504:
		return true
	}
	return false
}

// backoffDelay — нарастающая пауза между повторами внутри одного запроса.
func backoffDelay(attempt int) time.Duration {
	d := time.Duration(attempt) * 2 * time.Second
	if d > 10*time.Second {
		d = 10 * time.Second
	}
	return d
}

// sleepCtx — пауза с учётом отмены контекста; false, если контекст отменён.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
