package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"

	"arcspace/backend/internal/ai"
)

type phaseResult struct {
	mu     sync.Mutex
	result *AnalysisResponse
	// baseline — базовый проект прошлой версии PRD, diff — разница требований (ADR-043).
	baseline *prdBaseline
	diff     reqDiff
	// production — плашка «Для Production»: задачи WBS по production-директиве.
	production bool
	// constraints — паспорт проекта-основы (зафиксированные факты и решения)
	// для модели архитектуры новой версии PRD; пусто — паспорта нет.
	constraints string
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

// summaryThreshold — PRD длиннее порога сжимается пересказом модели перед
// схемами. По умолчанию выключено: пересказ теряет факты PRD (облако, среды,
// ограничения), и схемы дрейфуют от паспорта, который цитирует полный текст.
// PRD_SUMMARY_TOKENS > 0 включает сжатие — только для моделей с маленьким
// контекстом.
func summaryThreshold() int {
	if n, err := strconv.Atoi(os.Getenv("PRD_SUMMARY_TOKENS")); err == nil && n > 0 {
		return n
	}
	return math.MaxInt
}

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
	ensureWBSIDs(phases, epics, stories)
	epicIDs := make(map[string]bool, len(epics))
	for _, e := range epics {
		epicIDs[e.ID] = true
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
	// Эпик с несуществующей фазой не виден в дереве WBS — привязываем (по имени,
	// к первой фазе или к фазе по умолчанию).
	phases = attachEpicsToPhases(phases, epics)
	for _, e := range epics {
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

	// Исходный PRD до сжатия: WBS разбирается по полному тексту, как в Доле
	// (сжатый пересказ теряет фазы и исходные названия).
	originalReq := req

	// Summarization pre-step for long requirements
	// Сжатие того же PRD из прошлых проектов (вызывающий кладёт его в
	// result.RequirementsDigest): один PRD — один пересказ, иначе C1/C2
	// перегенерации строились бы по другому тексту.
	reqTokens := CountTokens(req)
	if text := digestFor(pr.result.RequirementsDigest, req); reqTokens > summaryThreshold() && text != "" {
		slog.Info("requirements digest reused", "original_tokens", reqTokens)
		req = text
	} else if reqTokens > summaryThreshold() {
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
			pr.mu.Lock()
			pr.result.RequirementsDigest = newRequirementsDigest(originalReq, summary)
			pr.mu.Unlock()
		}
	}

	// Модель архитектуры видит решения архитектора; WBS разбирает чистый PRD.
	if pr.constraints != "" {
		req = pr.constraints + "\n" + req
	}

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()

		// Модель архитектуры (ADR-041): C1/C2/Deploy/ER рисуются из неё кодом.
		// Новая версия PRD базового проекта — патч его модели (ADR-043).
		var m *ArchModel
		var err error
		if pr.baseline != nil && pr.baseline.Model != nil {
			if m, err = patchArchModel(ctx, queue, router, pr.baseline.Model, pr.diff, req); err != nil {
				slog.Warn("prd patch: arch model patch failed, generating", "error", err)
			}
		}
		if m == nil {
			m, err = generateArchModelConsensus(ctx, queue, router, req, "", providerName...)
		}
		if err == nil {
			attachPlatform(m, originalReq) // полный PRD: пересказ может потерять облако и среды
			tabs := renderAllModelTabs(m)
			pr.mu.Lock()
			pr.result.ArchModel = m
			pr.result.C1Context, pr.result.C2Containers = tabs["c1"], tabs["c2"]
			pr.result.Deploy, pr.result.ER = tabs["deploy"], tabs["er"]
			pr.result.PumlCode = tabs["c2"].PumlCode
			pr.result.AnalysisSummary = m.System.Description
			pr.mu.Unlock()
			pr.appendThought(fmt.Sprintf("Построена модель архитектуры: контейнеров %d, таблиц %d — схемы C1, C2, Deploy и ERD нарисованы из неё", len(m.Containers), len(m.Tables)))
			if eventSink("c1", tabs["c1"]) {
				eventSink("c2", tabs["c2"])
			}
			return
		} else {
			slog.Warn("arch model failed, LLM diagrams", "error", err)
			pr.mu.Lock()
			pr.result.ArchModelError = err.Error()
			pr.mu.Unlock()
			pr.appendThought(phaseErrMsg("Модель архитектуры", err) + " — схемы C1/C2 строятся напрямую")
		}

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
			pr.appendThought("C1: модель вернула неразборчивый ответ — C1 и C2 можно сгенерировать кликом по вкладке")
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

		// C2 получает те же требования, что C1 (длинные уже сжаты), и реестр
		// элементов C1: акторы, система, внешние системы с их id.
		contextForC2 := diagramContextFor("c2", CheckInput{Diagrams: map[string]string{"c1": d.PumlCode}}, nil)
		c2Prompt := BuildPrompt(PTC2Containers, req, contextForC2)
		c2Resp, err := callAIWithChunkingPurpose(ctx, queue, router, c2Prompt, "diagram.c2", providerName...)
		if err != nil || c2Resp == nil {
			slog.Warn("C2 generation failed", "error", err)
			pr.appendThought(phaseErrMsg("C2: Containers", err))
			return
		}
		parsed := parseC4Response(ctx, c2Resp.Content)
		if parsed == nil {
			// Один повтор в обход кэша: модели иногда ломают JSON-обёртку ответа.
			slog.Warn("C2 parse failed, retrying", "raw_preview", truncate(c2Resp.Content, 200))
			if resp2, err2 := callAIWithChunkingPurpose(WithFreshGeneration(ctx), queue, router, c2Prompt, "diagram.c2", providerName...); err2 == nil && resp2 != nil {
				parsed = parseC4Response(ctx, resp2.Content)
			}
		}
		if parsed == nil {
			pr.appendThought("C2: модель вернула неразборчивый ответ — сгенерируйте C2 кликом по вкладке")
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

		// WBS из PRD — как в Доле: один вызов, промпт Доли, вложенная схема
		// phases → epics → stories (см. wbs_prd_dolya.go).
		var phases []WBSPhase
		var epics []WBSEpic
		var stories []WBSStory
		var mode string
		var err error
		if b := pr.baseline; b != nil && len(b.Stories) > 0 {
			// Патч структуры базового проекта по разнице требований (ADR-043).
			provider := ""
			if len(providerName) > 0 {
				provider = providerName[0]
			}
			if phases, epics, stories, err = patchWBS(ctx, queue, router, b, pr.diff, originalReq, provider); err == nil {
				mode = "extracted"
			} else {
				slog.Warn("prd patch: WBS patch failed, analysing PRD", "error", err)
			}
		}
		if len(phases) == 0 {
			phases, epics, stories, mode, err = analyzePrdLikeDolya(ctx, queue, router, originalReq, providerName...)
		}
		if err != nil {
			slog.Warn("WBS PRD analysis failed", "error", err)
			pr.appendThought(phaseErrMsg("WBS: разбор PRD", err))
			return
		}
		if len(phases) == 0 {
			slog.Warn("WBS PRD analysis returned no phases")
			pr.appendThought("WBS: структуру извлечь или сгенерировать не удалось")
			return
		}
		pr.mu.Lock()
		pr.result.WBSPhases = phases
		pr.result.WBSEpics = epics
		pr.result.WBSStories = stories
		pr.mu.Unlock()
		if mode == "extracted" {
			pr.appendThought(fmt.Sprintf("Из PRD извлечено: %d фаз, %d эпиков, %d историй", len(phases), len(epics), len(stories)))
		} else {
			pr.appendThought(fmt.Sprintf("WBS: в PRD нет готовой структуры — сгенерировано: %d фаз, %d эпиков, %d историй", len(phases), len(epics), len(stories)))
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
