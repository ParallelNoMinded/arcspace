package ai

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/vault"
)

var (
	ErrNoProviderConfigured = errors.New("no AI provider configured")
	ErrAllProvidersFailed   = errors.New("all AI providers failed")
	ErrProviderRequestFailed = errors.New("provider request failed")
)

type providerEntry struct {
	name     string
	p        Provider
	fallback Provider // запасная модель (Model2) того же провайдера, nil если нет
}

type Router struct {
	store        *mcp.ProviderStore
	providers    []providerEntry
	skipProvider map[string]bool
	mu           sync.RWMutex

	// strict — если true, jobs/agents не перебирают чужие провайдеры.
	// defaultProvider — имя провайдера по умолчанию для fallback chat-запросов.
	strict          bool
	defaultProvider string
	// routing — ключи и модели по группам задач (администрирование, ADR-036).
	routing *TaskRouting
	// pinned — модель выбрана пользователем явно (плашка или окно выбора модели,
	// CloneWithKeysAndModel): назначения групп задач не применяются, провайдер
	// по умолчанию — выбранный.
	pinned bool
}

func NewRouter(store *mcp.ProviderStore) *Router {
	r := &Router{
		store:        store,
		skipProvider: make(map[string]bool),
	}
		r.SyncFromStore()
	return r
}

// Configure устанавливает режим строгого выбора провайдера.
// strict=true: jobs/agents используют только явно указанный или defaultProvider,
//   не перебирая альтернативные провайдеры при ошибке.
// strict=false: fallback на другие провайдеры работает как обычно.
// defaultProvider — имя основного провайдера для fallback chat-запросов.
func (r *Router) Configure(strict bool, defaultProvider string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.strict = strict
	r.defaultProvider = defaultProvider
}

// HydrateKeys восстанавливает in-memory ключи стора после старта.
// Файл providers.json ключей не хранит (APIKey json:"-"), поэтому после
// каждого рестарта роутер оставался без ключей: карточки «нет ключа»,
// анализ падал, а чат (идущий в vault напрямую) работал. Источники по
// приоритету: vault global → env встроенных провайдеров.
func (r *Router) HydrateKeys(ctx context.Context, vlt *vault.Vault) (vaultN, envN int) {
	if r.store == nil {
		return 0, 0
	}
	if vlt != nil {
		for name, key := range vlt.HydrateGlobal(ctx) {
			if key == "" {
				continue
			}
			if p := r.store.Get(name); p != nil && p.APIKey == "" {
				cp := *p
				cp.APIKey = key
				// Ключ есть = провайдер рабочий: SyncFromStore пропускает
				// disabled, без этого флага регидрация не оживляет роутер.
				cp.Enabled = true
				if err := r.store.Update(name, cp); err != nil {
					slog.Warn("ai hydrate vault key failed", "provider", name, "error", err)
				} else {
					vaultN++
				}
			}
		}
		// Модели: запись стора без модели шлёт upstream пустой model
		// (400 Missing model parameter). Vault — источник намерения
		// пользователя, поэтому его модель перекрывает и stale-дефолт
		// (напр. anthropic/claude-opus-5 из compose): иначе в запросы
		// уходит не та модель, что в «Ключах пользователей».
		for _, e := range vlt.ListAll(ctx) {
			if e.Owner != vault.GlobalOwner || strings.TrimSpace(e.Model) == "" {
				continue
			}
			want := strings.TrimSpace(e.Model)
			var hit *mcp.AIProvider
			for _, p := range r.store.List() {
				if strings.EqualFold(p.Name, e.Provider) {
					cp := p
					hit = &cp
					break
				}
			}
			if hit != nil && hit.Model != want {
				hit.Model = want
				if err := r.store.Update(hit.Name, *hit); err != nil {
					slog.Warn("ai hydrate vault model failed", "provider", hit.Name, "error", err)
				}
			}
		}
	}
	envN = r.store.RefreshKeysFromEnv()
	r.SyncFromStore()
	return vaultN, envN
}

// SyncFromStore rebuilds provider instances from the ProviderStore.
func (r *Router) SyncFromStore() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.providers = nil
	for _, p := range r.store.List() {
		if !p.Enabled {
			continue
		}
		// Имя провайдера передаём внутрь: некоторым площадкам нужны фирменные
		// заголовки (agentrouter — claude-cli UA, иначе 401 анти-бот фильтра).
		prov := newOpenAICompatibleProvider(p.Name, p.BaseURL, p.APIKey, p.Model)
		prov.apiKind = NormalizeAPIKind(p.APIKind)
		entry := providerEntry{name: p.Name, p: prov}
		if p.Model2 != "" && p.Model2 != p.Model {
			fb := newOpenAICompatibleProvider(p.Name, p.BaseURL, p.APIKey, p.Model2)
			fb.apiKind = NormalizeAPIKind(p.APIKind)
			entry.fallback = fb
		}
		r.providers = append(r.providers, entry)
		slog.Info("ai provider synced", "provider", p.Name, "model", p.Model, "model2", p.Model2)
	}
}

func (r *Router) DefaultProvider() (Provider, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.providers) == 0 {
		return nil, ErrNoProviderConfigured
	}
	return r.providers[0].p, nil
}

func (r *Router) GetProvider(name string) (Provider, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, entry := range r.providers {
		if entry.name == name {
			return entry.p, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrNoProviderConfigured, name)
}

// CloneWithUserKeys возвращает клон роутера, в котором у провайдеров, указанных
// в userKeys (name → apiKey), подменён ключ на персональный ключ пользователя.
// Используется для analyze/diagram job'ов: персональные ключи vault применяются
// только к этому запросу, не меняя глобальный стор. matched=false — ни один
// провайдер не получил персональный ключ (можно использовать исходный роутер).
func (r *Router) CloneWithUserKeys(userKeys map[string]string) (*Router, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.providers) == 0 || len(userKeys) == 0 {
		return nil, false
	}
	clone := &Router{
		store:           r.store,
		skipProvider:    make(map[string]bool),
		strict:          r.strict,
		defaultProvider: r.defaultProvider,
		routing:         r.routing,
	}
	matched := false
	for _, e := range r.providers {
		// Ключи карты — в нижнем регистре (см. HydrateUser): написание имени
		// в сторе и в vault может различаться регистром.
		k, ok := userKeys[strings.ToLower(e.name)]
		if !ok || k == "" {
			clone.providers = append(clone.providers, e)
			continue
		}
		p := r.store.Get(e.name)
		if p == nil {
			clone.providers = append(clone.providers, e)
			continue
		}
		prov := newOpenAICompatibleProvider(e.name, p.BaseURL, k, p.Model)
		prov.apiKind = NormalizeAPIKind(p.APIKind)
		entry := providerEntry{name: e.name, p: prov}
		if p.Model2 != "" && p.Model2 != p.Model {
			fb := newOpenAICompatibleProvider(e.name, p.BaseURL, k, p.Model2)
			fb.apiKind = NormalizeAPIKind(p.APIKind)
			entry.fallback = fb
		}
		clone.providers = append(clone.providers, entry)
		matched = true
	}
	if !matched {
		return nil, false
	}
	return clone, true
}

// CloneWithKeysAndModel — как CloneWithUserKeys, плюс подмена модели у одного
// провайдера (name — регистронезависимо, пустое — первый/дефолтный провайдер).
// Используется запуском анализа с плашки-пресета (ADR-046): модель пресета
// действует только на этот job, глобальный стор не меняется.
// matched=false — не к кому применить (можно использовать исходный роутер).
func (r *Router) CloneWithKeysAndModel(userKeys map[string]string, provider, model string) (*Router, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.providers) == 0 || (len(userKeys) == 0 && model == "") {
		return nil, false
	}
	target := strings.ToLower(strings.TrimSpace(provider))
	clone := &Router{
		store:           r.store,
		skipProvider:    make(map[string]bool),
		strict:          r.strict,
		defaultProvider: r.defaultProvider,
		routing:         r.routing,
	}
	matched := false
	for i, e := range r.providers {
		k, ok := userKeys[strings.ToLower(e.name)]
		personal := ok && k != ""
		isTarget := model != "" && (target == "" && i == 0 || target != "" && strings.EqualFold(e.name, target))
		if !personal && !isTarget {
			clone.providers = append(clone.providers, e)
			continue
		}
		p := r.store.Get(e.name)
		if p == nil {
			clone.providers = append(clone.providers, e)
			continue
		}
		key := p.APIKey
		if personal {
			key = k
		}
		useModel := p.Model
		if isTarget {
			useModel = model
		}
		prov := newOpenAICompatibleProvider(e.name, p.BaseURL, key, useModel)
		prov.apiKind = NormalizeAPIKind(p.APIKind)
		entry := providerEntry{name: e.name, p: prov}
		if p.Model2 != "" && p.Model2 != useModel {
			fb := newOpenAICompatibleProvider(e.name, p.BaseURL, key, p.Model2)
			fb.apiKind = NormalizeAPIKind(p.APIKind)
			entry.fallback = fb
		}
		clone.providers = append(clone.providers, entry)
		matched = true
		if isTarget {
			clone.pinned, clone.defaultProvider = true, e.name
		}
	}
	if !matched {
		return nil, false
	}
	return clone, true
}

// isPinned — модель выбрана явно (см. Router.pinned).
func (r *Router) isPinned() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.pinned
}

func (r *Router) Complete(ctx context.Context, providerName string, req CompletionRequest) (*CompletionResponse, error) {
	entry, err := r.findEntry(providerName)
	if err != nil {
		return nil, err
	}

	resp, err := entry.p.Complete(ctx, req)
	if err != nil && entry.fallback != nil && isRetryableUpstreamError(err) && ctx.Err() == nil {
		slog.Warn("ai model fallback", "provider", entry.name, "from", entry.p.Models()[0], "to", entry.fallback.Models()[0], "error", err)
		resp, err = entry.fallback.Complete(ctx, req)
	}
	return resp, err
}

func (r *Router) findEntry(providerName string) (providerEntry, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if providerName == "" {
		if len(r.providers) == 0 {
			return providerEntry{}, ErrNoProviderConfigured
		}
		return r.providers[0], nil
	}
	for _, entry := range r.providers {
		if entry.name == providerName {
			return entry, nil
		}
	}
	return providerEntry{}, fmt.Errorf("%w: %s", ErrNoProviderConfigured, providerName)
}

// completeWithRetries выполняет запрос к провайдеру с повторами на
// перегрузку (429/503/504) и собственным таймаутом TimeoutPerProvider.
func completeWithRetries(ctx context.Context, p Provider, req CompletionRequest) (*CompletionResponse, error) {
	const maxRetries = 3
	var resp *CompletionResponse
	var err error
	for attempt := 0; attempt < maxRetries; attempt++ {
		pCtx, cancel := context.WithTimeout(ctx, time.Duration(TimeoutPerProvider)*time.Second)
		resp, err = p.Complete(pCtx, req)
		cancel()
		if err == nil {
			return resp, nil
		}
		errStr := err.Error()
		if !strings.Contains(errStr, "503") && !strings.Contains(errStr, "504") && !strings.Contains(errStr, "429") && !strings.Contains(errStr, "ResourceExhausted") {
			return nil, err
		}
		slog.Warn("ai provider retry", "provider", p.Models()[0], "attempt", attempt+1, "error", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(providerRetryDelay):
		}
	}
	return nil, err
}

func (r *Router) CompleteWithFallback(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	r.mu.RLock()
	providersCopy := make([]providerEntry, len(r.providers))
	copy(providersCopy, r.providers)
	r.mu.RUnlock()

	if len(providersCopy) == 0 {
		return nil, ErrNoProviderConfigured
	}

	var lastErr error
	for _, entry := range providersCopy {
		if r.skipProvider[entry.name] {
			slog.Debug("ai provider skipped", "provider", entry.name)
			continue
		}

		resp, err := completeWithRetries(ctx, entry.p, req)
		if err == nil {
			slog.Info("ai provider success", "provider", entry.name)
			return resp, nil
		}

		// Фолбэк на запасную модель того же провайдера (со свежим таймаутом)
		if entry.fallback != nil && isRetryableUpstreamError(err) && ctx.Err() == nil {
			slog.Warn("ai model fallback", "provider", entry.name, "from", entry.p.Models()[0], "to", entry.fallback.Models()[0], "error", err)
			resp, err = completeWithRetries(ctx, entry.fallback, req)
			if err == nil {
				slog.Info("ai provider success", "provider", entry.name, "model", entry.fallback.Models()[0])
				return resp, nil
			}
		}

		slog.Warn("ai provider error", "provider", entry.name, "error", err)
		lastErr = err
	}

	return nil, fmt.Errorf("%w: last error — %v", ErrAllProvidersFailed, lastErr)
}

func (r *Router) MarkHealthy(name string, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.skipProvider[name] = !ok
}

func (r *Router) ListProviders() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, len(r.providers))
	for i, entry := range r.providers {
		names[i] = entry.name
	}
	return names
}

func (r *Router) ListModels(providerName string) ([]string, error) {
	p, err := r.GetProvider(providerName)
	if err != nil {
		return nil, err
	}
	return p.Models(), nil
}

func (r *Router) GetProviderStatuses() []ProviderStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	statuses := make([]ProviderStatus, 0, len(r.providers))
	for _, entry := range r.providers {
		configured := entry.p.IsConfigured()
		lastError := ""
		if !configured {
			lastError = "provider not configured (missing API key or init failed)"
		}
		statuses = append(statuses, ProviderStatus{
			Name:       entry.name,
			Configured: configured,
			Model:      entry.p.Models()[0],
			LastError:  lastError,
			Models:     entry.p.Models(),
			})
	}
		return statuses
}
