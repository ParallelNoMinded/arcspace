package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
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

const maxSummaryTokens = 20000

// summarizeRequirements сжимает длинные требования в краткое резюме для архитектора.
func summarizeRequirements(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, req string, providerName ...string) (string, error) {
	prompt := `Сожми следующие требования до ключевой информации для архитектора.

ВАЖНО: Сохрани ВСЕ перечисленные ниже элементы полностью — не вырезай, не обобщай, не объединяй:
- Название сервиса/продукта и его бизнес-домен (например «внутренний сервис ARBYTE для инженеров»)
- Все эпики (feature-group / крупные функциональные блоки) — каждый эпик должен быть явно назван
- Все user stories — каждая стори должна быть явно названа и сохранена
- Все фазы проекта
- Все роли пользователей (Person / actor) с их целями
- Все внешние системы и интеграции
- Все технические ограничения и нефункциональные требования
- Все бизнес-цели и метрики успеха

Удали только: общие фразы, повторения, длинные обоснования, воду.

Формат сжатия: структурированный текст на русском языке, не более 20000 токенов.
Сначала кратко (1 абзац) — в чём суть проекта, домен, название сервиса.
Затем — все эпики, стори, фазы, роли, интеграции, ограничения списком (каждый элемент явно).

Требования:
` + req

	resp, err := callAIPurpose(ctx, queue, router, prompt, 16000, "summarize", providerName...)
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

// validateWBSStructure чистит распарсенный WBS: переназначает стори с неизвестным
// epicId на первый эпик, выбрасывает эпики без сторей, логирует аномалии ссылок.
// Используется и для извлечения из PRD, и для фолбэк-синтеза структуры ИИ.
func validateWBSStructure(phases []WBSPhase, epics []WBSEpic, stories []WBSStory) ([]WBSPhase, []WBSEpic, []WBSStory) {
	epicIDs := make(map[string]bool, len(epics))
	for _, e := range epics {
		epicIDs[e.ID] = true
	}
	phaseIDs := make(map[string]bool, len(phases))
	for _, p := range phases {
		phaseIDs[p.ID] = true
	}

	cleanStories := make([]WBSStory, 0, len(stories))
	for _, s := range stories {
		if epicIDs[s.EpicID] {
			cleanStories = append(cleanStories, s)
			continue
		}
		if len(epics) > 0 {
			slog.Warn("WBS validation: story references unknown epic, reassigning", "storyID", s.ID, "epicID", s.EpicID, "targetEpic", epics[0].ID)
			s.EpicID = epics[0].ID
			cleanStories = append(cleanStories, s)
		} else {
			slog.Warn("WBS validation: story dropped (no epics available)", "storyID", s.ID, "epicID", s.EpicID)
		}
	}
	stories = cleanStories

	storiesByEpic := make(map[string]int)
	for _, s := range stories {
		storiesByEpic[s.EpicID]++
	}
	cleanEpics := make([]WBSEpic, 0, len(epics))
	for _, e := range epics {
		if storiesByEpic[e.ID] > 0 {
			cleanEpics = append(cleanEpics, e)
			continue
		}
		slog.Warn("WBS validation: epic without stories removed", "epicID", e.ID, "name", e.Name)
	}
	epics = cleanEpics
	for _, e := range epics {
		if !phaseIDs[e.PhaseID] {
			slog.Warn("WBS validation: epic references unknown phase", "epicID", e.ID, "phaseID", e.PhaseID)
		}
		if storiesByEpic[e.ID] < 3 {
			slog.Warn("WBS validation: epic has fewer than 3 stories", "epicID", e.ID, "name", e.Name, "count", storiesByEpic[e.ID])
		}
	}
	return phases, epics, stories
}

func runPipeline(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, req string, pr *phaseResult, eventSink func(string, interface{}) bool, providerName ...string) {
	if eventSink == nil {
		eventSink = func(string, interface{}) bool { return true }
	}

	// Summarization pre-step for long requirements
	reqTokens := CountTokens(req)
	if reqTokens > maxSummaryTokens {
		pr.appendThought("Сжатие требований (превышен лимит контекста)...")
		eventSink("thought", map[string]interface{}{
			"text":          "Сжатие требований до ключевой информации...",
			"progress":      0,
			"activeThought": len(pr.result.Thoughts) - 1,
		})
		summary, err := summarizeRequirements(ctx, queue, router, req, providerName...)
		if err != nil {
			slog.Warn("summarization failed, using original requirements", "error", err)
		} else if summary == "" {
			slog.Warn("summarization returned empty result, using original requirements")
		} else {
			summaryTokens := CountTokens(summary)
			slog.Info("requirements summarized", "original_tokens", reqTokens, "summary_tokens", summaryTokens)
			req = summary
		}
	}

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()

		c1Prompt := BuildPrompt(PTC1Context, req, "")
		c1Resp, err := callAIWithChunkingPurpose(ctx, queue, router, c1Prompt, "diagram.c1", providerName...)
		if err != nil || c1Resp == nil {
			slog.Warn("C1 generation failed", "error", err)
			pr.appendThought(phaseErrMsg("C1: System Context", err))
			return
		}

		d := parseC4Response(ctx, c1Resp.Content)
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
		// C2 получает обрезанные требования + summary C1
		condensedReqs := req
		const maxC2ReqChars = 5000
		if len([]rune(req)) > maxC2ReqChars {
			condensedReqs = string([]rune(req)[:maxC2ReqChars]) + "\n\n[--- ОСТАЛЬНЫЕ ТРЕБОВАНИЯ СОКРАЩЕНЫ ---]"
		}
		c2Prompt := BuildPrompt(PTC2Containers, condensedReqs, contextForC2)
		c2Resp, err := callAIWithChunkingPurpose(ctx, queue, router, c2Prompt, "diagram.c2", providerName...)
		if err != nil || c2Resp == nil {
			slog.Warn("C2 generation failed", "error", err)
			pr.appendThought(phaseErrMsg("C2: Containers", err))
			return
		}
parsed := parseC4Response(ctx, c2Resp.Content)

		if parsed == nil {
			slog.Warn("C2 parse failed", "raw_preview", truncate(c2Resp.Content, 200))
			return
		}

		pr.mu.Lock()
		pr.result.C2Containers = parsed
		pr.result.PumlCode = parsed.PumlCode
		pr.result.AnalysisSummary = parsed.Summary
		pr.mu.Unlock()
		pr.appendThought("Сгенерирован C2: Containers")

		eventSink("c2", parsed)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()

		wbsExtractPrompt := BuildPrompt(PTWbsExtract, req, "")
		wbsResp, err := callAIWithChunkingPurpose(ctx, queue, router, wbsExtractPrompt, "wbs.extract", providerName...)
		if err != nil || wbsResp == nil {
			slog.Warn("WBS extraction from PRD failed", "error", err)
			pr.appendThought(phaseErrMsg("WBS: извлечение структуры из PRD", err))
			return
		}

		phases := parseArrayResponse[WBSPhase](wbsResp.Content, "phases")
		epics := parseArrayResponse[WBSEpic](wbsResp.Content, "epics")
		stories := parseArrayResponse[WBSStory](wbsResp.Content, "stories")
		phases, epics, stories = validateWBSStructure(phases, epics, stories)

		if len(phases) == 0 && len(epics) == 0 && len(stories) == 0 {
			// В PRD нет готовых эпиков/стори — синтезируем структуру вторым вызовом ИИ
			// (фолбэк применяется только при этом условии).
			slog.Warn("WBS extraction returned empty arrays, synthesizing structure via AI")
			pr.appendThought("WBS: готовая структура в PRD не найдена — генерирую эпики и стори через ИИ...")
			synResp, synErr := callAIWithChunkingPurpose(ctx, queue, router, BuildPrompt(PTWbsSynthesize, req, ""), "wbs.synthesize", providerName...)
			if synErr != nil || synResp == nil {
				slog.Warn("WBS synthesis failed", "error", synErr)
				pr.appendThought(phaseErrMsg("WBS: синтез структуры", synErr))
				return
			}
			phases = parseArrayResponse[WBSPhase](synResp.Content, "phases")
			epics = parseArrayResponse[WBSEpic](synResp.Content, "epics")
			stories = parseArrayResponse[WBSStory](synResp.Content, "stories")
			phases, epics, stories = validateWBSStructure(phases, epics, stories)
			if len(phases) == 0 && len(epics) == 0 && len(stories) == 0 {
				slog.Warn("WBS synthesis returned empty arrays")
				pr.appendThought("WBS: структуру извлечь или сгенерировать не удалось")
				return
			}
			pr.mu.Lock()
			pr.result.WBSPhases = phases
			pr.result.WBSEpics = epics
			pr.result.WBSStories = stories
			pr.mu.Unlock()
			pr.appendThought(fmt.Sprintf("Структура сгенерирована ИИ: %d фаз, %d эпиков, %d историй", len(phases), len(epics), len(stories)))
		} else {
			pr.mu.Lock()
			pr.result.WBSPhases = phases
			pr.result.WBSEpics = epics
			pr.result.WBSStories = stories
			pr.mu.Unlock()
			pr.appendThought(fmt.Sprintf("Из PRD извлечено: %d фаз, %d эпиков, %d историй", len(phases), len(epics), len(stories)))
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
		otherResp, err := callAIWithChunkingPurpose(ctx, queue, router, otherPrompt, "analyze.other", providerName...)
		if err != nil || otherResp == nil {
			slog.Warn("Other generation failed", "error", err)
			pr.appendThought(phaseErrMsg("Слайды и артефакты", err))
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

// phaseErrMsg формирует читаемую мысль об ошибке фазы с реальной причиной.
func phaseErrMsg(phase string, err error) string {
	msg := "⚠ " + phase + ": ошибка генерации"
	if err == nil {
		return msg
	}
	txt := strings.TrimSpace(truncate(err.Error(), 160))
	if txt != "" {
		msg += " — " + txt
	}
	return msg
}


