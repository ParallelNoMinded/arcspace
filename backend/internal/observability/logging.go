package observability

import (
	"context"
	"log/slog"
	"os"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/log"
)

// NewMultiplexLogger возвращает slog.Handler, дублирующий каждую запись
// в stdout (существующий хендлер main.go с его настройками LOG_FORMAT/LOG_DEBUG)
// и в OTLP (через otelslog-мост). Trace-корреляция работает для записей,
// отправленных через *Context-варианты (slog.InfoContext и т.п.) с активным спаном.
func NewMultiplexHandler(prev slog.Handler, lp log.LoggerProvider) slog.Handler {
	if lp == nil {
		return prev
	}
	otelH := otelslog.NewHandler("arcspace", otelslog.WithLoggerProvider(lp))
	return &multiplexHandler{handlers: []slog.Handler{prev, otelH}}
}

// multiplexHandler рассылает запись всем вложенным хендлерам.
type multiplexHandler struct {
	handlers []slog.Handler
}

func (m *multiplexHandler) Enabled(ctx context.Context, l slog.Level) bool {
	for _, h := range m.handlers {
		if h.Enabled(ctx, l) {
			return true
		}
	}
	return false
}

func (m *multiplexHandler) Handle(ctx context.Context, r slog.Record) error {
	var firstErr error
	for _, h := range m.handlers {
		if err := h.Handle(ctx, r.Clone()); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (m *multiplexHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		next[i] = h.WithAttrs(attrs)
	}
	return &multiplexHandler{handlers: next}
}

func (m *multiplexHandler) WithGroup(name string) slog.Handler {
	next := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		next[i] = h.WithGroup(name)
	}
	return &multiplexHandler{handlers: next}
}

// stderrWriter пишет в os.Stderr (аналог setupLogger из main.go).
type stderrWriter struct{}

func (stderrWriter) Write(p []byte) (int, error) {
	return os.Stderr.Write(p)
}