package api

import (
	"context"
	"log/slog"
	"time"

	"arcspace/backend/internal/ai"
)

// DiagramBatch содержит только запрошенные вкладки одной ревизии модели.
type DiagramBatch struct {
	Tabs    map[string]*C4Diagram
	Errors  map[string]string
	Quality ConsistencyReport
}

// firstModelDeadlineKey ограничивает только первую попытку одиночной модели.
// Проектный генератор и режим консенсуса используют собственные сроки.
type firstModelDeadlineKey struct{}

// GenerateDiagrams запускает модельную часть diagram_all без проекта и его БД.
// types уже проверены по archmodel.Tabs. Отсутствие вкладки означает,
// что модель не содержит необходимых данных (например, таблиц для ER).
func (s *JobProcessorSet) GenerateDiagrams(ctx context.Context, id, prd string, types []string, production bool) (*DiagramBatch, error) {
	ctx = ai.WithSessionID(ctx, id)
	if production {
		ctx = WithModelConsensus(ctx, 3)
	}
	feedback := modelFeedback(prd)
	requirements := s.standaloneRequirements(ctx, prd)
	if deadline, ok := ctx.Deadline(); ok && modelConsensusRuns(ctx) == 1 {
		// Резервируем последнюю треть для короткого повтора.
		ctx = context.WithValue(ctx, firstModelDeadlineKey{}, deadline.Add(-time.Until(deadline)/3))
	}
	need := needsFor(types...)
	need.stageErrors = make(map[string]string)
	model, tabs, err := s.projectModelTabs(ctx, s.Router, "", requirements, feedback, need)
	if err != nil {
		return nil, err
	}

	batch, msgs := checkBatch(prd, types, tabs, need.stageErrors)
	if len(msgs) == 0 {
		return batch, nil
	}
	// Каждая ревизия получает собственный набор схем, ошибок и замечаний.
	need.stageErrors = make(map[string]string)
	_, updated, _, repairErr := s.applyModelChanges(ctx, s.Router, model, requirements, modelRepairPrompt(msgs), need)
	if repairErr != nil {
		slog.Warn("diagram model repair failed", "job", id)
		return batch, nil
	}
	// Не теряем готовые схемы при сбое повторного достроения.
	// Смешивать вкладки разных ревизий нельзя.
	for tab := range need.stageErrors {
		if batch.Tabs[tab] != nil {
			return batch, nil
		}
	}
	repaired, _ := checkBatch(prd, types, updated, need.stageErrors)
	if len(repaired.Tabs) == 0 {
		return batch, nil
	}
	return repaired, nil
}

// При таймауте сжатия diagramRequirements возвращает исходные требования.
func (s *JobProcessorSet) standaloneRequirements(ctx context.Context, prd string) string {
	if deadline, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, min(90*time.Second, time.Until(deadline)/6))
		defer cancel()
	}
	return s.diagramRequirements(ctx, s.Router, "", prd)
}

func checkBatch(prd string, types []string, tabs map[string]*C4Diagram, failures map[string]string) (*DiagramBatch, []string) {
	batch := &DiagramBatch{Tabs: make(map[string]*C4Diagram), Errors: make(map[string]string)}
	results := make(map[string]any)
	for _, t := range types {
		if code := failures[t]; code != "" {
			batch.Errors[t] = code
		} else if d := tabs[t]; d != nil {
			batch.Tabs[t] = d
			results["_"+t] = d
		} else {
			batch.Errors[t] = "insufficient_data"
		}
	}
	// Сводка для LLM может потерять обязательные ограничения исходного PRD.
	in := checkInputFromResults(results)
	in.PRD = prd
	batch.Quality = CheckConsistency(in)
	// Метрика Q учитывает артефакты проекта, недоступные автономному сервису.
	batch.Quality.Quality = nil
	_, _, _, msgs := consistencyFeedback(results, batch.Quality)
	return batch, msgs
}
