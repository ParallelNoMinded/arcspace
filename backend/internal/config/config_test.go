package config

import (
	"os"
	"testing"
)

func TestConfig_Load_Defaults(t *testing.T) {
	cfg := Load()

	if cfg.GitHubModelsModel != "gpt-4o" {
		t.Errorf("expected default GitHubModelsModel 'gpt-4o', got '%s'", cfg.GitHubModelsModel)
	}
	if cfg.ServerPort != "8080" {
		t.Errorf("expected default ServerPort '8080', got '%s'", cfg.ServerPort)
	}
	if cfg.CORSOrigin != "*" {
		t.Errorf("expected default CORSOrigin '*', got '%s'", cfg.CORSOrigin)
	}
	if cfg.MistralBaseURL != "https://api.mistral.ai/v1" {
		t.Errorf("expected default MistralBaseURL, got '%s'", cfg.MistralBaseURL)
	}
	if cfg.FCCModelDefault != "mistral/mistral-small-latest" {
		t.Errorf("expected default FCCModelDefault, got '%s'", cfg.FCCModelDefault)
	}
}

func TestConfig_Load_Override(t *testing.T) {
	t.Setenv("SERVER_PORT", "9090")
	t.Setenv("CORS_ORIGIN", "https://example.com")
	t.Setenv("GITHUB_MODELS_MODEL", "gpt-4o-mini")

	cfg := Load()

	if cfg.ServerPort != "9090" {
		t.Errorf("expected ServerPort '9090', got '%s'", cfg.ServerPort)
	}
	if cfg.CORSOrigin != "https://example.com" {
		t.Errorf("expected CORSOrigin 'https://example.com', got '%s'", cfg.CORSOrigin)
	}
	if cfg.GitHubModelsModel != "gpt-4o-mini" {
		t.Errorf("expected GitHubModelsModel 'gpt-4o-mini', got '%s'", cfg.GitHubModelsModel)
	}
}

func TestConfig_Load_EmptyOverride(t *testing.T) {
	t.Setenv("MISTRAL_API_KEY", "")

	cfg := Load()

	if cfg.MistralAPIKey != "" {
		t.Errorf("expected empty MistralAPIKey, got '%s'", cfg.MistralAPIKey)
	}
}

func TestConfig_GetIntEnv_Valid(t *testing.T) {
	t.Setenv("TEST_INT", "42")

	cfg := &Config{}
	val := cfg.GetIntEnv("TEST_INT", 10)
	if val != 42 {
		t.Errorf("expected 42, got %d", val)
	}
}

func TestConfig_GetIntEnv_Invalid(t *testing.T) {
	t.Setenv("TEST_INT", "not-a-number")

	cfg := &Config{}
	val := cfg.GetIntEnv("TEST_INT", 10)
	if val != 10 {
		t.Errorf("expected fallback 10, got %d", val)
	}
}

func TestConfig_GetIntEnv_Missing(t *testing.T) {
	os.Unsetenv("NONEXISTENT_INT_VAR")

	cfg := &Config{}
	val := cfg.GetIntEnv("NONEXISTENT_INT_VAR", 99)
	if val != 99 {
		t.Errorf("expected fallback 99, got %d", val)
	}
}

func TestConfig_Load_SupabaseDefaults(t *testing.T) {
	cfg := Load()

	if cfg.SupabaseURL != "" {
		t.Errorf("expected empty SupabaseURL, got '%s'", cfg.SupabaseURL)
	}
	if cfg.DatabaseURL != "" {
		t.Errorf("expected empty DatabaseURL, got '%s'", cfg.DatabaseURL)
	}
}

func TestConfig_Load_OllamaDefaults(t *testing.T) {
	cfg := Load()

	if cfg.OllamaBaseURL != "" {
		t.Errorf("expected empty OllamaBaseURL, got '%s'", cfg.OllamaBaseURL)
	}
	if cfg.OllamaModel != "gemma4:26b" {
		t.Errorf("expected default OllamaModel 'gemma4:26b', got '%s'", cfg.OllamaModel)
	}
}

func TestConfig_Load_FCCModels(t *testing.T) {
	t.Setenv("MODEL_OPUS", "custom/opus")
	t.Setenv("MODEL_HAIKU", "custom/haiku")

	cfg := Load()

	if cfg.FCCModelOpus != "custom/opus" {
		t.Errorf("expected 'custom/opus', got '%s'", cfg.FCCModelOpus)
	}
	if cfg.FCCModelHaiku != "custom/haiku" {
		t.Errorf("expected 'custom/haiku', got '%s'", cfg.FCCModelHaiku)
	}
}

func TestConfig_GetIntEnv_Empty(t *testing.T) {
	t.Setenv("TEST_INT", "")

	cfg := &Config{}
	val := cfg.GetIntEnv("TEST_INT", 5)
	if val != 5 {
		t.Errorf("expected fallback 5 for empty env, got %d", val)
	}
}
