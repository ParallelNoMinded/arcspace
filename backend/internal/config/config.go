package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	SupabaseURL     string
	SupabaseKey     string
	SupabaseAnonKey string
	DatabaseURL     string

	GitHubModelsToken string
	GitHubModelsModel string

	FCCModelDefault string
	FCCModelOpus    string
	FCCModelSonnet  string
	FCCModelHaiku   string

	MistralBaseURL string
	MistralModel   string
	MistralAPIKey  string

	OpenRouterBaseURL string
	OpenRouterModel   string
	OpenRouterAPIKey  string

	OllamaBaseURL string
	OllamaModel   string

	ServerPort       string
	CORSOrigin       string
	EstimatorBaseURL string
	EstimatorAPIKey  string

	GitLabToken string
	GitLabURL   string

	// Auth: "oidc" (X-Auth-Request-Email от oauth2-proxy) или "dev" (X-Dev-Email).
	AuthMode    string
	AdminEmails []string

	// ProviderStrict: true — jobs/agents fail fast если preferred provider недоступен
	// (без кросс-провайдерного fallback). Chat-запросы по-прежнему используют fallback.
	ProviderStrict bool
}

func Load() *Config {
	return &Config{
		SupabaseURL:     getEnv("SUPABASE_URL", ""),
		SupabaseKey:     getEnv("SUPABASE_SERVICE_ROLE_KEY", ""),
		SupabaseAnonKey: getEnv("SUPABASE_ANON_KEY", ""),
		DatabaseURL:     getEnv("DATABASE_URL", ""),

		GitHubModelsToken: getEnv("GITHUB_MODELS_TOKEN", ""),
		GitHubModelsModel: getEnv("GITHUB_MODELS_MODEL", "gpt-4o"),

		FCCModelDefault: getEnv("MODEL", "mistral/mistral-small-latest"),
		FCCModelOpus:    getEnv("MODEL_OPUS", "mistral/mistral-small-latest"),
		FCCModelSonnet:  getEnv("MODEL_SONNET", "mistral/mistral-small-latest"),
		FCCModelHaiku:   getEnv("MODEL_HAIKU", "mistral/mistral-small-latest"),

		MistralBaseURL: getEnv("MISTRAL_BASE_URL", "https://api.mistral.ai/v1"),
		MistralModel:   getEnv("MISTRAL_MODEL", "mistral-small-latest"),
		MistralAPIKey:  getEnv("MISTRAL_API_KEY", ""),

		OpenRouterBaseURL: getEnv("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"),
		OpenRouterModel:   getEnv("OPENROUTER_MODEL", "deepseek/deepseek-r1:free"),
		OpenRouterAPIKey:  getEnv("OPENROUTER_API_KEY", ""),

		OllamaBaseURL: getEnv("OLLAMA_BASE_URL", ""),
		OllamaModel:   getEnv("OLLAMA_MODEL", "gemma4:26b"),

		ServerPort:       getEnv("SERVER_PORT", "8080"),
		CORSOrigin:       getEnv("CORS_ORIGIN", "*"),
		EstimatorBaseURL: getEnv("ESTIMATOR_BASE_URL", "http://localhost:3000"),
		EstimatorAPIKey:  getEnv("ESTIMATOR_API_KEY", ""),

		GitLabToken: getEnv("GITLAB_TOKEN", ""),
		GitLabURL:   getEnv("GITLAB_URL", "https://gitlab.raftds.com/"),

		AuthMode:    getEnv("AUTH_MODE", ""),
		AdminEmails: splitList(getEnv("ADMIN_EMAILS", "")),

		ProviderStrict: getBoolEnv("AI_PROVIDER_STRICT", false),
	}
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// getBoolEnv читает boolean env-переменную. Принимает: "1","true","TRUE","True" → true.
// Любое другое значение или пусто → false (или fallback).
func getBoolEnv(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		slog.Warn("invalid boolean env", "key", key, "value", v, "error", err)
		return fallback
	}
	return b
}

func (c *Config) GetIntEnv(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}
