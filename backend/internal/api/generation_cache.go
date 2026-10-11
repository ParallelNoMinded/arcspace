package api

// Кэш ответов LLM для генерации артефактов (ADR-042): тот же маршрут (провайдер
// и модель), промпт и параметры — тот же ответ, без вызова модели. Глобальный:
// один PRD в любом проекте даёт одни и те же схемы и WBS. «Сгенерировать с нуля»
// (WithFreshGeneration) идёт в модель в обход кэша и заменяет запись.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"arcspace/backend/internal/ai"

	"github.com/jackc/pgx/v5/pgxpool"
)

const generationCacheVersion = "g1"

var generationCachePool atomic.Pointer[pgxpool.Pool]

// SetGenerationCache включает кэш генерации (вызывается при старте сервера).
func SetGenerationCache(pool *pgxpool.Pool) { generationCachePool.Store(pool) }

type freshGenerationKey struct{}

// WithFreshGeneration — вызовы модели в обход кэша (ответ заменит запись).
func WithFreshGeneration(ctx context.Context) context.Context {
	return context.WithValue(ctx, freshGenerationKey{}, true)
}

func isFreshGeneration(ctx context.Context) bool {
	v, _ := ctx.Value(freshGenerationKey{}).(bool)
	return v
}

func generationCacheKey(route string, req ai.CompletionRequest) string {
	rf := ""
	if req.ResponseFormat != nil {
		rf = string(req.ResponseFormat.Type)
	}
	b, _ := json.Marshal(struct {
		V, Route, Purpose, RF string
		Temp                  float32
		MaxTokens             int
		Messages              []ai.Message
	}{generationCacheVersion, route, req.Purpose, rf, req.Temperature, req.MaxTokens, req.Messages})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// cacheableResponse — в кэш идёт только ответ, который вызывающий сможет
// использовать: разбор под назначение (схема с кодом, модель архитектуры,
// непустые задачи и т.п.), для прочих — валидный JSON, для сжатия PRD — текст.
// Иначе повтор того же промпта (ретраи вызывающих, повторный анализ) получал
// бы из кэша тот же негодный ответ.
func cacheableResponse(ctx context.Context, purpose, content string) bool {
	if strings.TrimSpace(content) == "" {
		return false
	}
	nonEmpty := func(key string) bool { return len(parseArrayResponse[json.RawMessage](content, key)) > 0 }
	switch {
	case purpose == "summarize":
		return true
	case strings.HasPrefix(purpose, "diagram."):
		d := parseC4Response(ctx, content)
		return d != nil && (strings.TrimSpace(d.PumlCode) != "" || strings.TrimSpace(d.OpenAPISpec) != "")
	case purpose == "arch.model", purpose == "arch.model.update":
		_, err := parseArchModel(content)
		return err == nil
	case purpose == "arch.components":
		return nonEmpty("components")
	case purpose == "wbs.prd":
		s, err := parseDolyaScope(content)
		return err == nil && len(s.Phases) > 0
	case purpose == "tasks", strings.HasPrefix(purpose, "wbs.tasks"):
		return nonEmpty("tasks")
	case purpose == "wbs.stories":
		return nonEmpty("stories")
	}
	return json.Valid([]byte(cleanAIJSON(content)))
}

// servedByRoute — ответ дала модель маршрута, а не аварийный фолбэк на другую:
// ответ чужой модели под штатным ключом отдавался бы и после восстановления.
func servedByRoute(route, model string) bool {
	i := strings.LastIndex(route, "|")
	want := ""
	if i >= 0 {
		want = strings.ToLower(strings.TrimSpace(route[i+1:]))
	}
	got := strings.ToLower(strings.TrimSpace(model))
	if want == "" || got == "" {
		return true // модель не известна одной из сторон — не с чем сверять
	}
	return strings.Contains(got, want) || strings.Contains(want, got)
}

const generationCacheTimeout = 3 * time.Second

// completeGeneration — вызов модели для генерации артефактов через кэш.
// Недетерминированные запросы и запуск без БД идут в модель напрямую.
func completeGeneration(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, provider string, req ai.CompletionRequest) (*ai.CompletionResponse, error) {
	pool := generationCachePool.Load()
	if pool == nil || !req.Deterministic {
		return router.CompleteWithQueuePreferred(ctx, queue, provider, req)
	}
	route := router.RouteSignature(ctx, provider, req.Purpose)
	key := generationCacheKey(route, req)
	if !isFreshGeneration(ctx) {
		qctx, cancel := context.WithTimeout(ctx, generationCacheTimeout)
		var content, model string
		err := pool.QueryRow(qctx,
			`UPDATE llm_cache SET hits = hits + 1, last_hit_at = NOW() WHERE key = $1 RETURNING response, model`,
			key).Scan(&content, &model)
		cancel()
		if err == nil {
			slog.Info("generation cache hit", "purpose", req.Purpose, "model", model)
			return &ai.CompletionResponse{Content: content, Model: model}, nil
		}
	}
	resp, err := router.CompleteWithQueuePreferred(ctx, queue, provider, req)
	if err != nil || resp == nil || !servedByRoute(route, resp.Model) || !cacheableResponse(ctx, req.Purpose, resp.Content) {
		return resp, err
	}
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), generationCacheTimeout)
	defer cancel()
	if _, werr := pool.Exec(wctx,
		`INSERT INTO llm_cache (key, purpose, model, response, prompt_tokens, completion_tokens)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (key) DO UPDATE SET response = EXCLUDED.response, model = EXCLUDED.model,
		   prompt_tokens = EXCLUDED.prompt_tokens, completion_tokens = EXCLUDED.completion_tokens,
		   created_at = NOW(), hits = 0`,
		key, req.Purpose, resp.Model, resp.Content, resp.Usage.PromptTokens, resp.Usage.CompletionTokens); werr != nil {
		slog.Warn("generation cache write failed", "purpose", req.Purpose, "error", werr)
	}
	return resp, nil
}
