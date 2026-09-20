//go:build integration

package ai

import (
	"context"
	"os"
	"testing"
	"time"

	"arcspace/backend/internal/config"

	"github.com/joho/godotenv"
)

func loadLiveEnv(t *testing.T) {
	t.Helper()
	err := godotenv.Load("../../../.env")
	if err != nil && !os.IsNotExist(err) {
		t.Logf("godotenv.Load: %v (fallback to os.Getenv)", err)
	}
}

func testComplete(t *testing.T, name string, p Provider, skipMsg string, timeout time.Duration) {
	t.Helper()
	if skipMsg != "" {
		t.Skip(skipMsg)
	}
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	resp, err := p.Complete(ctx, CompletionRequest{
		Messages: []Message{{Role: "user", Content: "Say exactly 'ok' and nothing else."}},
		Temperature: 0,
		MaxTokens:   500,
	})
	if err != nil {
		t.Fatalf("%s: Complete() error: %v", name, err)
	}
	if resp.Content == "" {
		t.Fatalf("%s: empty response content", name)
	}
	t.Logf("%s: response=%q model=%s tokens=%d", name, resp.Content, resp.Model, resp.Usage.TotalTokens)
}

func TestLive_Mistral(t *testing.T) {
	loadLiveEnv(t)
	cfg := config.Load()
	skip := ""
	if cfg.MistralAPIKey == "" {
		skip = "MISTRAL_API_KEY not set"
	}
	p := NewOpenAICompatibleProvider(cfg.MistralBaseURL, cfg.MistralAPIKey, cfg.MistralModel)
	testComplete(t, "mistral", p, skip, 0)
}

func TestLive_OpenRouter(t *testing.T) {
	loadLiveEnv(t)
	cfg := config.Load()
	skip := ""
	if cfg.OpenRouterAPIKey == "" {
		skip = "OPENROUTER_API_KEY not set"
	}
	p := NewOpenAICompatibleProvider(cfg.OpenRouterBaseURL, cfg.OpenRouterAPIKey, cfg.OpenRouterModel)
	testComplete(t, "openrouter", p, skip, 0)
}

func TestLive_Ollama(t *testing.T) {
	loadLiveEnv(t)
	cfg := config.Load()
	skip := ""
	if cfg.OllamaBaseURL == "" {
		skip = "OLLAMA_BASE_URL not set"
	}
	p := NewOllamaProvider(cfg.OllamaBaseURL, cfg.OllamaModel)
	testComplete(t, "ollama", p, skip, 30*time.Second)
}

func TestLive_AgentRouter(t *testing.T) {
	loadLiveEnv(t)
	skip := ""
	if os.Getenv("AGENTROUTER_API_KEY") == "" || os.Getenv("AGENTROUTER_MODEL") == "" {
		skip = "AGENTROUTER_API_KEY/MODEL not set"
	}
	p := NewOpenAICompatibleProvider(
		os.Getenv("AGENTROUTER_BASE_URL"),
		os.Getenv("AGENTROUTER_API_KEY"),
		os.Getenv("AGENTROUTER_MODEL"),
	)
	testComplete(t, "agentrouter", p, skip, 60*time.Second)
}
