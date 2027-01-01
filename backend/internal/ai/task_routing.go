package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/vault"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Ключи и модели по типам задач (ADR-036). Администратор назначает группе
// задач ключ (глобальный или общий ключ хранилища, либо ключ провайдера из
// настроек) и модель. Вызовы модели с Purpose этой группы идут в назначенный
// провайдер с этим ключом и моделью; без назначения — прежняя логика
// (провайдер запроса / по умолчанию).

// TaskGroup — группа задач.
type TaskGroup string

const (
	GroupDiagrams TaskGroup = "diagrams"
	GroupAnalysis TaskGroup = "analysis"
	GroupWBS      TaskGroup = "wbs"
	GroupHermes   TaskGroup = "hermes"
	GroupChat     TaskGroup = "chat"
)

// TaskGroupInfo — описание группы для интерфейса.
type TaskGroupInfo struct {
	ID          TaskGroup `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
}

// TaskGroups — группы в порядке показа.
var TaskGroups = []TaskGroupInfo{
	{GroupDiagrams, "Генерация схем", "C1–C4, Deploy, Sequence, ER, API, починка и автоисправление схем"},
	{GroupAnalysis, "Анализ PRD", "Сводка требований, слайды, риски, BDD"},
	{GroupWBS, "WBS (встроенный конвейер)", "Разбор PRD в фазы, эпики и истории, генерация задач"},
	// Hermes здесь нет: у каждого пользователя свой рантайм (подписка) в личном кабинете (ADR-045).
	{GroupChat, "Чат помощника", "Треды, в которых модель не выбрана явно"},
}

// GroupForPurpose — группа по метке вызова (CompletionRequest.Purpose).
func GroupForPurpose(purpose string) (TaskGroup, bool) {
	p := strings.TrimSpace(purpose)
	switch {
	case strings.HasPrefix(p, "diagram."), strings.HasPrefix(p, "arch."):
		// arch.* — модель архитектуры, из которой рисуются схемы (ADR-041).
		return GroupDiagrams, true
	case p == "summarize" || p == "analyze" || strings.HasPrefix(p, "analyze."):
		return GroupAnalysis, true
	case p == "tasks" || strings.HasPrefix(p, "wbs."):
		return GroupWBS, true
	}
	return "", false
}

// KeyStore — ключ из настроек провайдера (не из хранилища ключей).
const KeyStore = "@provider"

// TaskRoute — назначение группы: чей ключ, какого провайдера и какая модель.
type TaskRoute struct {
	// Owner — владелец ключа: "" — глобальный, email — общий (shared) ключ
	// пользователя, KeyStore — ключ из настроек провайдера.
	Owner    string `json:"owner"`
	Provider string `json:"provider"`
	// KeyModel — модель записи хранилища (уникальность ключа: owner+provider+model).
	KeyModel  string    `json:"keyModel,omitempty"`
	Model     string    `json:"model"`
	UpdatedBy string    `json:"updatedBy,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ResolvedRoute — куда и с чем идёт запрос группы.
type ResolvedRoute struct {
	Group     TaskGroup
	Provider  string
	BaseURL   string
	APIKind   string
	Key       string
	KeySource string
	Model     string
}

const taskRoutingSettingsKey = "task_model_routing"

// TaskRouting — назначения групп (app_settings) и разрешение ключей.
type TaskRouting struct {
	pool  *pgxpool.Pool
	store *mcp.ProviderStore
	vault *vault.Vault

	mu       sync.Mutex
	cache    map[TaskGroup]TaskRoute
	loadedAt time.Time
}

func NewTaskRouting(pool *pgxpool.Pool, store *mcp.ProviderStore, vlt *vault.Vault) *TaskRouting {
	return &TaskRouting{pool: pool, store: store, vault: vlt}
}

const taskRoutingTTL = 15 * time.Second

// All — текущие назначения (кеш на taskRoutingTTL; Set сбрасывает кеш).
func (t *TaskRouting) All(ctx context.Context) (map[TaskGroup]TaskRoute, error) {
	if t == nil {
		return map[TaskGroup]TaskRoute{}, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cache != nil && time.Since(t.loadedAt) < taskRoutingTTL {
		return copyRoutes(t.cache), nil
	}
	if t.pool == nil {
		return map[TaskGroup]TaskRoute{}, nil
	}
	var raw []byte
	err := t.pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key=$1`, taskRoutingSettingsKey).Scan(&raw)
	routes := map[TaskGroup]TaskRoute{}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(raw, &routes); err != nil {
			return nil, fmt.Errorf("task routing: %w", err)
		}
	}
	t.cache, t.loadedAt = routes, time.Now()
	return copyRoutes(routes), nil
}

func copyRoutes(m map[TaskGroup]TaskRoute) map[TaskGroup]TaskRoute {
	out := make(map[TaskGroup]TaskRoute, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func validGroup(g TaskGroup) bool {
	for _, info := range TaskGroups {
		if info.ID == g {
			return true
		}
	}
	return false
}

// Set — назначить группе ключ и модель (route == nil — вернуть «по умолчанию»).
func (t *TaskRouting) Set(ctx context.Context, group TaskGroup, route *TaskRoute) error {
	if t == nil || t.pool == nil {
		return errors.New("хранилище настроек недоступно")
	}
	if !validGroup(group) {
		return fmt.Errorf("неизвестная группа задач %q", group)
	}
	routes, err := t.All(ctx)
	if err != nil {
		return err
	}
	if route == nil {
		delete(routes, group)
	} else {
		routes[group] = *route
	}
	raw, _ := json.Marshal(routes)
	if _, err := t.pool.Exec(ctx,
		`INSERT INTO app_settings (key, value, updated_at) VALUES ($1, $2::jsonb, NOW())
		 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`,
		taskRoutingSettingsKey, string(raw)); err != nil {
		return err
	}
	t.mu.Lock()
	t.cache, t.loadedAt = nil, time.Time{}
	t.mu.Unlock()
	return nil
}

// Resolve — назначение группы с ключом и адресом провайдера. ok=false —
// группа не назначена (прежняя логика); ошибка — назначена, но не исполнима.
func (t *TaskRouting) Resolve(ctx context.Context, group TaskGroup) (ResolvedRoute, bool, error) {
	if t == nil {
		return ResolvedRoute{}, false, nil
	}
	routes, err := t.All(ctx)
	if err != nil {
		return ResolvedRoute{}, false, err
	}
	route, ok := routes[group]
	if !ok {
		return ResolvedRoute{}, false, nil
	}
	rr, err := t.ResolveRoute(ctx, route)
	rr.Group = group
	return rr, true, err
}

// ResolveRoute — ключ, адрес и модель для назначения.
func (t *TaskRouting) ResolveRoute(ctx context.Context, route TaskRoute) (ResolvedRoute, error) {
	rr := ResolvedRoute{Provider: route.Provider, Model: strings.TrimSpace(route.Model)}
	var p *mcp.AIProvider
	if t.store != nil {
		p = t.store.Get(route.Provider)
	}
	if p == nil {
		return rr, fmt.Errorf("провайдер %q не найден в настройках", route.Provider)
	}
	rr.BaseURL, rr.APIKind = strings.TrimSpace(p.BaseURL), p.APIKind
	if rr.Model == "" {
		rr.Model = firstNonEmpty(route.KeyModel, p.Model)
	}
	switch {
	case route.Owner == KeyStore:
		rr.Key, rr.KeySource = strings.TrimSpace(p.APIKey), "провайдер: "+route.Provider
	case t.vault == nil || !t.vault.Enabled():
		return rr, errors.New("хранилище ключей недоступно")
	case route.Owner == vault.GlobalOwner:
		// осознанно игнорируем ошибку: ключа может не быть — тогда пробуем общий
		// ключ провайдера, а если и его нет, ниже вернётся ошибка «ключ не найден».
		// осознанно игнорируем: ошибка не влияет на результат операции.
		rr.Key, _ = t.vault.ResolveModel(ctx, vault.GlobalOwner, route.Provider, route.KeyModel)
		if rr.Key == "" {
			// осознанно игнорируем: ошибка не влияет на результат операции.
			rr.Key, _ = t.vault.Resolve(ctx, vault.GlobalOwner, route.Provider)
		}
		rr.KeySource = "глобальный ключ: " + route.Provider
	default:
		owner, k, _ := t.vault.ResolveShared(ctx, route.Provider, route.KeyModel)
		if owner == route.Owner {
			rr.Key = k
		}
		rr.KeySource = "общий ключ " + route.Owner + ": " + route.Provider
	}
	if rr.Key == "" {
		return rr, fmt.Errorf("ключ %s не найден — выберите другой ключ", rr.KeySource)
	}
	if rr.BaseURL == "" {
		return rr, fmt.Errorf("у провайдера %q не задан адрес API", route.Provider)
	}
	if rr.Model == "" {
		return rr, errors.New("не выбрана модель")
	}
	return rr, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// KeyHint — последние символы ключа для логов и интерфейса.
func KeyHint(key string) string {
	if len(key) <= 4 {
		return "…"
	}
	return "…" + key[len(key)-4:]
}

// ─── Исполнение в Router ─────────────────────────────────────────────────────

var routedProviders sync.Map // ключ кеша → *OpenAICompatibleProvider

func routedProvider(rr ResolvedRoute) Provider {
	sum := sha256.Sum256([]byte(rr.Key))
	id := strings.Join([]string{rr.Provider, rr.BaseURL, rr.APIKind, rr.Model, hex.EncodeToString(sum[:8])}, "|")
	if p, ok := routedProviders.Load(id); ok {
		return p.(Provider)
	}
	prov := newOpenAICompatibleProvider(rr.Provider, rr.BaseURL, rr.Key, rr.Model)
	prov.apiKind = NormalizeAPIKind(rr.APIKind)
	actual, _ := routedProviders.LoadOrStore(id, prov)
	return actual.(Provider)
}

// SetTaskRouting подключает назначения ключей и моделей по группам задач.
func (r *Router) SetTaskRouting(t *TaskRouting) {
	r.mu.Lock()
	r.routing = t
	r.mu.Unlock()
}

// TaskRouting — назначения роутера (nil — не подключены).
func (r *Router) TaskRouting() *TaskRouting {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.routing
}

// completeRouted — запрос через назначение группы его Purpose. handled=false —
// группа не назначена, вызывающий идёт прежним путём.
func (r *Router) completeRouted(ctx context.Context, q *RequestQueue, req CompletionRequest) (*CompletionResponse, bool, error) {
	group, ok := GroupForPurpose(req.Purpose)
	if !ok || r.isPinned() { // явный выбор модели важнее назначения группы
		return nil, false, nil
	}
	rr, ok, err := r.TaskRouting().Resolve(ctx, group)
	if !ok {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, fmt.Errorf("модель для задач «%s»: %w", groupTitle(group), err)
	}
	if q != nil {
		if err := q.Acquire(ctx); err != nil {
			return nil, true, err
		}
		defer q.Release()
	}
	resp, err := routedProvider(rr).Complete(ctx, req)
	return resp, true, err
}

// CompleteRoute — разовый запрос по назначению (проверка из администрирования).
func CompleteRoute(ctx context.Context, rr ResolvedRoute, req CompletionRequest) (*CompletionResponse, error) {
	return routedProvider(rr).Complete(ctx, req)
}

func groupTitle(g TaskGroup) string {
	for _, info := range TaskGroups {
		if info.ID == g {
			return info.Title
		}
	}
	return string(g)
}
