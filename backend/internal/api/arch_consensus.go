package api

// Консенсус модели архитектуры: K независимых прогонов, в модель попадают
// элементы, которые построило большинство прогонов. Остальные — нестабильные:
// они не попадают в схемы и показываются архитектору как риск («модель то
// предлагает, то нет — решите»). Включается для пресета Production и
// переменной ARCH_MODEL_RUNS.

import (
	"context"
	"log/slog"
	"os"
	"strconv"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/archmodel"
)

type consensusRunsKey struct{}

// WithModelConsensus — число прогонов модели архитектуры для запросов ctx.
func WithModelConsensus(ctx context.Context, runs int) context.Context {
	return context.WithValue(ctx, consensusRunsKey{}, runs)
}

// modelConsensusRuns — прогонов модели: из ctx, иначе ARCH_MODEL_RUNS, иначе 1.
func modelConsensusRuns(ctx context.Context) int {
	n, _ := ctx.Value(consensusRunsKey{}).(int)
	if v, err := strconv.Atoi(os.Getenv("ARCH_MODEL_RUNS")); err == nil && v > n {
		n = v
	}
	if n < 1 {
		return 1
	}
	if n > 5 {
		return 5
	}
	return n
}

// Консенсус прогонов вынесен в internal/archmodel (ADR-068, B1 MR-14);
// здесь — обёртка для совместимости.

func consensusModel(models []*ArchModel) (*ArchModel, []string) {
	return archmodel.ConsensusModel(models)
}

// generateArchModelConsensus — модель по PRD с консенсусом прогонов.
// stories — истории WBS проекта (модель видит их уже при анализе).
func generateArchModelConsensus(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, requirements, registry string, stories []WBSStory, providerName ...string) (*ArchModel, error) {
	runs := modelConsensusRuns(ctx)
	var models []*ArchModel
	var lastErr error
	for i := 0; i < runs; i++ {
		rctx := ctx
		if i > 0 {
			rctx = WithFreshGeneration(ctx) // независимый прогон, не из кэша
		}
		m, err := generateArchModel(rctx, queue, router, requirements, registry, stories, providerName...)
		if err != nil {
			lastErr = err
			continue
		}
		models = append(models, m)
	}
	if len(models) == 0 {
		return nil, lastErr
	}
	m, unstable := consensusModel(models)
	attachPlatform(m, requirements)
	if len(unstable) > 0 {
		slog.Info("arch model consensus: unstable elements dropped", "runs", len(models), "count", len(unstable), "job", ai.SessionIDFromContext(ctx))
	}
	return m, nil
}

// withProjectConsensus — число прогонов модели по пресету проекта
// (Production — 3), если вызывающий его ещё не задал: перегенерация «с нуля»
// строит модель так же, как анализ.
func (s *JobProcessorSet) withProjectConsensus(ctx context.Context, projectID string) context.Context {
	if _, set := ctx.Value(consensusRunsKey{}).(int); set || s.Pool == nil || projectID == "" {
		return ctx
	}
	var preset string
	// осознанно игнорируем: пресет — необязательная настройка; при ошибке
	// чтения preset останется пустым и консенсус не включится.
	// осознанно игнорируем: ошибка не влияет на результат операции.
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(result->>'preset', '') FROM saved_projects WHERE id=$1`, projectID).Scan(&preset)
	if preset == "prod" {
		return WithModelConsensus(ctx, 3)
	}
	return ctx
}
