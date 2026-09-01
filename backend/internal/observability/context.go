package observability

import (
	"context"
	"log/slog"
	"strconv"
)

type loggerKey struct{}

var fallbackLogger = slog.Default()

// WithLogger кладёт request-scoped логгер в контекст.
func WithLogger(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, l)
}

// FromContext достаёт логгер из контекста (fallback — глобальный slog.Default).
func FromContext(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok && l != nil {
		return l
	}
	return fallbackLogger
}

// JobLogger — логгер с атрибутами job (для воркеров вне HTTP-контекста).
func JobLogger(jobID, jobType, author string) *slog.Logger {
	return slog.Default().With("job_id", jobID, "job_type", string(jobType), "author", author)
}

// slogDefault — инди-хелпер, чтобы middleware не зависел от порядка Init.
func slogDefault() *slog.Logger { return slog.Default() }

func itoa(n int) string { return strconv.Itoa(n) }

func levelForStatus(status int) slog.Level {
	if status >= 500 {
		return slog.LevelError
	}
	if status >= 400 {
		return slog.LevelWarn
	}
	return slog.LevelInfo
}