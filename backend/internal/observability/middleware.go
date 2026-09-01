package observability

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// statusRecorder запоминает статус ответа и сохраняет поддержку Flush
// (обязательно для SSE-стримов /api/jobs/{id}/stream).
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap позволяет http.ResponseController добираться до оригинала.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// WrapHTTP оборачивает mux: трейсы (otelhttp, только при включённом OTLP),
// HTTP-метрики, X-Request-Id и access-лог. Работает и в no-op режиме.
func (rt *Runtime) WrapHTTP(next http.Handler) http.Handler {
	var base http.Handler = next
	if rt.otlpOn {
		base = otelhttp.NewHandler(next, "arcspace", otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			return routeLabel(r) + " " + r.Method
		}))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		reqID := r.Header.Get("X-Request-Id")
		if reqID == "" {
			reqID = uuid.NewString()
		}
		w.Header().Set("X-Request-Id", reqID)

		logger := slogDefault().With(
			"request_id", reqID,
			"method", r.Method,
			"path", r.URL.Path,
		)
		r = r.WithContext(WithLogger(r.Context(), logger))

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		base.ServeHTTP(rec, r)

		route := routeLabel(r)
		status := itoa(rec.status)
		dur := time.Since(start)
		rt.Metrics.HTTPRequests.WithLabelValues(route, r.Method, status).Inc()
		rt.Metrics.HTTPDuration.WithLabelValues(route, r.Method, status).Observe(dur.Seconds())

		// Access-лог: статические ассеты не логируем (шум).
		if route == "/" || route == "/assets/*" {
			return
		}
		logger.Log(r.Context(), levelForStatus(rec.status), "http request",
			"status", rec.status,
			"duration_ms", dur.Milliseconds(),
			"route", route,
		)
	})
}

// routeLabel возвращает шаблон маршрута (низкая кардинальность).
func routeLabel(r *http.Request) string {
	if r.Pattern != "" {
		return r.Pattern
	}
	return r.URL.Path
}