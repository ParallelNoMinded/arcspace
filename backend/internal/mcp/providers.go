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
}

type SafeProvider struct {
	Name          string `json:"name"`
	BaseURL       string `json:"baseUrl"`
	Model         string `json:"model"`
	EffectiveModel string `json:"effectiveModel,omitempty"`
	HasKey        bool   `json:"hasKey"`
	Enabled       bool   `json:"enabled"`
	BuiltIn       bool   `json:"builtIn"`
	KeyHint       string `json:"keyHint,omitempty"`
}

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

func (ps *ProviderStore) mergeBuiltIn() {
	// Built-in providers: strictly OpenRouter, Mistral, AgentRouter
	builtIn := []AIProvider{
		{
			Name:    "openrouter",
			BaseURL: os.Getenv("OPENROUTER_BASE_URL"),
			Model:   os.Getenv("OPENROUTER_MODEL"),
			Model2:  os.Getenv("OPENROUTER_MODEL2"),
			APIKey:  os.Getenv("OPENROUTER_API_KEY"),
			Enabled: os.Getenv("OPENROUTER_API_KEY") != "" && os.Getenv("OPENROUTER_MODEL") != "",
			BuiltIn: true,
		},
		{
			Name:    "mistral",
			BaseURL: os.Getenv("MISTRAL_BASE_URL"),
			Model:   os.Getenv("MISTRAL_MODEL"),
			APIKey:  os.Getenv("MISTRAL_API_KEY"),
			Enabled: os.Getenv("MISTRAL_API_KEY") != "" && os.Getenv("MISTRAL_MODEL") != "",
			BuiltIn: true,
		},
		{
			Name:    "agentrouter",
			BaseURL: os.Getenv("AGENTROUTER_BASE_URL"),
			Model:   os.Getenv("AGENTROUTER_MODEL"),
			APIKey:  os.Getenv("AGENTROUTER_API_KEY"),
			Enabled: os.Getenv("AGENTROUTER_API_KEY") != "" && os.Getenv("AGENTROUTER_MODEL") != "",
			BuiltIn: true,
		},
	}

	// FIX(file-wins): env авторитетен для СЕКРЕТОВ встроенных провайдеров.
	// Записи, созданные через UI и попавшие в providers.json, физически не
	// могут хранить ключ (поле с тегом json:"-"), поэтому при загрузке
	// обновляем ключ из env — иначе первый же рестарт процесса внутри
	// контейнера обнулял бы ключи всех встроенных провайдеров.
	for i := range ps.Providers {
		p := &ps.Providers[i]
		for _, bp := range builtIn {
			if p.Name != bp.Name {
				continue
			}
			if bp.APIKey != "" && p.APIKey != bp.APIKey {
				slog.Info("builtin provider key refreshed from env", "provider", p.Name)
				p.APIKey = bp.APIKey
			}
			break
		}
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

func (ps *ProviderStore) ListSafeWithEffective(ctx context.Context, email string, vlt *vault.Vault) []SafeProvider {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	out := make([]SafeProvider, len(ps.Providers))
	for i, p := range ps.Providers {
		s := ToSafe(p)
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
