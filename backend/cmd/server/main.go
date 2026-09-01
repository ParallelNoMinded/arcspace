// Build: 2026-09-01 - force rebuild to fix prod image cache issue`npackage main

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

	// Observability: С‚СЂРµР№СЃС‹/Р»РѕРіРё (OTLP в†’ otel-collector) + Prometheus-РјРµС‚СЂРёРєРё.
	// Р‘РµР· OTEL_EXPORTER_OTLP_ENDPOINT СЂР°Р±РѕС‚Р°РµС‚ РІ no-op СЂРµР¶РёРјРµ (stdout-Р»РѕРіРё),
	// РїСЂРѕРґ-РїРѕРІРµРґРµРЅРёРµ РЅРµ РјРµРЅСЏРµС‚СЃСЏ.
	obsRT, err := observability.Init(context.Background(), observability.LoadConfig())
	if err != nil {
		slog.Warn("observability init failed (РїСЂРѕРґРѕР»Р¶Р°РµРј Р±РµР· OTLP)", "error", err)
	}
	if obsRT != nil {
		defer func() {
			shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = obsRT.Shutdown(shCtx)
		}()
	}

	// РўР°Р±Р»РёС†Р° С†РµРЅ LLM-РјРѕРґРµР»РµР№ (РґР»СЏ РјРµС‚СЂРёРєРё/С‚СЂРµР№СЃРѕРІ СЃС‚РѕРёРјРѕСЃС‚Рё). Р”Рѕ СЃС‚Р°СЂС‚Р° NewServer.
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
