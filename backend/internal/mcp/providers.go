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
Model2  string `json:"model2,omitempty"`
APIKey  string `json:"-"`
Enabled bool   `json:"enabled"`
BuiltIn bool   `json:"builtIn"`
}

type SafeProvider struct {
Name    string `json:"name"`
BaseURL string `json:"baseUrl"`
Model   string `json:"model"`
HasKey  bool   `json:"hasKey"`
Enabled bool   `json:"enabled"`
BuiltIn bool   `json:"builtIn"`
KeyHint string `json:"keyHint,omitempty"`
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
// Built-in providers: enabled ONLY if both API_KEY and MODEL are set in .env
builtIn := []AIProvider{
{Name: "openrouter", BaseURL: os.Getenv("OPENROUTER_BASE_URL"), Model: os.Getenv("OPENROUTER_MODEL"), APIKey: os.Getenv("OPENROUTER_API_KEY"), Enabled: os.Getenv("OPENROUTER_API_KEY") != "" && os.Getenv("OPENROUTER_MODEL") != "", BuiltIn: true},
{Name: "nvidia", BaseURL: os.Getenv("NVIDIA_BASE_URL"), Model: os.Getenv("NVIDIA_MODEL"), Model2: os.Getenv("NVIDIA_MODEL2"), APIKey: os.Getenv("NVIDIA_API_KEY"), Enabled: os.Getenv("NVIDIA_API_KEY") != "" && os.Getenv("NVIDIA_MODEL") != "", BuiltIn: true},
{Name: "groq", BaseURL: os.Getenv("GROQ_BASE_URL"), Model: os.Getenv("GROQ_MODEL"), APIKey: os.Getenv("GROQ_API_KEY"), Enabled: os.Getenv("GROQ_API_KEY") != "" && os.Getenv("GROQ_MODEL") != "", BuiltIn: true},
// {Name: "ollama", BaseURL: os.Getenv("OLLAMA_BASE_URL"), Model: os.Getenv("OLLAMA_MODEL"), APIKey: "", Enabled: os.Getenv("OLLAMA_BASE_URL") != "" && os.Getenv("OLLAMA_MODEL") != "", BuiltIn: true},
	// NOTE: ollama disabled - not running locally, enable manually if needed
{Name: "deepseek", BaseURL: os.Getenv("DEEPSEEK_BASE_URL"), Model: os.Getenv("DEEPSEEK_MODEL"), APIKey: os.Getenv("DEEPSEEK_API_KEY"), Enabled: os.Getenv("DEEPSEEK_API_KEY") != "" && os.Getenv("DEEPSEEK_MODEL") != "", BuiltIn: true},
{Name: "google", BaseURL: os.Getenv("GOOGLE_BASE_URL"), Model: os.Getenv("GOOGLE_MODEL"), APIKey: os.Getenv("GOOGLE_GENERATIVE_AI_API_KEY"), Enabled: os.Getenv("GOOGLE_GENERATIVE_AI_API_KEY") != "" && os.Getenv("GOOGLE_MODEL") != "", BuiltIn: true},
{Name: "anthropic", BaseURL: os.Getenv("ANTHROPIC_BASE_URL"), Model: os.Getenv("ANTHROPIC_MODEL"), APIKey: os.Getenv("ANTHROPIC_API_KEY"), Enabled: os.Getenv("ANTHROPIC_API_KEY") != "" && os.Getenv("ANTHROPIC_MODEL") != "", BuiltIn: true},
// {Name: "cerebras", BaseURL: os.Getenv("CEREBRAS_BASE_URL"), Model: os.Getenv("CEREBRAS_MODEL"), APIKey: os.Getenv("CEREBRAS_API_KEY"), Enabled: os.Getenv("CEREBRAS_API_KEY") != "" && os.Getenv("CEREBRAS_MODEL") != "", BuiltIn: true},
// {Name: "sambanova", BaseURL: os.Getenv("SAMBANOVA_BASE_URL"), Model: os.Getenv("SAMBANOVA_MODEL"), APIKey: os.Getenv("SAMBANOVA_API_KEY"), Enabled: os.Getenv("SAMBANOVA_API_KEY") != "" && os.Getenv("SAMBANOVA_MODEL") != "", BuiltIn: true},
{Name: "together", BaseURL: os.Getenv("TOGETHER_BASE_URL"), Model: os.Getenv("TOGETHER_MODEL"), APIKey: os.Getenv("TOGETHER_API_KEY"), Enabled: os.Getenv("TOGETHER_API_KEY") != "" && os.Getenv("TOGETHER_MODEL") != "", BuiltIn: true},
{Name: "huggingface", BaseURL: os.Getenv("HUGGINGFACE_BASE_URL"), Model: os.Getenv("HUGGINGFACE_MODEL"), APIKey: os.Getenv("HUGGINGFACE_API_KEY"), Enabled: os.Getenv("HUGGINGFACE_API_KEY") != "" && os.Getenv("HUGGINGFACE_MODEL") != "", BuiltIn: true},
{Name: "vertexai", BaseURL: os.Getenv("VERTEXAI_BASE_URL"), Model: os.Getenv("VERTEXAI_MODEL"), APIKey: os.Getenv("VERTEXAI_API_KEY"), Enabled: os.Getenv("VERTEXAI_API_KEY") != "" && os.Getenv("VERTEXAI_MODEL") != "", BuiltIn: true},
{Name: "mistral", BaseURL: os.Getenv("MISTRAL_BASE_URL"), Model: os.Getenv("MISTRAL_MODEL"), APIKey: os.Getenv("MISTRAL_API_KEY"), Enabled: os.Getenv("MISTRAL_API_KEY") != "" && os.Getenv("MISTRAL_MODEL") != "", BuiltIn: true},
}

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
s := SafeProvider{Name: p.Name, BaseURL: p.BaseURL, Model: p.Model, HasKey: p.APIKey != "", Enabled: p.Enabled, BuiltIn: p.BuiltIn}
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

