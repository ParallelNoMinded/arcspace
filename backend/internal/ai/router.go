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
)

var (
	ErrNoProviderConfigured = errors.New("no AI provider configured")
	ErrAllProvidersFailed   = errors.New("all AI providers failed")
)

type providerEntry struct {
	name string
	p    Provider
}

type Router struct {
	store        *mcp.ProviderStore
	providers    []providerEntry
	skipProvider map[string]bool
	mu           sync.RWMutex
}

func NewRouter(store *mcp.ProviderStore) *Router {
	r := &Router{
		store:        store,
		skipProvider: make(map[string]bool),
	}
	r.SyncFromStore()
	return r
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
		prov := NewOpenAICompatibleProvider(p.BaseURL, p.APIKey, p.Model)
		r.providers = append(r.providers, providerEntry{name: p.Name, p: prov})
		slog.Info("ai provider synced", "provider", p.Name, "model", p.Model)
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

func (r *Router) Complete(ctx context.Context, providerName string, req CompletionRequest) (*CompletionResponse, error) {
	var p Provider
	var err error

	if providerName == "" {
		p, err = r.DefaultProvider()
	} else {
		p, err = r.GetProvider(providerName)
	}
	if err != nil {
		return nil, err
	}

	return p.Complete(ctx, req)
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

		// Retry on rate limit / resource exhaustion (503, 429)
		const maxRetries = 3
		const retryDelay = 15 * time.Second
		var resp *CompletionResponse
		var err error
		for attempt := 0; attempt < maxRetries; attempt++ {
			pCtx, cancel := context.WithTimeout(ctx, time.Duration(TimeoutPerProvider)*time.Second)
			resp, err = entry.p.Complete(pCtx, req)
			cancel()
			if err == nil {
				break
			}
			errStr := err.Error()
			if !strings.Contains(errStr, "503") && !strings.Contains(errStr, "504") && !strings.Contains(errStr, "429") && !strings.Contains(errStr, "ResourceExhausted") {
				break
			}
			slog.Warn("ai provider retry", "provider", entry.name, "attempt", attempt+1, "error", err)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(retryDelay):
			}
		}
		if err == nil {
			slog.Info("ai provider success", "provider", entry.name)
			return resp, nil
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
