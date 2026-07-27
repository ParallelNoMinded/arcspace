package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/db"
)

func runPostProcessing(ctx context.Context, dbConn *db.Client, queue *ai.RequestQueue, router *ai.Router, pr *phaseResult) {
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
		result.WBSTasks = generateTasksFromStories(ctx, queue, router, result.WBSStories)
		if len(result.WBSTasks) > 0 {
			slog.Info("generated tasks from AI in post-processing", "count", len(result.WBSTasks))
		}
	}
}

func generateTasksFromStories(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, stories []WBSStory) []WBSTask {
	storiesJSON, _ := json.Marshal(stories)
	prompt := buildTasksPrompt("", string(storiesJSON))

	plan := PlanForPrompt("tasks")
	resp, err := callAI(ctx, queue, router, prompt, plan.MaxTokens)
	if err != nil || resp == nil {
		slog.Warn("task generation from post-processing failed", "error", err)
		return nil
	}

	parsed := parseArrayResponse[AIGeneratedTask](resp.Content, "tasks")
	if len(parsed) == 0 {
		slog.Warn("task generation returned empty", "resp_preview", truncate(resp.Content, 300))
		return nil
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
		})
	}
	return tasks
}
