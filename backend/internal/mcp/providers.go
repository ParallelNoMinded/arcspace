package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"arcspace/backend/internal/vault"
)

type AIProvider struct {
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
	Model2  string `json:"model2,omitempty"`
	APIKey  string `json:"-"`
	Enabled bool   `json:"enabled"`
	BuiltIn bool   `json:"builtIn"`
	// APIKind — протокол запросов: chat (дефолт), responses, messages.
	APIKind string `json:"apiKind,omitempty"`
}

type SafeProvider struct {
	Name           string `json:"name"`
	BaseURL        string `json:"baseUrl"`
	Model          string `json:"model"`
	EffectiveModel string `json:"effectiveModel,omitempty"`
	HasKey         bool   `json:"hasKey"`
	// HasPersonal — у провайдера есть личные ключи разработчиков в vault.
	// Нужно админу, чтобы отличать «ключа нет ни у кого» от
	// «ключ есть только у разработчиков» (их ключи ему не видны).
	HasPersonal bool `json:"hasPersonal"`
	Enabled     bool `json:"enabled"`
	BuiltIn     bool `json:"builtIn"`
	// APIKind — протокол запросов: chat (дефолт), responses, messages.
	APIKind string `json:"apiKind,omitempty"`
	KeyHint string `json:"keyHint,omitempty"`
}

type ProviderInput struct {
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
	APIKey  string `json:"apiKey,omitempty"`
	Enabled bool   `json:"enabled"`
	APIKind string `json:"apiKind,omitempty"`
}

type ProviderStore struct {
	path      string
	mu        sync.RWMutex
	Providers []AIProvider
}

// ProvidersFromEnv возвращает встроенных провайдеров для автономного
// процесса. Сохранённые в ArcSpace настройки и Vault здесь не участвуют.
func ProvidersFromEnv() *ProviderStore {
	store := &ProviderStore{}
	store.mergeBuiltIn()
	for i := range store.Providers {
		p := &store.Providers[i]
		p.APIKey = strings.TrimSpace(p.APIKey)
		p.Model = strings.TrimSpace(p.Model)
		p.Model2 = strings.TrimSpace(p.Model2)
		p.Enabled = p.APIKey != "" && p.Model != ""
	}
	return store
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

	store.mergeBuiltIn()

	for i := range store.Providers {
		store.Providers[i].Model2 = NormalizeNvidiaModel(store.Providers[i].Name, store.Providers[i].Model2)
	}

	return store
}

func NormalizeNvidiaModel(name, model string) string {
	if name != "nvidia" || model == "" || strings.HasPrefix(model, "nvidia/") {
		return model
	}
	return "nvidia/" + model
}

// envOr возвращает переменную окружения или дефолт, если она пуста.
func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// RefreshKeysFromEnv подтягивает env-ключи встроенных провайдеров в записи,
// у которых ключ пуст (после рестарта файл ключей не содержит).
// Существующие (введённые через UI) ключи не перезаписывает.
// Возвращает число восстановленных ключей (для стартового лога).
func (ps *ProviderStore) RefreshKeysFromEnv() int {
	envByProvider := map[string]string{
		"openrouter":  os.Getenv("OPENROUTER_API_KEY"),
		"mistral":     os.Getenv("MISTRAL_API_KEY"),
		"agentrouter": os.Getenv("AGENTROUTER_API_KEY"),
	}
	n := 0
	for name, key := range envByProvider {
		if key == "" {
			continue
		}
		if p := ps.Get(name); p != nil && p.APIKey == "" {
			cp := *p
			cp.APIKey = key
			cp.Enabled = true
			if err := ps.Update(name, cp); err != nil {
				slog.Warn("provider env key refresh failed", "provider", name, "error", err)
			} else {
				n++
			}
		}
	}
	return n
}

func (ps *ProviderStore) mergeBuiltIn() {
	// Built-in providers: strictly OpenRouter, Mistral, AgentRouter.
	// Дефолтные baseURL вшиты fallback'ом: пустой baseURL молча уводил бы
	// запросы на api.openai.com (дефолт go-openai) с чужим ключом → 401,
	// выглядящий как «неживой ключ». Env-значения имеют приоритет.
	builtIn := []AIProvider{
		{
			Name:    "openrouter",
			BaseURL: envOr("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"),
			Model:   os.Getenv("OPENROUTER_MODEL"),
			Model2:  os.Getenv("OPENROUTER_MODEL2"),
			APIKey:  os.Getenv("OPENROUTER_API_KEY"),
			Enabled: os.Getenv("OPENROUTER_API_KEY") != "" && os.Getenv("OPENROUTER_MODEL") != "",
			BuiltIn: true,
		},
		{
			Name:    "mistral",
			BaseURL: envOr("MISTRAL_BASE_URL", "https://api.mistral.ai/v1"),
			Model:   os.Getenv("MISTRAL_MODEL"),
			APIKey:  os.Getenv("MISTRAL_API_KEY"),
			Enabled: os.Getenv("MISTRAL_API_KEY") != "" && os.Getenv("MISTRAL_MODEL") != "",
			BuiltIn: true,
		},
		{
			Name:    "agentrouter",
			BaseURL: envOr("AGENTROUTER_BASE_URL", "https://agentrouter.org/v1"),
			Model:   os.Getenv("AGENTROUTER_MODEL"),
			APIKey:  os.Getenv("AGENTROUTER_API_KEY"),
			Enabled: os.Getenv("AGENTROUTER_API_KEY") != "" && os.Getenv("AGENTROUTER_MODEL") != "",
			BuiltIn: true,
		},
	}

	// Add built-in providers that aren't already in the list. Ключи НЕ
	// перезаписываются из env: с миграцией 028 vault — единственный источник
	// ключей, введённых через UI, env-значения остаются дефолтом только для
	// CLI/headless-агентов (стиль «no-jira-vault-shared-models»).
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
}

// ToSafe converts a provider to its safe representation (no secrets).
func ToSafe(p AIProvider) SafeProvider {
	s := SafeProvider{
		Name:    p.Name,
		BaseURL: p.BaseURL,
		Model:   p.Model,
		HasKey:  p.APIKey != "",
		Enabled: p.Enabled,
		BuiltIn: p.BuiltIn,
		APIKind: p.APIKind,
	}
	if len(p.APIKey) > 4 {
		s.KeyHint = p.APIKey[:4] + "..." + p.APIKey[len(p.APIKey)-4:]
	} else if p.APIKey != "" {
		s.KeyHint = "****"
	}
	return s
}

func (ps *ProviderStore) ListSafeWithEffective(ctx context.Context, email string, vlt *vault.Vault) []SafeProvider {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	personal := map[string]bool{}
	if vlt != nil && vlt.Enabled() {
		for _, e := range vlt.ListAll(ctx) {
			if e.Owner != "" && e.Owner != vault.GlobalOwner {
				personal[strings.ToLower(e.Provider)] = true
			}
		}
	}
	out := make([]SafeProvider, len(ps.Providers))
	for i, p := range ps.Providers {
		s := ToSafe(p)
		s.HasPersonal = personal[strings.ToLower(p.Name)]
		if vlt != nil && vlt.Enabled() && email != "" {
			if _, m := vlt.ResolveEffective(ctx, email, p.Name); m != "" {
				s.EffectiveModel = m
			}
		}
		if s.EffectiveModel == "" {
			s.EffectiveModel = s.Model
		}
		out[i] = s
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
