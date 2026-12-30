// Package observability — централизованная инструментирование ArcSpace:
// трейсы и логи через OpenTelemetry (OTLP → otel-collector), метрики через
// Prometheus. Работает в режиме graceful no-op: если OTEL_EXPORTER_OTLP_ENDPOINT
// не задан, приложение ведёт себя ровно как раньше (stdout JSON логи).
package observability

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/prometheus/client_golang/prometheus"
)

// Config — параметры observability. Все значения читаются из окружения.
type Config struct {
	ServiceName  string // OTEL_SERVICE_NAME (default "arcspace")
	Environment  string // DEPLOY_ENV (default "dev")
	OTLPEndpoint string // OTEL_EXPORTER_OTLP_ENDPOINT ("host:port"); "" → no-op
	OTLPInsecure bool   // OTEL_EXPORTER_OTLP_INSECURE (default true — локальный collector без TLS)
	MetricsAddr  string // METRICS_ADDR (default ":9090"); "off" отключает /metrics
}

// LoadConfig читает конфигурацию из переменных окружения.
func LoadConfig() Config {
	cfg := Config{
		ServiceName:  getEnv("OTEL_SERVICE_NAME", "arcspace"),
		Environment:  getEnv("DEPLOY_ENV", "dev"),
		OTLPEndpoint: strings.TrimSpace(getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "")),
		OTLPInsecure: getBoolEnv("OTEL_EXPORTER_OTLP_INSECURE", true),
		MetricsAddr:  getEnv("METRICS_ADDR", ":9090"),
	}
	if cfg.OTLPEndpoint != "" {
		cfg.OTLPEndpoint = strings.TrimPrefix(strings.TrimPrefix(cfg.OTLPEndpoint, "https://"), "http://")
	}
	return cfg
}

// Runtime — живые компоненты observability. Доступен даже в no-op режиме
// (метрики Prometheus собираются всегда — это дёшево и полезно).
type Runtime struct {
	cfg      Config
	Tracer   trace.Tracer
	Registry *prometheus.Registry
	Metrics  *Metrics
	shutdown []func(context.Context) error
	otlpOn   bool
}

var globalRuntime *Runtime

// Init инициализирует трейсы/логи (OTLP) и метрики (Prometheus).
// Никогда не фатальна: сбой экспортёра логируется, но не ломает старт.
func Init(ctx context.Context, cfg Config) (*Runtime, error) {
	rt := &Runtime{cfg: cfg}
	rt.Registry = newPrometheusRegistry()
	rt.Metrics = NewMetrics(rt.Registry)
	rt.Tracer = noop.NewTracerProvider().Tracer("noop")

	if cfg.OTLPEndpoint == "" {
		slog.Info("observability: OTLP endpoint not set, running in no-op mode (stdout logs only)")
		globalRuntime = rt
		return rt, nil
	}

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
			attribute.String("deployment.environment.name", cfg.Environment),
		),
	)
	if err != nil {
		return rt, fmt.Errorf("otel resource: %w", err)
	}

	traceOpts := []otlptracehttp.Option{
		otlptracehttp.WithEndpoint(cfg.OTLPEndpoint),
	}
	if cfg.OTLPInsecure {
		traceOpts = append(traceOpts, otlptracehttp.WithInsecure())
	}
	traceExp, err := otlptracehttp.New(ctx, traceOpts...)
	if err != nil {
		slog.Warn("observability: trace exporter init failed, traces disabled", "error", err)
	} else {
		tp := sdktrace.NewTracerProvider(
			sdktrace.WithBatcher(traceExp),
			sdktrace.WithResource(res),
		)
		otel.SetTracerProvider(tp)
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
			propagation.TraceContext{}, propagation.Baggage{},
		))
		rt.Tracer = tp.Tracer("arcspace")
		rt.shutdown = append(rt.shutdown, tp.Shutdown)
		rt.otlpOn = true
		slog.Info("observability: traces enabled", "endpoint", cfg.OTLPEndpoint)
	}

	logOpts := []otlploghttp.Option{
		otlploghttp.WithEndpoint(cfg.OTLPEndpoint),
	}
	if cfg.OTLPInsecure {
		logOpts = append(logOpts, otlploghttp.WithInsecure())
	}
	logExp, err := otlploghttp.New(ctx, logOpts...)
	if err != nil {
		slog.Warn("observability: log exporter init failed, OTLP logs disabled", "error", err)
	} else {
		lp := log.NewLoggerProvider(
			log.WithResource(res),
			log.WithProcessor(log.NewBatchProcessor(logExp)),
		)
		global.SetLoggerProvider(lp)
		rt.shutdown = append(rt.shutdown, lp.Shutdown)
		// Мультиплекс: существующий stdout-хендлер (настройки main.go сохраняются)
		// + OTLP-мост. Все slog-вызовы кодовой базы автоматически летят в Loki.
		slog.SetDefault(slog.New(NewMultiplexHandler(slog.Default().Handler(), lp)))
		slog.Info("observability: OTLP logs enabled", "endpoint", cfg.OTLPEndpoint)
	}

	globalRuntime = rt
	return rt, nil
}

// MetricsAddr возвращает адрес внутреннего /metrics-сервера.
func (rt *Runtime) MetricsAddr() string { return rt.cfg.MetricsAddr }

// OTLPEndpoint — адрес приёма трейсов и логов ("" — не задан).
func (rt *Runtime) OTLPEndpoint() string { return rt.cfg.OTLPEndpoint }

// OTLPEnabled — экспорт трейсов в OTLP включён.
func (rt *Runtime) OTLPEnabled() bool { return rt.otlpOn }

// Global возвращает текущий Runtime (nil-safe: метрики могут отсутствовать до Init).
func Global() *Runtime { return globalRuntime }

// Shutdown корректно флашит батчи экспортёров.
func (rt *Runtime) Shutdown(ctx context.Context) error {
	var firstErr error
	for i := len(rt.shutdown) - 1; i >= 0; i-- {
		if err := rt.shutdown[i](ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getBoolEnv(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
