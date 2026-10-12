package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/db"
)

func runPostProcessing(ctx context.Context, dbConn *db.Client, queue *ai.RequestQueue, router *ai.Router, pr *phaseResult, providerName ...string) {
	result := pr.result

	if dbConn != nil && result.PumlCode != "" {
		enrichWithMatchedTasks(ctx, dbConn.Pool, result)
		result.PumlCode = injectNormativeAnnotations(result.PumlCode, result.MatchedTasks)
	}

	if result.WBSPhases == nil {
		result.WBSPhases = []WBSPhase{}
	}
	if result.WBSEpics == nil {
		result.WBSEpics = []WBSEpic{}
	}
	if result.WBSStories == nil {
		result.WBSStories = []WBSStory{}
	}
	if result.WBSTasks == nil {
		result.WBSTasks = []WBSTask{}
	}

	if len(result.WBSTasks) == 0 && len(result.WBSStories) > 0 && queue != nil && router != nil {
		provider := ""
		if len(providerName) > 0 {
			provider = providerName[0]
		}
		projectContext := taskProjectContext(result.AnalysisSummary, "")
		if pr.production {
			projectContext += productionTasksDirective
		}
		result.WBSTasks = generateTasksFromStories(ctx, queue, router, result.WBSStories, projectContext, provider)
		if len(result.WBSTasks) > 0 {
			slog.Info("generated tasks from AI in post-processing", "count", len(result.WBSTasks))
		}
	}
}

func generateTasksFromStories(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, stories []WBSStory, projectContext string, providerName ...string) []WBSTask {
	storiesJSON, _ := json.Marshal(stories)
	// Оценки задач опираются на каталог нормативов (wbs_estimates.go).
	idx := newNormIndex(loadNormCatalogForGeneration(ctx, nil))
	normsContext := buildNormsCatalogContext(idx)
	prompt := buildTasksPromptWithNorms(projectContext, string(storiesJSON), normsContext)

	resp, err := callAIWithChunkingPurpose(ctx, queue, router, prompt, "tasks", providerName...)
	if err != nil || resp == nil {
		slog.Warn("task generation from post-processing failed, using placeholders", "error", err)
		return applyNormEstimates(ensureTasksPerStory(ctx, queue, router, stories, nil, 2, idx), idx)
	}

	parsed := parseAITasks(resp.Content)
	if len(parsed) == 0 {
		slog.Warn("task generation returned empty, retrying with truncated stories", "resp_preview", truncate(resp.Content, 300))
		parsed = retryTasksWithTruncatedStories(ctx, queue, router, stories, projectContext, normsContext, providerName...)
	}
	if len(parsed) == 0 {
		slog.Warn("task generation failed, using placeholders")
		return applyNormEstimates(ensureTasksPerStory(ctx, queue, router, stories, nil, 2, idx), idx)
	}

	var tasks []WBSTask
	storyIDs := make(map[string]bool, len(stories))
	for _, s := range stories {
		storyIDs[s.ID] = true
	}
	nextID := 1
	for _, t := range parsed {
		storyID := t.StoryID
		if storyID == "" || !storyIDs[storyID] {
			continue
		}
		taskID := t.ID
		if taskID == "" {
			taskID = fmt.Sprintf("TSK-%04d", nextID)
			nextID++
		}
		dailyHours := t.DailyHours
		riskMul := t.RiskMultiplier
		if riskMul <= 0 {
			riskMul = 1
		}
		normID, normTitle := resolveNorm(t.NormID, idx.titles())
		tasks = append(tasks, WBSTask{
			ID:                 taskID,
			StoryID:            storyID,
			Name:               t.Name,
			Description:        t.Description,
			EstimatedHours:     t.EstimatedHours,
			RoleName:           t.RoleName,
			DailyHours:         &dailyHours,
			CustomRate:         t.CustomRate,
			RiskMultiplier:     &riskMul,
			AcceptanceCriteria: t.AcceptanceCriteria,
			Constraints:        t.Constraints,
			OrderIndex:         t.OrderIndex,
			NormID:             normID,
			NormTitle:          normTitle,
			NormScale:          float64(t.NormScale),
			EstimateRationale:  string(t.EstimateRationale),
			EstimateDetails:    t.estimateDetails(),
			ArchRefs:           []string(t.ArchRefs),
		})
	}
	if len(tasks) > 0 {
		tasks = ensureTasksPerStory(ctx, queue, router, stories, tasks, 2, idx)
	}
	return applyNormEstimates(tasks, idx)
}

// retryTasksWithTruncatedStories повторяет генерацию задач с усечёнными
// описаниями стори (≤100 символов): длинный контекст часто заставляет модель
// отвечать пояснениями вместо JSON.
func retryTasksWithTruncatedStories(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, stories []WBSStory, projectContext, normsContext string, providerName ...string) []AIGeneratedTask {
	truncated := make([]WBSStory, 0, len(stories))
	for _, s := range stories {
		runes := []rune(s.Description)
		if len(runes) > 100 {
			s.Description = string(runes[:100]) + "..."
		}
		truncated = append(truncated, s)
	}
	b, _ := json.Marshal(truncated)
	prompt := buildTasksPromptWithNorms(projectContext, string(b), normsContext)
	resp, err := callAIWithChunkingPurpose(ctx, queue, router, prompt, "tasks", providerName...)
	if err != nil || resp == nil {
		slog.Warn("task retry with truncated stories failed", "error", err)
		return nil
	}
	parsed := parseAITasks(resp.Content)
	if len(parsed) == 0 {
		slog.Warn("task retry with truncated stories still empty", "resp_preview", truncate(resp.Content, 300))
	}
	return parsed
}
