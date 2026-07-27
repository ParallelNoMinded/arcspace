package main

import (
	"embed"
	"log/slog"
	"os"

	"github.com/joho/godotenv"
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
