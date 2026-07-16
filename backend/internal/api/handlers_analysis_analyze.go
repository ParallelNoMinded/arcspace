package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	"arcspace/backend/internal/ai"
	dbLib "arcspace/backend/internal/db"
)

func AnalyzeHandler(router *ai.Router, queue *ai.RequestQueue, dbConn *dbLib.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req AnalyzeReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Requirements == "" {
			JSONError(w, "requirements required", http.StatusBadRequest)
			return
		}

		req.Requirements = strings.TrimSpace(req.Requirements)
		if len(req.Requirements) > 30000 {
			JSONError(w, "requirements too long (max 30000 bytes)", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), AnalyzeTimeout)
		defer cancel()

		plan := PlanTokens(BuildPrompt(PTC1Context, req.Requirements, ""))
		if plan.Chunks > 1 {
			slog.Warn("prompt too large, chunking required", "chunks", plan.Chunks)
		}

		result := AnalysisResponse{
			Thoughts:           []string{},
			PresentationSlides: []Slide{},
			Risks:              []RiskItem{},
			UnrecognizedTech:   []string{},
			RecipeSteps:        []string{},
		}

		var mu sync.Mutex
		var wg sync.WaitGroup

		appendThought := func(msg string) {
			mu.Lock()
			result.Thoughts = append(result.Thoughts, msg)
			mu.Unlock()
		}

		// Phase 1: C1, Epics, Other — независимые, выполняются параллельно
		wg.Add(3)

		go func() {
			defer wg.Done()
			c1Prompt := BuildPrompt(PTC1Context, req.Requirements, "")
			c1Resp, err := callAI(ctx, queue, router, c1Prompt, plan.MaxTokens)
			if err == nil && c1Resp != nil {
				appendThought("Сгенерирован C1: System Context")
				d := parseC4Response(c1Resp.Content)
				if d != nil {
					mu.Lock()
					result.C1Context = d
					result.D2Code = d.D2Code
					result.AnalysisSummary = d.Summary
					mu.Unlock()
				}
			} else {
				slog.Warn("C1 generation failed", "error", err)
				appendThought("C1: ошибка генерации")
			}
		}()

		go func() {
			defer wg.Done()
			epicsPrompt := BuildPrompt(PTEpics, req.Requirements, "")
			epicsResp, err := callAI(ctx, queue, router, epicsPrompt, DefaultMaxTokens)
			if err == nil && epicsResp != nil {
				appendThought("Выполнена декомпозиция на эпики")
				epics := parseArrayResponse[EpicItem](epicsResp.Content, "epics")
				if len(epics) > 0 {
					mu.Lock()
					result.Epics = epics
					mu.Unlock()
				}
			} else {
				slog.Warn("Epics generation failed", "error", err)
			}
		}()

		go func() {
			defer wg.Done()
			otherPrompt := BuildPrompt(PTOther, req.Requirements, "")
			otherResp, err := callAI(ctx, queue, router, otherPrompt, plan.MaxTokens)
			if err == nil && otherResp != nil {
				appendThought("Подготовлены слайды и артефакты")
				parsed, parseErr := ValidateAIResponse(otherResp.Content)
				if parseErr == nil {
					mu.Lock()
					result.PresentationSlides = parsed.PresentationSlides
					result.Risks = parsed.Risks
					result.UnrecognizedTech = parsed.UnrecognizedTech
					result.RecipeSteps = parsed.RecipeSteps
					result.BDDScenario = parsed.BDDScenario
					mu.Unlock()
				}
			} else {
				slog.Warn("Other generation failed", "error", err)
			}
		}()

		wg.Wait()

		// Phase 2: C2 (зависит от C1) и Stories (зависят от Epics) — параллельно
		wg.Add(2)

		go func() {
			defer wg.Done()
			c1Context := ""
			mu.Lock()
			if result.C1Context != nil {
				c1Context = result.C1Context.D2Code
			}
			mu.Unlock()

			c2Prompt := BuildPrompt(PTC2Containers, req.Requirements, c1Context)
			c2Resp, err := callAI(ctx, queue, router, c2Prompt, plan.MaxTokens)
			if err == nil && c2Resp != nil {
				appendThought("Сгенерирован C2: Containers")
				d := parseC4Response(c2Resp.Content)
				if d != nil {
					mu.Lock()
					result.C2Containers = d
					result.D2Code = d.D2Code
					result.AnalysisSummary = d.Summary
					mu.Unlock()
				}
			} else {
				slog.Warn("C2 generation failed", "error", err)
				appendThought("C2: ошибка генерации")
			}
		}()

		go func() {
			defer wg.Done()
			epicsContext := ""
			mu.Lock()
			if len(result.Epics) > 0 {
				b, _ := json.Marshal(result.Epics)
				epicsContext = string(b)
			}
			mu.Unlock()

			storiesPrompt := BuildPrompt(PTStories, req.Requirements, epicsContext)
			storiesResp, err := callAI(ctx, queue, router, storiesPrompt, DefaultMaxTokens)
			if err == nil && storiesResp != nil {
				appendThought("Сгенерированы user stories")
				stories := parseArrayResponse[StoryItem](storiesResp.Content, "stories")
				if len(stories) > 0 {
					mu.Lock()
					result.UserStories = stories
					mu.Unlock()
				}
			} else {
				slog.Warn("Stories generation failed", "error", err)
			}
		}()

		wg.Wait()

		// Phase 3: Tasks (WBS-декомпозиция на основе эпиков и стори)
		tasksCtx := ""
		mu.Lock()
		if len(result.UserStories) > 0 {
			b, _ := json.Marshal(result.UserStories)
			tasksCtx = string(b)
		} else if len(result.Epics) > 0 {
			b, _ := json.Marshal(result.Epics)
			tasksCtx = string(b)
		}
		mu.Unlock()

		if tasksCtx != "" {
			tasksPrompt := BuildPrompt(PTTasks, req.Requirements, tasksCtx)
			tasksResp, err := callAI(ctx, queue, router, tasksPrompt, DefaultMaxTokens)
			if err == nil && tasksResp != nil {
				appendThought("Выполнена WBS-декомпозиция на задачи")
				tasks := parseArrayResponse[TaskItem](tasksResp.Content, "tasks")
				if len(tasks) > 0 {
					mu.Lock()
					result.Tasks = tasks
					mu.Unlock()
				}
			} else {
				slog.Warn("Tasks generation failed", "error", err)
			}
		}

		// Post-processing: match technology tags against DB
		if dbConn != nil && result.D2Code != "" {
			enrichWithMatchedTasks(ctx, dbConn.Pool, &result)
		}

		// Fallback: если AI не сгенерировал D2, используем эталонную архитектуру
		if result.D2Code == "" && result.C1Context == nil && result.C2Containers == nil {
			def := DefaultAnalysis()
			result.D2Code = def.D2Code
			result.AnalysisSummary = def.AnalysisSummary
			result.Thoughts = append(result.Thoughts, "AI-модуль временно недоступен. Показана эталонная архитектура.")
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}
}
