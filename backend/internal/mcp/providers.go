package mcp

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type AIProvider struct {
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
	Model2  string `json:"model2,omitempty"` // запасная модель для фолбэка (например NVIDIA 550b -> 120b)
	APIKey  string `json:"-"`                // never exposed in JSON responses
	Enabled bool   `json:"enabled"`
	BuiltIn bool   `json:"builtIn"`
}

// SafeProvider — public view without API key
type SafeProvider struct {
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
	HasKey  bool   `json:"hasKey"`
	Enabled bool   `json:"enabled"`
	BuiltIn bool   `json:"builtIn"`
	KeyHint string `json:"keyHint,omitempty"`
}

// ProviderInput — for create/update operations (receives API key)
type ProviderInput struct {
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
	APIKey  string `json:"apiKey,omitempty"`
	Enabled bool   `json:"enabled"`
}

type ProviderStore struct {
	path      string
	mu        sync.RWMutex
	Providers []AIProvider
}

func LoadProviders(skillsDir string) *ProviderStore {
	store := &ProviderStore{
		path:      filepath.Join(skillsDir, "providers.json"),
		Providers: []AIProvider{},
	}

	raw, err := os.ReadFile(store.path)
	if err == nil {
		if err := json.Unmarshal(raw, &store.Providers); err != nil {
			slog.Warn("failed to parse providers.json", "error", err)
		}
	}

	// Merge built-in providers from env
	store.mergeBuiltIn()

	for i := range store.Providers {
		store.Providers[i].Model2 = NormalizeNvidiaModel(store.Providers[i].Name, store.Providers[i].Model2)
	}

	return store
}

// NormalizeNvidiaModel ensures the NVIDIA model carries the "nvidia/" prefix —
// the API answers 410/404 for bare model names (see .env MODEL comment).
// Applied to both the primary model and the fallback (Model2).
func NormalizeNvidiaModel(name, model string) string {
	if name != "nvidia" || model == "" || strings.HasPrefix(model, "nvidia/") {
		return model
	}
	return "nvidia/" + model
}

func (ps *ProviderStore) mergeBuiltIn() {
	builtIn := []AIProvider{
		{
			Name:    "nvidia",
			BaseURL: strings.TrimSuffix(getEnvDefault("NVIDIA_BASE_URL", "https://integrate.api.nvidia.com/v1"), ","),
			Model:   getEnvDefault("NVIDIA_MODEL", "meta/llama-3.1-8b-instruct"),
			Model2:  os.Getenv("NVIDIA_MODEL2"),
			APIKey:  os.Getenv("NVIDIA_API_KEY"),
			Enabled: os.Getenv("NVIDIA_API_KEY") != "",
			BuiltIn: true,
		},
		{
			Name:    "github_models",
			BaseURL: "https://models.github.ai/inference",
			Model:   getEnvDefault("GITHUB_MODELS_MODEL", "gpt-4o"),
			APIKey:  os.Getenv("GITHUB_MODELS_TOKEN"),
			Enabled: os.Getenv("GITHUB_MODELS_TOKEN") != "",
			BuiltIn: true,
		},
		{
			Name:    "openrouter",
			BaseURL: getEnvDefault("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"),
			Model:   getEnvDefault("OPENROUTER_MODEL", "openrouter/free"),
			APIKey:  os.Getenv("OPENROUTER_API_KEY"),
			Enabled: os.Getenv("OPENROUTER_API_KEY") != "",
			BuiltIn: true,
		},
		{
			Name:    "ollama",
			BaseURL: os.Getenv("OLLAMA_BASE_URL"),
			Model:   getEnvDefault("OLLAMA_MODEL", "gemma4:26b"),
			APIKey:  "",
			Enabled: os.Getenv("OLLAMA_BASE_URL") != "",
			BuiltIn: true,
		},
		{
			Name:    "groq",
			BaseURL: getEnvDefault("GROQ_BASE_URL", "https://api.groq.com/openai/v1"),
			Model:   getEnvDefault("GROQ_MODEL", "qwen/qwen3.6-27b"),
			APIKey:  os.Getenv("GROQ_API_KEY"),
			Enabled: os.Getenv("GROQ_API_KEY") != "",
			BuiltIn: true,
		},
		{
			Name:    "claude",
			BaseURL: getEnvDefault("ANTHROPIC_BASE_URL", "https://api.anthropic.com/v1"),
			Model:   getEnvDefault("ANTHROPIC_MODEL", "claude-sonnet-4-20250514"),
			APIKey:  os.Getenv("ANTHROPIC_API_KEY"),
			Enabled: os.Getenv("ANTHROPIC_API_KEY") != "",
			BuiltIn: true,
		},
	}

	// Add built-in providers that aren't already in the list
	for _, bp := range builtIn {
		found := false
		for _, p := range ps.Providers {
			if p.Name == bp.Name {
				found = true
				break
			}
		}
		if !found {
			ps.Providers = append(ps.Providers, bp)
		}
	}

	// Custom providers from env: CUSTOM_PROVIDER_{1..5}_NAME, _BASE_URL, _MODEL, _API_KEY
	for i := 1; i <= 5; i++ {
		prefix := fmt.Sprintf("CUSTOM_PROVIDER_%d_", i)
		name := os.Getenv(prefix + "NAME")
		if name == "" {
			continue
		}
		baseURL := os.Getenv(prefix + "BASE_URL")
		if baseURL == "" {
			continue
		}
		cp := AIProvider{
			Name:    name,
			BaseURL: baseURL,
			Model:   getEnvDefault(prefix+"MODEL", "gpt-4o"),
			APIKey:  os.Getenv(prefix + "API_KEY"),
			Enabled: true,
			BuiltIn: false,
		}
		found := false
		for _, p := range ps.Providers {
			if p.Name == cp.Name {
				found = true
				break
			}
		}
		if !found {
			ps.Providers = append(ps.Providers, cp)
		}
	}
}

// ApplyGlobalKeys заливает глобальные ключи из vault (owner='') в память
// стора при старте/после сохранения через UI. Возвращает число обновлений.
func (ps *ProviderStore) ApplyGlobalKeys(keys map[string]string) int {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	n := 0
	for i := range ps.Providers {
		k, ok := keys[ps.Providers[i].Name]
		if !ok || k == "" {
			continue
		}
		ps.Providers[i].APIKey = k
		ps.Providers[i].Enabled = true
		n++
	}
	return n
}

func ToSafe(p AIProvider) SafeProvider {
	s := SafeProvider{
		Name:    p.Name,
		BaseURL: p.BaseURL,
		Model:   p.Model,
		HasKey:  p.APIKey != "",
		Enabled: p.Enabled,
		BuiltIn: p.BuiltIn,
	}
	if len(p.APIKey) > 4 {
		s.KeyHint = p.APIKey[:4] + "..." + p.APIKey[len(p.APIKey)-4:]
	} else if p.APIKey != "" {
		s.KeyHint = "****"
	}
	return s
}

func (ps *ProviderStore) ListSafe() []SafeProvider {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	out := make([]SafeProvider, len(ps.Providers))
	for i, p := range ps.Providers {
		out[i] = ToSafe(p)
	}
	return out
}

func (ps *ProviderStore) List() []AIProvider {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	out := make([]AIProvider, len(ps.Providers))
	copy(out, ps.Providers)
	return out
}

func (ps *ProviderStore) Get(name string) *AIProvider {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	for _, p := range ps.Providers {
		if p.Name == name {
			return &p
		}
	}
	return nil
}

func (ps *ProviderStore) Add(p AIProvider) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	for _, existing := range ps.Providers {
		if existing.Name == p.Name {
			return fmt.Errorf("provider %q already exists", p.Name)
		}
	}

	p.BuiltIn = false
	p.Model2 = NormalizeNvidiaModel(p.Name, p.Model2)
	ps.Providers = append(ps.Providers, p)
	return ps.save()
}

func (ps *ProviderStore) Update(name string, p AIProvider) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	for i, existing := range ps.Providers {
		if existing.Name == name {
			p.BuiltIn = existing.BuiltIn
			if p.Model2 == "" {
				p.Model2 = existing.Model2
			}
			p.Model2 = NormalizeNvidiaModel(p.Name, p.Model2)
			ps.Providers[i] = p
			return ps.save()
		}
	}

	return fmt.Errorf("provider %q not found", name)
}

func (ps *ProviderStore) Delete(name string) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	for i, p := range ps.Providers {
		if p.Name == name {
			if p.BuiltIn {
				return fmt.Errorf("cannot delete built-in provider %q", name)
			}
			ps.Providers = append(ps.Providers[:i], ps.Providers[i+1:]...)
			return ps.save()
		}
	}

	return fmt.Errorf("provider %q not found", name)
}

func (ps *ProviderStore) save() error {
	raw, err := json.MarshalIndent(ps.Providers, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	if err := os.WriteFile(ps.path, raw, 0644); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	slog.Info("providers saved", "path", ps.path)
	return nil
}

func getEnvDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
