package observability

import (
	"context"
	"log/slog"
	"testing"
)

func TestGetEnv(t *testing.T) {
	t.Setenv("TEST_OBS_KEY", "value")
	if got := getEnv("TEST_OBS_KEY", "fallback"); got != "value" {
		t.Errorf("getEnv = %q, want value", got)
	}
	if got := getEnv("TEST_OBS_MISSING", "fallback"); got != "fallback" {
		t.Errorf("getEnv(missing) = %q, want fallback", got)
	}
}

func TestGetBoolEnv(t *testing.T) {
	cases := []struct {
		val  string
		want bool
	}{
		{"1", true}, {"true", true}, {"TRUE", true}, {"yes", true}, {"on", true},
		{"0", false}, {"false", false}, {"no", false}, {"off", false}, {"garbage", false},
	}
	for _, c := range cases {
		t.Setenv("TEST_OBS_BOOL", c.val)
		if got := getBoolEnv("TEST_OBS_BOOL", false); got != c.want {
			t.Errorf("getBoolEnv(%q) = %v, want %v", c.val, got, c.want)
		}
	}
	// Пустое значение — fallback.
	t.Setenv("TEST_OBS_BOOL", "")
	if got := getBoolEnv("TEST_OBS_BOOL", true); !got {
		t.Error("empty value must return fallback true")
	}
	if got := getBoolEnv("TEST_OBS_BOOL", false); got {
		t.Error("empty value must return fallback false")
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	t.Setenv("OTEL_SERVICE_NAME", "")
	t.Setenv("DEPLOY_ENV", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_INSECURE", "")
	t.Setenv("METRICS_ADDR", "")
	cfg := LoadConfig()
	if cfg.ServiceName != "arcspace" {
		t.Errorf("ServiceName = %q, want arcspace", cfg.ServiceName)
	}
	if cfg.Environment != "dev" {
		t.Errorf("Environment = %q, want dev", cfg.Environment)
	}
	if cfg.OTLPEndpoint != "" {
		t.Errorf("OTLPEndpoint = %q, want empty", cfg.OTLPEndpoint)
	}
	if !cfg.OTLPInsecure {
		t.Error("OTLPInsecure must default to true")
	}
	if cfg.MetricsAddr != ":9090" {
		t.Errorf("MetricsAddr = %q, want :9090", cfg.MetricsAddr)
	}
}

// Схема (http/https) срезается с OTLP-эндпоинта.
func TestLoadConfigStripsScheme(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://collector:4317")
	if got := LoadConfig().OTLPEndpoint; got != "collector:4317" {
		t.Errorf("OTLPEndpoint = %q, want collector:4317", got)
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://collector:4317")
	if got := LoadConfig().OTLPEndpoint; got != "collector:4317" {
		t.Errorf("OTLPEndpoint = %q, want collector:4317", got)
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "  collector:4317  ")
	if got := LoadConfig().OTLPEndpoint; got != "collector:4317" {
		t.Errorf("OTLPEndpoint = %q, want trimmed collector:4317", got)
	}
}

func TestFromContext(t *testing.T) {
	// Без логгера — fallback.
	if l := FromContext(context.Background()); l == nil {
		t.Error("FromContext must return fallback logger, not nil")
	}
	// С логгером — он и возвращается.
	custom := slog.Default().With("custom", "yes")
	ctx := WithLogger(context.Background(), custom)
	if l := FromContext(ctx); l != custom {
		t.Error("FromContext must return the logger from context")
	}
	// nil-логгер в контексте — fallback, не паника.
	ctx = WithLogger(context.Background(), nil)
	if l := FromContext(ctx); l == nil {
		t.Error("nil logger in context must fall back")
	}
}

func TestJobLogger(t *testing.T) {
	l := JobLogger("job-1", "wbs", "user@x.com")
	if l == nil {
		t.Fatal("JobLogger must not return nil")
	}
}

func TestLevelForStatus(t *testing.T) {
	cases := map[int]slog.Level{
		200: slog.LevelInfo,
		302: slog.LevelInfo,
		400: slog.LevelWarn,
		404: slog.LevelWarn,
		500: slog.LevelError,
		503: slog.LevelError,
	}
	for status, want := range cases {
		if got := levelForStatus(status); got != want {
			t.Errorf("levelForStatus(%d) = %v, want %v", status, got, want)
		}
	}
}

func TestItoa(t *testing.T) {
	if got := itoa(42); got != "42" {
		t.Errorf("itoa(42) = %q, want 42", got)
	}
	if got := itoa(0); got != "0" {
		t.Errorf("itoa(0) = %q, want 0", got)
	}
	if got := itoa(-7); got != "-7" {
		t.Errorf("itoa(-7) = %q, want -7", got)
	}
}
