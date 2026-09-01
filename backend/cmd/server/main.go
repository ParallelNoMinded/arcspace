package main

import (
	"context"
	"embed"
	"log/slog"
	"os"
	"time"

	"github.com/joho/godotenv"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/observability"
)

//go:embed all:dist
//go:embed openapi.yaml
var embedded embed.FS

func setupLogger() {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	if os.Getenv("LOG_DEBUG") == "1" {
		opts.Level = slog.LevelDebug
	}
	var h slog.Handler
	if os.Getenv("LOG_FORMAT") == "text" {
		h = slog.NewTextHandler(os.Stderr, opts)
	} else {
		h = slog.NewJSONHandler(os.Stderr, opts)
	}
	slog.SetDefault(slog.New(h))
}

func main() {
	setupLogger()
	godotenv.Load("../.env")
	godotenv.Load(".env")

	// Observability: трейсы/логи (OTLP → otel-collector) + Prometheus-метрики.
	// Без OTEL_EXPORTER_OTLP_ENDPOINT работает в no-op режиме (stdout-логи),
	// прод-поведение не меняется.
	obsRT, err := observability.Init(context.Background(), observability.LoadConfig())
	if err != nil {
		slog.Warn("observability init failed (продолжаем без OTLP)", "error", err)
	}
	if obsRT != nil {
		defer func() {
			shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = obsRT.Shutdown(shCtx)
		}()
	}

	// Таблица цен LLM-моделей (для метрики/трейсов стоимости). До старта NewServer.
	ai.LoadPricing()

	srv, err := NewServer()
	if err != nil {
		slog.Error("server init failed", "error", err)
		os.Exit(1)
	}
	if err := srv.Run(); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}
