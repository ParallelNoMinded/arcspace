package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"

	"arcspace/backend/internal/ai"
)

type phaseResult struct {
	mu     sync.Mutex
	result *AnalysisResponse
}

func newPhaseResult(r *AnalysisResponse) *phaseResult {
	return &phaseResult{result: r}
}

func (p *phaseResult) appendThought(msg string) {
	p.mu.Lock()
	p.result.Thoughts = append(p.result.Thoughts, msg)
	p.mu.Unlock()
}

type pipelineEvent struct {
	Event string
	Data  interface{}
}

func runPipeline(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, req string, pr *phaseResult, eventSink func(string, interface{}) bool) {
	if eventSink == nil {
		eventSink = func(string, interface{}) bool { return true }
	}

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()

		c1Prompt := BuildPrompt(PTC1Context, req, "")
		c1Resp, err := callAIWithChunking(ctx, queue, router, c1Prompt)
		if err != nil || c1Resp == nil {
			slog.Warn("C1 generation failed", "error", err)
			pr.appendThought("C1: ошибка генерации")
			return
		}

		d := parseC4Response(c1Resp.Content)
		if d == nil {
			slog.Warn("C1 parse failed", "raw_preview", truncate(c1Resp.Content, 200))
			return
		}

		pr.mu.Lock()
		pr.result.C1Context = d
		pr.result.PumlCode = d.PumlCode
		pr.result.AnalysisSummary = d.Summary
		pr.mu.Unlock()
		pr.appendThought("Сгенерирован C1: System Context")

		if !eventSink("c1", d) {
			return
		}

		contextForC2 := "C1 System Context summary: " + d.Summary
		if d.Summary == "" {
			contextForC2 = ""
		}
		// C2 получает только summary C1 как контекст, без полного PRD
		c2Prompt := BuildPrompt(PTC2Containers, "", contextForC2)
		c2Resp, err := callAIWithChunking(ctx, queue, router, c2Prompt)
		if err != nil || c2Resp == nil {
			slog.Warn("C2 generation failed", "error", err)
			pr.appendThought("C2: ошибка генерации")
			return
		}

		d2 := parseC4Response(c2Resp.Content)
		if d2 == nil {
			slog.Warn("C2 parse failed", "raw_preview", truncate(c2Resp.Content, 200))
			return
		}

		pr.mu.Lock()
		pr.result.C2Containers = d2
		pr.result.PumlCode = d2.PumlCode
		pr.result.AnalysisSummary = d2.Summary
		pr.mu.Unlock()
		pr.appendThought("Сгенерирован C2: Containers")

		eventSink("c2", d2)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()

		wbsExtractPrompt := BuildPrompt(PTWbsExtract, req, "")
		wbsResp, err := callAIWithChunking(ctx, queue, router, wbsExtractPrompt)
		if err != nil || wbsResp == nil {
			slog.Warn("WBS extraction from PRD failed", "error", err)
			pr.appendThought("WBS: ошибка извлечения структуры из PRD")
			return
		}

		phases := parseArrayResponse[WBSPhase](wbsResp.Content, "phases")
		epics := parseArrayResponse[WBSEpic](wbsResp.Content, "epics")
		stories := parseArrayResponse[WBSStory](wbsResp.Content, "stories")

		// Validate WBS structure integrity
		epicIDs := make(map[string]bool, len(epics))
		for _, e := range epics {
			epicIDs[e.ID] = true
		}
		phaseIDs := make(map[string]bool, len(phases))
		for _, p := range phases {
			phaseIDs[p.ID] = true
		}
		for _, s := range stories {
			if !epicIDs[s.EpicID] {
				slog.Warn("WBS validation: story references unknown epic", "storyID", s.ID, "epicID", s.EpicID)
			}
		}
		for _, e := range epics {
			if !phaseIDs[e.PhaseID] {
				slog.Warn("WBS validation: epic references unknown phase", "epicID", e.ID, "phaseID", e.PhaseID)
			}
		}
		storiesByEpic := make(map[string]int)
		for _, s := range stories {
			storiesByEpic[s.EpicID]++
		}
		for _, e := range epics {
			if storiesByEpic[e.ID] < 2 {
				slog.Warn("WBS validation: epic has fewer than 2 stories", "epicID", e.ID, "name", e.Name, "count", storiesByEpic[e.ID])
			}
		}
		if len(phases) > 0 || len(epics) > 0 || len(stories) > 0 {
			pr.mu.Lock()
			pr.result.WBSPhases = phases
			pr.result.WBSEpics = epics
			pr.result.WBSStories = stories
			pr.mu.Unlock()
			pr.appendThought(fmt.Sprintf("Из PRD извлечено: %d фаз, %d эпиков, %d историй", len(phases), len(epics), len(stories)))
		} else {
			slog.Warn("WBS extraction returned empty arrays")
			pr.appendThought("WBS: структура не обнаружена в PRD")
		}

		eventSink("wbsextract", map[string]any{
			"phases":  phases,
			"epics":   epics,
			"stories": stories,
		})
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()

		otherPrompt := BuildPrompt(PTOther, req, "")
		otherResp, err := callAIWithChunking(ctx, queue, router, otherPrompt)
		if err != nil || otherResp == nil {
			slog.Warn("Other generation failed", "error", err)
			return
		}

		pr.appendThought("Подготовлены слайды и артефакты")

		presentationSlides := parseArrayResponse[Slide](otherResp.Content, "presentationSlides")
		risks := parseArrayResponse[RiskItem](otherResp.Content, "risks")
		unrecTech := parseArrayResponse[string](otherResp.Content, "unrecognizedTech")
		recipeSteps := parseArrayResponse[string](otherResp.Content, "recipeSteps")
		bdd := ""
		cleaned := cleanAIJSON(otherResp.Content)
		var parsedMap map[string]json.RawMessage
		if err := json.Unmarshal([]byte(cleaned), &parsedMap); err == nil {
			if bddRaw, ok := parsedMap["bddScenario"]; ok {
				json.Unmarshal(bddRaw, &bdd)
			}
		}

		pr.mu.Lock()
		if len(presentationSlides) > 0 {
			pr.result.PresentationSlides = presentationSlides
		}
		if len(risks) > 0 {
			pr.result.Risks = risks
		}
		if len(unrecTech) > 0 {
			pr.result.UnrecognizedTech = unrecTech
		}
		if len(recipeSteps) > 0 {
			pr.result.RecipeSteps = recipeSteps
		}
		if bdd != "" {
			pr.result.BDDScenario = bdd
		}
		pr.mu.Unlock()

		eventSink("other", map[string]interface{}{
			"presentationSlides": presentationSlides,
			"risks":              risks,
			"unrecognizedTech":   unrecTech,
			"recipeSteps":        recipeSteps,
			"bddScenario":        bdd,
		})
	}()

	wg.Wait()
}


