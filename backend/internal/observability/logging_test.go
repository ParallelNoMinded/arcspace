package observability

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

// countingHandler — тестовый slog.Handler, считающий записи.
type countingHandler struct {
	count int
	level slog.Level
}

func (h *countingHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.level }
func (h *countingHandler) Handle(_ context.Context, _ slog.Record) error {
	h.count++
	return nil
}
func (h *countingHandler) WithAttrs(_ []slog.Attr) slog.Handler { return h }
func (h *countingHandler) WithGroup(_ string) slog.Handler      { return h }

// Без OTLP-провайдера возвращается исходный хендлер (no-op режим).
func TestNewMultiplexHandlerNilProvider(t *testing.T) {
	prev := &countingHandler{}
	if got := NewMultiplexHandler(prev, nil); got != prev {
		t.Error("nil provider must return the previous handler as is")
	}
}

// multiplexHandler рассылает запись всем вложенным хендлерам.
func TestMultiplexHandlerBroadcasts(t *testing.T) {
	h1, h2 := &countingHandler{}, &countingHandler{}
	m := &multiplexHandler{handlers: []slog.Handler{h1, h2}}
	logger := slog.New(m)
	logger.Info("сообщение")
	if h1.count != 1 || h2.count != 1 {
		t.Errorf("counts = (%d, %d), want (1, 1)", h1.count, h2.count)
	}
}

// Enabled — true, если хотя бы один вложенный хендлер готов принять уровень.
func TestMultiplexHandlerEnabled(t *testing.T) {
	m := &multiplexHandler{handlers: []slog.Handler{
		&countingHandler{level: slog.LevelError},
		&countingHandler{level: slog.LevelInfo},
	}}
	if !m.Enabled(context.Background(), slog.LevelInfo) {
		t.Error("Enabled(Info) must be true: second handler accepts Info")
	}
	m2 := &multiplexHandler{handlers: []slog.Handler{&countingHandler{level: slog.LevelError}}}
	if m2.Enabled(context.Background(), slog.LevelInfo) {
		t.Error("Enabled(Info) must be false: only Error handler present")
	}
}

// WithAttrs и WithGroup возвращают новый multiplexHandler с тем же числом хендлеров.
func TestMultiplexHandlerWithAttrsAndGroup(t *testing.T) {
	m := &multiplexHandler{handlers: []slog.Handler{&countingHandler{}, &countingHandler{}}}
	withAttrs := m.WithAttrs([]slog.Attr{slog.String("k", "v")})
	if withAttrs == nil {
		t.Fatal("WithAttrs must not return nil")
	}
	withGroup := m.WithGroup("grp")
	if withGroup == nil {
		t.Fatal("WithGroup must not return nil")
	}
}

// statusRecorder: WriteHeader запоминает код, Flush и Unwrap проксируют.
func TestStatusRecorder(t *testing.T) {
	rec := httptest.NewRecorder()
	sr := &statusRecorder{ResponseWriter: rec, status: http.StatusOK}
	sr.WriteHeader(http.StatusCreated)
	if sr.status != http.StatusCreated {
		t.Errorf("status = %d, want 201", sr.status)
	}
	if rec.Code != http.StatusCreated {
		t.Errorf("underlying code = %d, want 201", rec.Code)
	}
	// Unwrap отдаёт исходный ResponseWriter.
	if sr.Unwrap() != rec {
		t.Error("Unwrap must return the underlying ResponseWriter")
	}
	// Flush не паникует, даже если базовый writer не поддерживает Flusher.
	sr.Flush()
}
