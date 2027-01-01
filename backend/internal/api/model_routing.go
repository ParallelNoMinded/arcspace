package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/vault"
)

// Администрирование → «Модели для задач» (ADR-036): группам задач назначаются
// ключ (глобальный / общий ключ хранилища или ключ провайдера из настроек) и
// модель из доступных этому ключу.
//
//   GET    /api/admin/model-routing                 группы, назначения, ключи
//   PUT    /api/admin/model-routing/{group}         {owner, provider, keyModel, model}
//   DELETE /api/admin/model-routing/{group}         вернуть «по умолчанию»
//   POST   /api/admin/model-routing/{group}/test    проверить (тело — назначение до сохранения)
//   GET    /api/admin/model-routing/models?owner=&provider=&keyModel=   модели ключа

// RoutingKey — ключ, который можно назначить группе.
type RoutingKey struct {
	Owner    string `json:"owner"` // "" — глобальный, email — общий, "@provider" — из настроек
	Provider string `json:"provider"`
	KeyModel string `json:"keyModel,omitempty"`
	Last4    string `json:"last4,omitempty"`
	Shared   bool   `json:"shared"`
	BaseURL  string `json:"baseUrl,omitempty"`
	// Available — провайдер ключа есть в настройках (известен адрес API).
	Available bool `json:"available"`
}

type routingGroupView struct {
	ai.TaskGroupInfo
	Route *ai.TaskRoute `json:"route,omitempty"`
	// Ready — назначение исполнимо (ключ найден); Error — почему нет.
	Ready   bool   `json:"ready"`
	Error   string `json:"error,omitempty"`
	KeyHint string `json:"keyHint,omitempty"`
}

// ModelRoutingHandler — API раздела «Модели для задач» (только admin).
func ModelRoutingHandler(routing *ai.TaskRouting, providers *mcp.ProviderStore, vlt *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if routing == nil {
			JSONError(w, "настройки моделей недоступны (нет базы данных)", http.StatusServiceUnavailable)
			return
		}
		path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/model-routing"), "/")
		parts := strings.Split(path, "/")
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		switch {
		case path == "" && r.Method == http.MethodGet:
			routingOverview(ctx, w, routing, providers, vlt)
		case path == "models" && r.Method == http.MethodGet:
			q := r.URL.Query()
			route := ai.TaskRoute{Owner: q.Get("owner"), Provider: q.Get("provider"), KeyModel: q.Get("keyModel"), Model: "-"}
			rr, err := routing.ResolveRoute(ctx, route)
			if err != nil {
				JSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
			models, err := listProviderModels(ctx, rr)
			if err != nil {
				writeJSON(w, http.StatusOK, map[string]any{"models": []string{}, "error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"models": models})
		case len(parts) == 1 && r.Method == http.MethodPut:
			var route ai.TaskRoute
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&route); err != nil {
				JSONError(w, "bad json", http.StatusBadRequest)
				return
			}
			route.Model = strings.TrimSpace(route.Model)
			if _, err := routing.ResolveRoute(ctx, route); err != nil {
				JSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
			route.UpdatedBy, route.UpdatedAt = auth.ContextEmail(r.Context()), time.Now().UTC()
			if err := routing.Set(ctx, ai.TaskGroup(parts[0]), &route); err != nil {
				JSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
			slog.Info("task route set", "group", parts[0], "provider", route.Provider, "model", route.Model, "owner", route.Owner, "by", route.UpdatedBy)
			routingOverview(ctx, w, routing, providers, vlt)
		case len(parts) == 1 && r.Method == http.MethodDelete:
			if err := routing.Set(ctx, ai.TaskGroup(parts[0]), nil); err != nil {
				JSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
			slog.Info("task route reset", "group", parts[0], "by", auth.ContextEmail(r.Context()))
			routingOverview(ctx, w, routing, providers, vlt)
		case len(parts) == 2 && parts[1] == "test" && r.Method == http.MethodPost:
			testRoute(ctx, w, r, routing, ai.TaskGroup(parts[0]))
		default:
			JSONError(w, "not found", http.StatusNotFound)
		}
	}
}

func routingOverview(ctx context.Context, w http.ResponseWriter, routing *ai.TaskRouting, providers *mcp.ProviderStore, vlt *vault.Vault) {
	routes, err := routing.All(ctx)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	groups := make([]routingGroupView, 0, len(ai.TaskGroups))
	for _, info := range ai.TaskGroups {
		g := routingGroupView{TaskGroupInfo: info}
		if route, ok := routes[info.ID]; ok {
			route := route
			g.Route = &route
			if rr, err := routing.ResolveRoute(ctx, route); err != nil {
				g.Error = err.Error()
			} else {
				g.Ready, g.KeyHint = true, ai.KeyHint(rr.Key)
			}
		}
		groups = append(groups, g)
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups, "keys": routingKeys(ctx, providers, vlt)})
}

// routingKeys — глобальные и общие ключи хранилища и ключи провайдеров из
// настроек (без записи в хранилище). Личные ключи пользователей не предлагаются.
func routingKeys(ctx context.Context, providers *mcp.ProviderStore, vlt *vault.Vault) []RoutingKey {
	byName := map[string]*mcp.AIProvider{}
	if providers != nil {
		for _, p := range providers.List() {
			p := p
			byName[strings.ToLower(p.Name)] = &p
		}
	}
	keys := []RoutingKey{}
	inVault := map[string]bool{}
	if vlt != nil {
		for _, e := range vlt.ListAll(ctx) {
			if e.Owner != vault.GlobalOwner && !e.Shared {
				continue
			}
			k := RoutingKey{Owner: e.Owner, Provider: e.Provider, KeyModel: e.Model, Last4: e.Last4, Shared: e.Shared}
			if p := byName[strings.ToLower(e.Provider)]; p != nil {
				k.Provider, k.BaseURL, k.Available = p.Name, p.BaseURL, strings.TrimSpace(p.BaseURL) != ""
			}
			if e.Owner == vault.GlobalOwner {
				inVault[strings.ToLower(e.Provider)] = true
			}
			keys = append(keys, k)
		}
	}
	if providers != nil {
		for _, p := range providers.List() {
			if strings.TrimSpace(p.APIKey) == "" || inVault[strings.ToLower(p.Name)] {
				continue
			}
			last4 := ""
			if k := strings.TrimSpace(p.APIKey); len(k) > 4 {
				last4 = k[len(k)-4:]
			}
			keys = append(keys, RoutingKey{Owner: ai.KeyStore, Provider: p.Name, KeyModel: p.Model, Last4: last4,
				BaseURL: p.BaseURL, Available: strings.TrimSpace(p.BaseURL) != ""})
		}
	}
	sort.SliceStable(keys, func(i, j int) bool {
		if keys[i].Provider != keys[j].Provider {
			return keys[i].Provider < keys[j].Provider
		}
		return keys[i].Owner < keys[j].Owner
	})
	return keys
}

// listProviderModels — модели, доступные ключу: GET {base}/models
// (OpenAI-совместимый список; для Anthropic — с его заголовками).
func listProviderModels(ctx context.Context, rr ai.ResolvedRoute) ([]string, error) {
	u := strings.TrimRight(rr.BaseURL, "/") + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+rr.Key)
	if pu, err := url.Parse(rr.BaseURL); err == nil && strings.Contains(pu.Host, "anthropic.com") {
		req.Header.Set("x-api-key", rr.Key)
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("список моделей недоступен: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("список моделей недоступен: HTTP %d %s", resp.StatusCode, truncate(strings.TrimSpace(string(body)), 200))
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("список моделей: неожиданный ответ")
	}
	out := make([]string, 0, len(list.Data))
	for _, m := range list.Data {
		if id := strings.TrimSpace(m.ID); id != "" {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out, nil
}

// testRoute — короткий запрос к модели назначения (тело — назначение до
// сохранения; пусто — сохранённое).
func testRoute(ctx context.Context, w http.ResponseWriter, r *http.Request, routing *ai.TaskRouting, group ai.TaskGroup) {
	var route ai.TaskRoute
	// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&route)
	var rr ai.ResolvedRoute
	var err error
	if route.Provider != "" {
		rr, err = routing.ResolveRoute(ctx, route)
	} else {
		var ok bool
		rr, ok, err = routing.Resolve(ctx, group)
		if !ok {
			JSONError(w, "группе не назначены ключ и модель", http.StatusBadRequest)
			return
		}
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	started := time.Now()
	resp, err := ai.CompleteRoute(ctx, rr, ai.CompletionRequest{
		Messages:  []ai.Message{{Role: "user", Content: "Ответь одним словом: готов."}},
		MaxTokens: 16,
		Purpose:   "provider.test",
	})
	out := map[string]any{"ok": err == nil, "model": rr.Model, "keyHint": ai.KeyHint(rr.Key), "latencyMs": time.Since(started).Milliseconds()}
	if err != nil {
		out["error"] = truncate(err.Error(), 400)
	} else if resp != nil {
		out["reply"] = truncate(strings.TrimSpace(resp.Content), 200)
	}
	writeJSON(w, http.StatusOK, out)
}
