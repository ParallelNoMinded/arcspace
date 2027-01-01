package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/artifacts"
	"arcspace/backend/internal/db"
	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/mldelivery"
	"arcspace/backend/internal/passport"
	"arcspace/backend/internal/vault"

	"github.com/jackc/pgx/v5/pgxpool"

	plantumlLib "arcspace/backend/internal/plantuml"
)

// JobProcessorSet — набор процессоров AI-операций для menеджера очереди.
type JobProcessorSet struct {
	Router *ai.Router
	Queue  *ai.RequestQueue
	DB     *db.Client
	Pool   *pgxpool.Pool
	Vault  *vault.Vault
	// Jobs — менеджер очереди для цепочек job (Production: analyze → diagram_all).
	// Задаётся после создания менеджера: процессоры передаются в его конструктор.
	Jobs *jobs.Manager
	// MLDeliveryLLM подменяет модель для ML Delivery (тесты); по умолчанию — роутер ArcSpace.
	MLDeliveryLLM func(ctx context.Context, author, provider, model string) mldelivery.LLM
}

// jobRouter возвращает роутер с персональными ключами автора job (если в vault
// есть его ключи) — иначе исходный глобальный роутер. Персональные ключи
// действуют только на этот job и не меняют глобальный стор.
func (s *JobProcessorSet) jobRouter(ctx context.Context, author string) *ai.Router {
	if s.Vault == nil || strings.TrimSpace(author) == "" {
		return s.Router
	}
	userKeys := s.Vault.HydrateUser(ctx, author)
	if len(userKeys) == 0 {
		return s.Router
	}
	cloned, ok := s.Router.CloneWithUserKeys(userKeys)
	if !ok {
		return s.Router
	}
	slog.Info("job uses personal vault keys", "author", author, "providers", len(userKeys))
	return cloned
}

// jobRouterWithModel — как jobRouter, плюс подмена модели у провайдера
// (плашка-пресет запуска анализа, ADR-046). Действует только на этот job.
func (s *JobProcessorSet) jobRouterWithModel(ctx context.Context, author, provider, model string) *ai.Router {
	if model != "" {
		var userKeys map[string]string
		if s.Vault != nil && strings.TrimSpace(author) != "" {
			userKeys = s.Vault.HydrateUser(ctx, author)
		}
		// Общая (shared) модель другого пользователя: своего ключа к провайдеру
		// нет — запрос идёт с общим ключом этой модели, а не с глобальным.
		if s.Vault != nil && userKeys[strings.ToLower(provider)] == "" {
			if _, k, _ := s.Vault.ResolveShared(ctx, provider, model); k != "" {
				if userKeys == nil {
					userKeys = map[string]string{}
				}
				userKeys[strings.ToLower(provider)] = k
			}
		}
		if cloned, ok := s.Router.CloneWithKeysAndModel(userKeys, provider, model); ok {
			slog.Info("job uses preset model override", "author", author, "provider", provider, "model", model)
			return cloned
		}
	}
	return s.jobRouter(ctx, author)
}

// Processors возвращает map процессоров для jobs.Manager.
func (s *JobProcessorSet) Processors() map[jobs.JobType]jobs.Processor {
	return map[jobs.JobType]jobs.Processor{
		// Генерации артефактов пишут прогон в историю (generation_runs, ADR-042).
		jobs.JobAnalyze:         s.withGenerationRun(jobs.JobAnalyze, s.analyzeProcessor),
		jobs.JobReanalyze:       s.withGenerationRun(jobs.JobReanalyze, s.reanalyzeProcessor),
		jobs.JobDiagram:         s.withGenerationRun(jobs.JobDiagram, s.diagramProcessor),
		jobs.JobDiagramAll:      s.withGenerationRun(jobs.JobDiagramAll, s.diagramAllProcessor),
		jobs.JobWBSTasks:        s.withGenerationRun(jobs.JobWBSTasks, s.wbsProcessor),
		jobs.JobWBSHermes:       s.wbsHermesProcessor,
		jobs.JobHermesCalibrate: s.hermesCalibrateProcessor,
		jobs.JobPassport:        s.passportProcessor,
		jobs.JobMLDelivery:      s.mlDeliveryProcessor,
	}
}

// analyzeProcessor — фоновый анализ: pipeline + post-processing + авто-сейв.
func (s *JobProcessorSet) analyzeProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	// Session id для шлюзов типа opencode.ai/zen (стабилен на job).
	ctx = ai.WithSessionID(ctx, job.ID)
	var req EnqueueAnalysisReq
	if err := json.Unmarshal(job.Payload, &req); err != nil {
		return nil, "", fmt.Errorf("invalid analyze payload: %w", err)
	}
	if req.Fresh {
		ctx = WithFreshGeneration(ctx) // «Сгенерировать с нуля» (ADR-042)
	}
	req.Requirements = strings.TrimSpace(req.Requirements)
	if req.Requirements == "" {
		return nil, "", fmt.Errorf("requirements required")
	}

	ctx, cancel := context.WithTimeout(ctx, AnalyzeTimeout)
	defer cancel()

	result := AnalysisResponse{
		Thoughts:           []string{},
		PresentationSlides: []Slide{},
		Risks:              []RiskItem{},
		UnrecognizedTech:   []string{},
		RecipeSteps:        []string{},
	}
	result.RequirementsDigest = findDigestByHash(ctx, s.Pool, req.Requirements)
	switch req.Preset {
	case "rnd", "mvp", "prod":
		result.Preset = req.Preset
	}
	req.Production = req.Production || req.Preset == "prod"
	pr := newPhaseResult(&result)
	pr.production = req.Production
	if req.Production {
		ctx = WithModelConsensus(ctx, 3) // модель архитектуры — большинством из 3 прогонов
	}
	// Новая версия PRD базового проекта — патч его архитектуры и WBS (ADR-043).
	// «С нуля» (fresh) — без опоры на базовый проект.
	var baseline *prdBaseline
	if !req.Fresh {
		baseline = findPrdBaseline(ctx, s.Pool, req)
	}
	// Паспорт проекта-основы: его решения обязательны и для новой версии PRD.
	var basePassport *passport.Passport
	if b := baseline; b != nil && s.Pool != nil {
		if p, _, err := loadPassport(ctx, s.Pool, b.ProjectID); err == nil && p != nil {
			basePassport, pr.constraints = p, p.Constraints()
		}
	}
	if b := baseline; b != nil {
		pr.baseline, pr.diff = b, diffRequirements(b.PRD, req.Requirements)
		result.PrdPatch = &PrdPatch{BaseProjectID: b.ProjectID, Added: capList(pr.diff.Added, 100),
			Removed: capList(pr.diff.Removed, 100), Unchanged: pr.diff.empty(),
			AddedCount: len(pr.diff.Added), RemovedCount: len(pr.diff.Removed)}
		pr.appendThought(fmt.Sprintf("Новая версия PRD проекта-основы: добавлено строк %d, удалено %d — архитектура и WBS обновляются от неё",
			len(pr.diff.Added), len(pr.diff.Removed)))
	}

	sink := func(event string, data interface{}) bool {
		emit(event, data)
		return true
	}

	router := s.jobRouterWithModel(ctx, job.Author, req.Provider, req.Model)
	runPipeline(ctx, s.Queue, router, req.Requirements, pr, sink, req.Provider)
	if m := result.ArchModel; m != nil {
		p := jobProvenance(ctx, router, req.Provider, "analysis", job.Author)
		stampModelProvenance(withProvenance(ctx, p), m, map[string]*C4Diagram{
			"c1": result.C1Context, "c2": result.C2Containers, "deploy": result.Deploy, "er": result.ER})
	}
	if b := pr.baseline; b != nil {
		// Задачи неизменённых историй — из базового проекта (до постобработки:
		// иначе она сгенерировала бы все задачи заново).
		result.WBSTasks, result.PrdPatch.KeptStories = carryTasks(b.Stories, b.Tasks, result.WBSStories)
		result.PrdPatch.KeptTasks = len(result.WBSTasks)
		if pr.diff.empty() && b.Model != nil { // модель — копия базы, её Sequence и API актуальны
			result.Sequence, result.API = b.Sequence, b.API
		}
	}
	runPostProcessing(ctx, s.DB, s.Queue, router, pr, req.Provider)
	if pr.baseline != nil && len(result.WBSTasks) > 0 {
		result.WBSTasks = completeCarriedTasks(ctx, s.Queue, router, result.WBSStories, result.WBSTasks,
			newNormIndex(loadNormCatalogForGeneration(ctx, result.MatchedTasks)))
	}
	result.PrdSource = &PrdSource{FileName: strings.TrimSpace(req.PrdFileName), UploadedAt: time.Now().UTC()}
	if src := req.PrdSource; src != nil && src.System == "sirin" && src.DocumentID != "" {
		sirin := *src
		sirin.FileName, sirin.UploadedAt = "", time.Now().UTC()
		result.PrdSource = &sirin
	}

	resultJSON, err := json.Marshal(result)
	if err != nil {
		return nil, "", fmt.Errorf("encode analyze result: %w", err)
	}

	// Авто-сейв в saved_projects: воркер сохраняет результат за клиента.
	projectName := job.ProjectName
	if projectName == "" {
		projectName = req.ProjectName
	}
	projectID := ""
	if s.Pool != nil {
		if pid, saveErr := autoSaveProject(ctx, s.Pool, job.Author, req.ArchitectName, projectName, req.Requirements, resultJSON); saveErr == nil {
			projectID = pid
			slog.Info("analyze job auto-saved", "job", job.ID, "project", pid)
			if basePassport != nil {
				// Решения архитектора переходят в новую версию проекта; факты
				// обновятся с Carry при следующем построении паспорта по новому PRD.
				if err := savePassport(ctx, s.Pool, pid, basePassport); err != nil {
					slog.Warn("carry base passport failed", "project", pid, "error", err)
				}
			}
			if baseline != nil {
				if err := carryMLDelivery(ctx, s.Pool, baseline.ProjectID, pid); err != nil {
					slog.Warn("carry ml delivery failed", "project", pid, "error", err)
				}
			}
		} else {
			slog.Warn("auto-save failed", "job", job.ID, "error", saveErr)
		}
	}
	if req.Production && projectID != "" {
		s.enqueueProductionDiagrams(ctx, job, req, projectID, &result, emit)
	}
	return resultJSON, projectID, nil
}

// enqueueProductionDiagrams — плашка «Для Production»: остальные схемы проекта
// генерируются отдельной job diagram_all по production-промпту (у analyze свой
// дедлайн, все схемы в него не укладываются). Клиент получает событие
// "production" с id job и ждёт её, схемы job сама сохраняет в проект.
func (s *JobProcessorSet) enqueueProductionDiagrams(ctx context.Context, job *jobs.Job, req EnqueueAnalysisReq, projectID string, result *AnalysisResponse, emit func(string, interface{})) {
	if s.Jobs == nil {
		return
	}
	have := map[string]bool{
		"c1": result.C1Context != nil, "c2": result.C2Containers != nil, "c3": result.C3 != nil,
		"deploy": result.Deploy != nil, "sequence": result.Sequence != nil, "er": result.ER != nil, "api": result.API != nil,
	}
	var types []string
	for _, t := range diagramOrder {
		if !have[t] {
			types = append(types, t)
		}
	}
	if len(types) == 0 {
		return
	}
	payload, err := json.Marshal(DiagramAllReq{Requirements: req.Requirements, ProjectID: projectID, Types: types,
		Provider: req.Provider, Model: req.Model, Production: true, Fresh: req.Fresh})
	if err != nil {
		return
	}
	pj, err := s.Jobs.Enqueue(ctx, jobs.JobDiagramAll, job.Author, req.ProjectName, payload)
	if err != nil {
		slog.Warn("production diagrams enqueue failed", "job", job.ID, "project", projectID, "error", err)
		return
	}
	slog.Info("production diagrams enqueued", "job", job.ID, "diagramJob", pj.ID, "types", types)
	emit("production", map[string]any{"jobId": pj.ID, "types": types})
}

// reanalyzeProcessor — перегенерация архитектуры по маппингам технологий.
func (s *JobProcessorSet) reanalyzeProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	// Session id для шлюзов типа opencode.ai/zen (стабилен на job).
	ctx = ai.WithSessionID(ctx, job.ID)
	var req EnqueueAnalysisReq
	if err := json.Unmarshal(job.Payload, &req); err != nil {
		return nil, "", err
	}
	if req.Fresh {
		ctx = WithFreshGeneration(ctx) // «Сгенерировать с нуля» (ADR-042)
	}
	req.Requirements = strings.TrimSpace(req.Requirements)
	if req.Requirements == "" {
		return nil, "", fmt.Errorf("requirements required")
	}

	router := s.jobRouterWithModel(ctx, job.Author, req.Provider, req.Model)
	action := "feedback"
	if len(req.TechMappings) > 0 {
		action = "tech-mapping"
	}
	ctx = withProvenance(ctx, jobProvenance(ctx, router, req.Provider, action, job.Author))
	// Перегенерация C1/C2 подчиняется паспорту так же, как остальные схемы.
	req.Requirements = withPassportConstraints(ctx, s.Pool, req.ProjectID, req.Requirements)

	feedback := buildFeedbackBlock(req.TechMappings)

	ctx, cancel := context.WithTimeout(ctx, ReAnalyzeTimeout)
	defer cancel()

	// Проект с моделью архитектуры: фидбек и маппинги технологий правят модель,
	// все её схемы перерисовываются (ADR-041).
	modelFeedbackText := modelFeedback(req.Requirements)
	if len(req.TechMappings) > 0 {
		modelFeedbackText = strings.TrimSpace(modelFeedbackText + "\n" + strings.TrimSpace(feedback))
	}
	// Схемы C1/C2 рисует модель архитектуры; модели нет — она строится.
	_, tabs, err := s.projectModelTabs(ctx, router, req.ProjectID, req.Requirements, modelFeedbackText, modelNeeds{})
	if err != nil {
		return nil, "", err
	}
	parsed := &AnalysisResponse{Thoughts: []string{"Re-analysis complete: модель архитектуры обновлена"},
		C1Context: tabs["c1"], C2Containers: tabs["c2"], C3: tabs["c3"], Deploy: tabs["deploy"], ER: tabs["er"]}
	parsed.PumlCode, parsed.AnalysisSummary = tabs["c2"].PumlCode, tabs["c2"].Summary
	if s.DB != nil {
		enrichWithMatchedTasks(ctx, s.DB.Pool, parsed)
		parsed.PumlCode = injectNormativeAnnotations(parsed.PumlCode, parsed.MatchedTasks)
	}
	resultJSON, err := json.Marshal(parsed)
	if err != nil {
		return nil, "", err
	}
	// Схемы и модель уже сохранены (под ревизией модели) — дописываем остальное.
	rest, _ := json.Marshal(map[string]any{
		"thoughts": parsed.Thoughts, "matchedTasks": parsed.MatchedTasks,
		"pumlCode": parsed.PumlCode, "analysisSummary": parsed.AnalysisSummary,
	})
	projectID := ""
	if pid, saveErr := updateProjectResult(ctx, s.Pool, req.ProjectID, req.ProjectName, rest); saveErr == nil {
		projectID = pid
	} else {
		slog.Warn("reanalyze (model) save failed", "job", job.ID, "error", saveErr)
	}
	return resultJSON, projectID, nil
}

// diagramProcessor — генерация отдельной C4-диаграммы.
func (s *JobProcessorSet) diagramProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	// Session id для шлюзов типа opencode.ai/zen (стабилен на job).
	ctx = ai.WithSessionID(ctx, job.ID)
	var req EnqueueAnalysisReq
	if err := json.Unmarshal(job.Payload, &req); err != nil {
		return nil, "", err
	}
	if req.Fresh {
		ctx = WithFreshGeneration(ctx) // «Сгенерировать с нуля» (ADR-042)
	}
	req.Requirements = strings.TrimSpace(req.Requirements)

	validTypes := map[string]PromptType{
		"c1": PTC1Context, "c2": PTC2Containers, "c3": PTC3Components,
		"deploy": PTDeploy, "sequence": PTSequence, "er": PTER, "api": PTAPIMap,
	}
	pt, ok := validTypes[req.Type]
	if !ok {
		return nil, "", fmt.Errorf("invalid diagram type: %s", req.Type)
	}

	emit("start", map[string]string{"status": "running", "diagram": req.Type})
	if req.Requirements == "" {
		return nil, "", fmt.Errorf("requirements required")
	}

	// Модель из окна выбора при генерации/перегенерации схемы (пусто — как раньше).
	router := s.jobRouterWithModel(ctx, job.Author, req.Provider, req.Model)
	rawRequirements := req.Requirements
	ctx = withProvenance(ctx, jobProvenance(ctx, router, req.Provider, regenAction(req, modelFeedback(rawRequirements)), job.Author))
	// Длинный PRD — сжатый, как у C1/C2 при анализе (diagram_requirements.go).
	// Сжатие идёт до C4Timeout: у него свой бюджет.
	if !(req.Mode == "repair" && req.Type == "api") {
		req.Requirements = s.diagramRequirements(ctx, router, req.ProjectID, req.Requirements)
	}
	req.Requirements = withPassportConstraints(ctx, s.Pool, req.ProjectID, req.Requirements)

	// Реестр архитектуры из уже сохранённых схем проекта вместо кода C1 с фронта.
	if req.Mode != "repair" {
		if in, stories, ok := s.projectArtifacts(ctx, req.ProjectID); ok {
			if reg := diagramContextFor(req.Type, in, stories); reg != "" {
				req.Context = reg
			}
		}
	}

	ctx, cancel := context.WithTimeout(ctx, C4Timeout)
	defer cancel()

	// Схема из модели архитектуры (ADR-041): без LLM-кода PlantUML; фидбек
	// правит модель, и сохраняются все её схемы. Модели нет — она строится.
	if isModelTab(req.Type) && req.Mode != "repair" {
		_, tabs, err := s.projectModelTabs(withProposals(ctx), router, req.ProjectID, req.Requirements, modelFeedback(rawRequirements), req.modelNeeds())
		var proposed *errModelProposed
		if errors.As(err, &proposed) {
			resultJSON, err := json.Marshal(s.proposedTab(ctx, req.ProjectID, req.Type, proposed.P))
			return resultJSON, "", err
		}
		if err != nil {
			return nil, "", err
		}
		if tabs[req.Type] == nil {
			return nil, "", modelTabMissing(req.Type)
		}
		resultJSON, err := json.Marshal(tabs[req.Type])
		return resultJSON, "", err
	}

	// Починка схемы, нарисованной из модели: LLM её не правит — исправленный
	// код втянулся бы в модель как «ручная правка» и дал бы дрейф.
	if isModelTab(req.Type) && req.Mode == "repair" {
		if d, handled, err := s.repairModelTab(ctx, req); handled {
			if err != nil {
				return nil, "", err
			}
			resultJSON, err := json.Marshal(d)
			return resultJSON, "", err
		}
	}

	// Перегенерация уже построенной LLM-схемы — новый ответ модели, а не тот же
	// из кэша (иначе «Сгенерировать» без фидбека ничего не меняет).
	if req.Mode != "repair" && s.tabGenerated(ctx, req.ProjectID, req.Type) {
		ctx = WithFreshGeneration(ctx)
	}

	purpose := "diagram." + req.Type
	var promptText string
	if req.Mode == "repair" {
		if req.Type == "api" {
			// Спека чинится своим промптом (YAML + ошибки валидации), не PlantUML-ремонтом.
			promptText = buildRepairSpecPrompt(req.CurrentSpec, req.ValidationErrors, "")
		} else {
			promptText = buildRepairPrompt(req.Type, req.Requirements, req.CurrentCode, req.RenderError)
		}
		purpose = "diagram." + req.Type + ".repair"
	} else {
		promptText = BuildPrompt(pt, req.Requirements, req.Context)
	}
	resp, err := callDiagramAI(ctx, s.Queue, router, pt, promptText, purpose)
	if err != nil {
		slog.Warn("diagram generation failed, retrying", "type", req.Type, "error", err)
		time.Sleep(500 * time.Millisecond)
		resp, err = callDiagramAI(ctx, s.Queue, router, pt, promptText, purpose)
	}
	if err != nil {
		return nil, "", fmt.Errorf("diagram generation failed: %w", err)
	}

	d := parseC4Response(ctx, resp.Content)
	if d == nil {
		// Один retry: модели иногда ломают JSON-обёртку ответа.
		if resp2, err2 := callDiagramAI(WithFreshGeneration(ctx), s.Queue, router, pt, promptText, purpose); err2 == nil { // повтор в обход кэша
			d = parseC4Response(ctx, resp2.Content)
		}
	}
	if d == nil {
		return nil, "", fmt.Errorf("failed to parse AI response: %s", truncate(resp.Content, 200))
	}

	// Серверный гейт repair: отремонтированный код обязан рендериться.
	// До 2 кругов уточнения; не сошлось — ошибка вместо битого результата.
	if req.Mode == "repair" && req.Type != "api" && d.PumlCode != "" {
		if repaired, ok := gateRepairRender(ctx, s, router, pt, req, d); ok {
			d = repaired
		} else {
			return nil, "", fmt.Errorf("repair failed validation: result does not render")
		}
	}
	if req.Mode == "repair" && req.Type == "api" && d.OpenAPISpec != "" {
		if !looksLikeOpenAPIYAML(d.OpenAPISpec) {
			return nil, "", fmt.Errorf("repair failed validation: result is not OpenAPI YAML")
		}
	}
	if req.Mode != "repair" {
		d = s.gateGeneratedTab(ctx, router, req.ProjectID, req.Type, req.Requirements, withoutFeedback(rawRequirements), d)
	}
	s.stampBasis(ctx, req.ProjectID, req.Type, d, req.Mode == "repair")

	// Сохраняем в проект на сервере: генерация идёт минутами, и браузер
	// пользователя к её концу может быть уже на другой странице.
	s.saveDiagramToProject(ctx, req.ProjectID, req.Type, d)

	resultJSON, err := json.Marshal(d)
	if err != nil {
		return nil, "", err
	}
	return resultJSON, "", nil
}

// projectArtifacts — сохранённые схемы, спека и истории WBS проекта
// (для реестра архитектуры в промптах). ok=false — проекта нет.
func (s *JobProcessorSet) projectArtifacts(ctx context.Context, projectID string) (CheckInput, []WBSStory, bool) {
	if projectID == "" || s.Pool == nil {
		return CheckInput{}, nil, false
	}
	var resultJSON []byte
	if err := s.Pool.QueryRow(ctx,
		`SELECT COALESCE(result, '{}'::jsonb) FROM saved_projects WHERE id=$1`, projectID).Scan(&resultJSON); err != nil {
		return CheckInput{}, nil, false
	}
	in := consistencyInputFromResult(resultJSON)
	var stories []WBSStory
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(in.WBS.Stories, &stories)
	return in, stories, true
}

// tabGenerated — у проекта уже сохранена схема вкладки.
func (s *JobProcessorSet) tabGenerated(ctx context.Context, projectID, tab string) bool {
	in, _, ok := s.projectArtifacts(ctx, projectID)
	if !ok {
		return false
	}
	if tab == "api" {
		return strings.TrimSpace(in.Spec) != ""
	}
	return strings.TrimSpace(in.Diagrams[tab]) != ""
}

// callDiagramAI — вызов модели для диаграммы. OpenAPI-спека объёмная: для API
// увеличенный лимит ответа и JSON-режим (как в DiagramHandler); провайдер без
// поддержки response_format получает повтор без него.
func callDiagramAI(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, pt PromptType, promptText, purpose string) (*ai.CompletionResponse, error) {
	if pt != PTAPIMap {
		return callAIWithChunkingPurpose(ctx, queue, router, promptText, purpose)
	}
	resp, err := callAIWithChunkingPurposeWithResponseFormat(ctx, queue, router, promptText, purpose,
		MaxAPIMapTokens, &ai.ResponseFormat{Type: ai.ResponseFormatJSONObject})
	if err == nil || ctx.Err() != nil {
		return resp, err
	}
	slog.Warn("api diagram: json mode failed, retrying without response_format", "error", err)
	return callAIWithChunkingPurposeWithResponseFormat(ctx, queue, router, promptText, purpose, MaxAPIMapTokens, nil)
}

// gateRepairRender проверяет результат repair до ответа: код обязан
// рендериться движком и сохранять сущности исходника (потеря >30% имён —
// признак «переписал заново», отклоняем). До 2 кругов уточнения с моделью;
// не сошлось — (nil, false), вызывающий вернёт ошибку вместо битого результата.
func gateRepairRender(ctx context.Context, s *JobProcessorSet, router *ai.Router, pt PromptType, req EnqueueAnalysisReq, d *C4Diagram) (*C4Diagram, bool) {
	before := pumlEntityNames(req.CurrentCode)
	cur := d
	for round := 0; round < 2; round++ {
		if strings.TrimSpace(cur.PumlCode) == "" {
			return nil, false
		}
		if _, err := plantumlLib.Render(ctx, cur.PumlCode); err == nil {
			if entityLossRatio(before, pumlEntityNames(cur.PumlCode)) <= 0.30 {
				return cur, true
			}
			slog.Warn("repair rejected: entities rewritten, refining", "type", req.Type, "round", round)
		} else {
			slog.Warn("repair rejected: still not rendering, refining", "type", req.Type, "round", round, "error", err)
		}
		if round == 1 {
			break
		}
		refinePrompt := buildRepairPrompt(
			req.Type, req.Requirements, cur.PumlCode,
			"Предыдущая попытка починки НЕ прошла проверку. Рендер падает, либо потеряны сущности исходника. Верни ПОЛНЫЙ исправленный код, минимально меняя текущую версию.",
		)
		resp, err := callAIWithChunkingPurpose(ctx, s.Queue, router, refinePrompt, "diagram."+req.Type+".repair")
		if err != nil {
			return nil, false
		}
		next := parseC4Response(ctx, resp.Content)
		if next == nil || strings.TrimSpace(next.PumlCode) == "" {
			return nil, false
		}
		cur = next
	}
	return nil, false
}

// DiagramAllReq — payload для batch-генерации всех 7 диаграмм.
type DiagramAllReq struct {
	Requirements string   `json:"requirements"`
	Context      string   `json:"context,omitempty"`
	ProjectID    string   `json:"projectId,omitempty"`
	Types        []string `json:"types,omitempty"` // Если пусто — генерируются все 7
	Fresh        bool     `json:"fresh,omitempty"` // в обход кэша генерации (ADR-042)
	// Provider/Model — модель плашки запуска анализа (ADR-046).
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	// Production — схемы по production-промпту (productionDiagramDirective).
	Production bool `json:"production,omitempty"`
}

// diagramAllProcessor — batch-генерация всех 7 архитектурных диаграмм.
// Генерирует диаграммы последовательно (не параллельно) для избежания
// превышения rate limit. Результат сохраняется одним UPDATE в saved_projects.
func (s *JobProcessorSet) diagramAllProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	// Session id для шлюзов типа opencode.ai/zen (стабилен на job).
	ctx = ai.WithSessionID(ctx, job.ID)
	var req DiagramAllReq
	if err := json.Unmarshal(job.Payload, &req); err != nil {
		return nil, "", err
	}
	if req.Fresh {
		ctx = WithFreshGeneration(ctx) // «Сгенерировать с нуля» (ADR-042)
	}
	req.Requirements = strings.TrimSpace(req.Requirements)
	if req.Requirements == "" {
		return nil, "", fmt.Errorf("requirements required")
	}

	// Определяем типы диаграмм для генерации
	// Порядок — цепочкой (diagramOrder): каждая схема получает реестр готовых.
	diagramTypes := orderDiagramTypes(req.Types)
	if len(diagramTypes) == 0 {
		diagramTypes = append([]string{}, diagramOrder...)
	}

	validTypes := map[string]PromptType{
		"c1":       PTC1Context,
		"c2":       PTC2Containers,
		"c3":       PTC3Components,
		"deploy":   PTDeploy,
		"sequence": PTSequence,
		"er":       PTER,
		"api":      PTAPIMap,
	}

	router := s.jobRouterWithModel(ctx, job.Author, req.Provider, req.Model)
	ctx = withProvenance(ctx, jobProvenance(ctx, router, req.Provider, "batch", job.Author))
	if req.Production {
		ctx = WithModelConsensus(ctx, 3)
	}
	rawRequirements := req.Requirements
	req.Requirements = s.diagramRequirements(ctx, router, req.ProjectID, req.Requirements)
	req.Requirements = withPassportConstraints(ctx, s.Pool, req.ProjectID, req.Requirements)

	// Результаты всех диаграмм
	results := make(map[string]interface{})
	total := len(diagramTypes)
	arch, stories, _ := s.projectArtifacts(ctx, req.ProjectID)
	if arch.Diagrams == nil {
		arch.Diagrams = map[string]string{}
	}
	fromModel := s.batchModelTabs(ctx, router, req, arch, rawRequirements, diagramTypes, results)
	// Отпечатки входов после модели: основание API и Sequence пакета.
	stored, _ := loadStoredArtifacts(ctx, s.Pool, req.ProjectID)
	fp := stored.fingerprints()

	for i, diagType := range diagramTypes {
		pt, ok := validTypes[diagType]
		if !ok {
			slog.Warn("invalid diagram type skipped", "type", diagType)
			continue
		}

		emit("progress", map[string]interface{}{
			"current": i + 1,
			"total":   total,
			"type":    diagType,
			"status":  "generating",
		})

		if d := fromModel[diagType]; d != nil {
			results["_"+diagType] = d
			arch.Diagrams[diagType] = d.PumlCode
			continue
		}
		// Схемы модели LLM не рисует: нет модели или данных для вкладки — ошибка.
		if isModelTab(diagType) {
			if msg, ok := results["archModelError"].(string); ok && msg != "" {
				results["_"+diagType+"_error"] = msg
			} else {
				results["_"+diagType+"_error"] = modelTabMissing(diagType).Error()
			}
			continue
		}

		ctx2, cancel := context.WithTimeout(ctx, C4Timeout)

		purpose := "diagram." + diagType
		diagCtx := diagramContextFor(diagType, arch, stories)
		if diagCtx == "" {
			diagCtx = req.Context
		}
		promptText := BuildPrompt(pt, req.Requirements, diagCtx)
		if req.Production {
			promptText += productionDiagramDirective(diagType)
			purpose += ".prod"
		}
		resp, err := callDiagramAI(ctx2, s.Queue, router, pt, promptText, purpose)
		if err != nil {
			slog.Warn("diagram generation failed, retrying", "type", diagType, "error", err)
			time.Sleep(500 * time.Millisecond)
			resp, err = callDiagramAI(ctx2, s.Queue, router, pt, promptText, purpose)
		}
		if err != nil {
			cancel()
			slog.Warn("diagram generation failed, skipping", "type", diagType, "error", err)
			results["_"+diagType+"_error"] = err.Error()
			continue
		}

		d := parseC4Response(ctx2, resp.Content)
		cancel()

		if d == nil {
			// Retry once
			ctx3, cancel3 := context.WithTimeout(ctx, C4Timeout)
			if resp2, err2 := callDiagramAI(WithFreshGeneration(ctx3), s.Queue, router, pt, promptText, purpose); err2 == nil { // повтор в обход кэша
				d = parseC4Response(ctx3, resp2.Content)
			}
			cancel3()
		}

		if d != nil {
			if diagType == artifacts.API || diagType == artifacts.Sequence {
				d.Basis = artifacts.BasisFor(diagType, fp)
			}
			results["_"+diagType] = d
			if diagType == "api" {
				arch.Spec = d.OpenAPISpec
				fp[artifacts.API] = artifacts.Hash(d.OpenAPISpec)
			} else {
				arch.Diagrams[diagType] = d.PumlCode
			}
		} else {
			results["_"+diagType+"_error"] = fmt.Sprintf("parse failed: %s", truncate(resp.Content, 200))
		}
	}

	// Consistency-гейт batch: один круг точечных починок по находкам,
	// затем финальный отчёт в историю (если есть projectId).
	s.consistencyAutofix(ctx, router, req, results)

	resultJSON, err := json.Marshal(results)
	if err != nil {
		return nil, "", err
	}

	// Авто-сейв в saved_projects если указан projectId
	projectID := req.ProjectID
	if projectID == "" {
		projectID = job.ProjectName
	}
	if projectID != "" && s.Pool != nil {
		// Схемы из модели уже сохранены вместе с моделью (под её ревизией);
		// повторная запись снимка из начала пакета затёрла бы параллельную правку.
		toSave := make(map[string]interface{}, len(results))
		for k, v := range results {
			if fromModel[strings.TrimPrefix(k, "_")] == nil {
				toSave[k] = v
			}
		}
		if err := updateProjectDiagrams(ctx, s.Pool, projectID, toSave); err != nil {
			slog.Warn("auto-save diagrams failed", "project", projectID, "error", err)
		} else {
			slog.Info("diagram_all job saved", "project", projectID, "diagrams", len(results))
			snapshotProjectGraph(ctx, s.Pool, projectID, job.Author, "diagrams")
		}
		// Финальный отчёт консистентности — в историю дрейфа проекта.
		finalIn := checkInputFromResults(results)
		finalIn.PRD, finalIn.Norms = req.Requirements, qualityNorms(ctx)
		finalRep := CheckConsistency(finalIn)
		if err := saveConsistencyReport(ctx, s.Pool, projectID, finalRep); err != nil {
			slog.Warn("consistency history save failed", "project", projectID, "error", err)
		} else {
			slog.Info("consistency report saved", "project", projectID,
				"score", finalRep.Score, "verdict", finalRep.Verdict)
		}
	}

	emit("done", map[string]interface{}{"diagrams": len(results)})
	return resultJSON, projectID, nil
}

// consistencyFeedback группирует замечания по вкладкам и собирает одну
// правку общей модели для генерации как в проекте, так и без проекта.
func consistencyFeedback(results map[string]any, rep ConsistencyReport) (tabs []string, msgsByTab map[string][]string, modelTabsHit, modelMsgs []string) {
	msgsByTab = map[string][]string{}
	for _, f := range rep.Findings {
		tab := findingTab(f.Location)
		if tab == "" {
			continue
		}
		if len(msgsByTab[tab]) == 0 {
			tabs = append(tabs, tab)
		}
		msgsByTab[tab] = append(msgsByTab[tab], f.Message)
	}
	// Схемы из модели не чинятся LLM поштучно (правка разошлась бы с моделью):
	// их находки — один адресный фидбек к модели, все её схемы перерисовываются.
	for _, tab := range tabs {
		if d, ok := results["_"+tab].(*C4Diagram); ok && d != nil && d.Source == diagramSourceModel {
			modelTabsHit = append(modelTabsHit, tab)
			for _, msg := range msgsByTab[tab] {
				modelMsgs = append(modelMsgs, strings.ToUpper(tab)+": "+msg)
			}
		}
	}
	return
}

func modelRepairPrompt(modelMsgs []string) string {
	return "Исправь расхождения, найденные проверкой консистентности схем (остальное не меняй):\n- " + strings.Join(modelMsgs, "\n- ")
}

// consistencyAutofix — bounded auto-fix после batch-генерации: один круг
// repair по вкладкам с находками (максимум один вызов модели на вкладку,
// без циклов). Возвращает число применённых починок.
func (s *JobProcessorSet) consistencyAutofix(ctx context.Context, router *ai.Router, req DiagramAllReq, results map[string]interface{}) int {
	tabs, msgsByTab, modelTabsHit, modelMsgs := consistencyFeedback(results, CheckConsistency(checkInputFromResults(results)))
	fixed := 0
	if len(modelMsgs) > 0 && req.ProjectID != "" {
		feedback := modelRepairPrompt(modelMsgs)
		var types []string
		for tab := range results {
			if t := strings.TrimPrefix(tab, "_"); isModelTab(t) {
				types = append(types, t)
			}
		}
		if _, mtabs, err := s.projectModelTabs(ctx, router, req.ProjectID, req.Requirements, feedback, needsFor(types...)); err == nil {
			for t, d := range mtabs {
				if _, had := results["_"+t]; had && d != nil {
					results["_"+t] = d
				}
			}
			fixed += len(modelTabsHit)
			slog.Info("consistency: model repaired by findings", "tabs", modelTabsHit, "findings", len(modelMsgs))
		} else {
			slog.Warn("consistency: model repair failed", "error", err)
		}
	}
	for _, tab := range tabs {
		if d, ok := results["_"+tab].(*C4Diagram); ok && d != nil && d.Source == diagramSourceModel {
			continue
		}
		cur, isSpec := currentTabContent(results, tab)
		if cur == "" {
			continue
		}
		if d := s.repairTab(ctx, router, req.Requirements, tab, cur, isSpec, msgsByTab[tab], "autofix"); d != nil {
			if prev, ok := results["_"+tab].(*C4Diagram); ok && prev != nil {
				d.Basis = prev.Basis // починка не меняет входов
			}
			results["_"+tab] = d
			fixed++
		}
	}
	if fixed > 0 {
		slog.Info("consistency autofix applied", "fixed", fixed)
	}
	return fixed
}

// repairTab — один вызов модели на починку вкладки по находкам проверки.
// nil — починка не прошла проверки (не рендерится, переписаны сущности, не YAML).
func (s *JobProcessorSet) repairTab(ctx context.Context, router *ai.Router, requirements, tab, cur string, isSpec bool, msgs []string, kind string) *C4Diagram {
	violation := "Проверка консистентности нашла нарушения:\n- " + strings.Join(msgs, "\n- ")
	var prompt string
	if isSpec {
		prompt = buildRepairSpecPrompt(cur, violation, "")
	} else {
		prompt = buildRepairPrompt(tab, requirements, cur, violation)
	}
	resp, err := callAIWithChunkingPurpose(ctx, s.Queue, router, prompt, "diagram."+tab+"."+kind)
	if err != nil {
		slog.Warn("consistency repair call failed", "tab", tab, "error", err)
		return nil
	}
	d := parseC4Response(ctx, resp.Content)
	if d == nil {
		return nil
	}
	if isSpec {
		if !looksLikeOpenAPIYAML(d.OpenAPISpec) {
			return nil
		}
		return d
	}
	if strings.TrimSpace(d.PumlCode) == "" {
		return nil
	}
	if _, err := plantumlLib.Render(ctx, d.PumlCode); err != nil {
		slog.Warn("consistency repair rejected: not rendering", "tab", tab)
		return nil
	}
	if entityLossRatio(pumlEntityNames(cur), pumlEntityNames(d.PumlCode)) > 0.30 {
		slog.Warn("consistency repair rejected: entities rewritten", "tab", tab)
		return nil
	}
	return d
}

// gateGeneratedTab — гейт схемы, сгенерированной по клику: проверка против
// уже сохранённых артефактов проекта и PRD; находки по этой вкладке — одна
// адресная починка. Не починилось — остаётся исходная схема (находки видны
// в отчёте консистентности).
func (s *JobProcessorSet) gateGeneratedTab(ctx context.Context, router *ai.Router, projectID, tab, requirements, prd string, d *C4Diagram) *C4Diagram {
	in, _, ok := s.projectArtifacts(ctx, projectID)
	if !ok {
		return d
	}
	if in.Diagrams == nil {
		in.Diagrams = map[string]string{}
	}
	cur, isSpec := d.PumlCode, tab == "api"
	if isSpec {
		in.Spec, cur = d.OpenAPISpec, d.OpenAPISpec
	} else {
		in.Diagrams[tab] = d.PumlCode
	}
	in.PRD = prd
	var msgs []string
	for _, f := range CheckConsistency(in).Findings {
		if findingTab(f.Location) == tab {
			msgs = append(msgs, f.Message+" ("+f.Location+")")
		}
	}
	if len(msgs) == 0 || strings.TrimSpace(cur) == "" {
		return d
	}
	slog.Info("generated tab failed consistency gate, repairing", "tab", tab, "findings", len(msgs))
	if fixed := s.repairTab(ctx, router, requirements, tab, cur, isSpec, msgs, "gate"); fixed != nil {
		return fixed
	}
	return d
}

// checkInputFromResults собирает CheckInput из result-карты batch-процессора.
func checkInputFromResults(results map[string]interface{}) CheckInput {
	var in CheckInput
	in.Diagrams = map[string]string{}
	for tab, v := range results {
		name := strings.TrimPrefix(tab, "_")
		switch d := v.(type) {
		case *C4Diagram:
			if d == nil {
				continue
			}
			if d.PumlCode != "" {
				in.Diagrams[name] = d.PumlCode
			}
			if d.OpenAPISpec != "" {
				in.Spec = d.OpenAPISpec
			}
		case C4Diagram:
			if d.PumlCode != "" {
				in.Diagrams[name] = d.PumlCode
			}
			if d.OpenAPISpec != "" {
				in.Spec = d.OpenAPISpec
			}
		}
	}
	return in
}

// findingTab извлекает вкладку из Location находки ("c3: ...", "erd: ...",
// "openapi ...", "wbs ..."). WBS и прочее без вкладки дают "".
func findingTab(loc string) string {
	head := strings.ToLower(strings.TrimSpace(loc))
	if i := strings.Index(head, ":"); i > 0 {
		head = strings.TrimSpace(head[:i])
	} else {
		return ""
	}
	switch head {
	case "c1", "c2", "c3", "deploy", "sequence", "er":
		return head
	case "api", "openapi", "openapi vs erd":
		return "api"
	}
	return ""
}

// currentTabContent возвращает текущий контент вкладки из результатов:
// (код/спека, isSpec).
func currentTabContent(results map[string]interface{}, tab string) (string, bool) {
	v, ok := results["_"+tab]
	if !ok {
		return "", false
	}
	switch d := v.(type) {
	case *C4Diagram:
		if d == nil {
			return "", false
		}
		if tab == "api" {
			return d.OpenAPISpec, true
		}
		return d.PumlCode, false
	case C4Diagram:
		if tab == "api" {
			return d.OpenAPISpec, true
		}
		return d.PumlCode, false
	}
	return "", false
}

// updateProjectDiagrams сохраняет сгенерированные диаграммы в saved_projects.
// Использует UPDATE с мержем, чтобы не затирать другие данные.
func updateProjectDiagrams(ctx context.Context, pool *pgxpool.Pool, projectID string, diagrams map[string]interface{}) error {
	var existingResultJSON []byte
	if err := pool.QueryRow(ctx,
		`SELECT result FROM saved_projects WHERE id=$1`, projectID).Scan(&existingResultJSON); err != nil {
		return fmt.Errorf("fetch project: %w", err)
	}

	// Merge с существующим результатом
	existing := make(map[string]interface{})
	if len(existingResultJSON) > 0 && string(existingResultJSON) != "null" {
		if err := json.Unmarshal(existingResultJSON, &existing); err != nil {
			return fmt.Errorf("parse existing: %w", err)
		}
	}

	// Добавляем новые диаграммы
	for k, v := range diagrams {
		existing[k] = v
	}

	merged, err := json.Marshal(existing)
	if err != nil {
		return fmt.Errorf("merge: %w", err)
	}

	_, err = pool.Exec(ctx,
		`UPDATE saved_projects SET result=$1, updated_at=NOW() WHERE id=$2`,
		string(merged), projectID)
	return err
}

// wbsProcessor — генерация задач WBS из stories проекта.
func (s *JobProcessorSet) wbsProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	// Session id для шлюзов типа opencode.ai/zen (стабилен на job).
	ctx = ai.WithSessionID(ctx, job.ID)
	var payload struct {
		ProjectID string `json:"projectId"`
		Track     string `json:"track"`
		Fresh     bool   `json:"fresh"`
		// Scope — точечная перегенерация выбранных эпиков, историй и задач (пусто — все).
		Scope TaskScope `json:"scope"`
		// Provider/Model — модель из окна выбора при генерации задач WBS.
		Provider string `json:"provider"`
		Model    string `json:"model"`
	}
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return nil, "", err
	}
	if payload.Fresh {
		ctx = WithFreshGeneration(ctx)
	}
	if payload.ProjectID == "" {
		return nil, "", fmt.Errorf("projectId required")
	}

	// GenerateTasks обновляет saved_projects сам и возвращает payload.
	router := s.jobRouterWithModel(ctx, job.Author, payload.Provider, payload.Model)
	resultJSON, err := generateTasksCore(ctx, s.Pool, payload.ProjectID, s.Queue, router, payload.Track, payload.Scope)
	if err != nil {
		return nil, "", err
	}
	return resultJSON, payload.ProjectID, nil
}

// autoSaveProject создаёт проект в saved_projects и возвращает его id.
func autoSaveProject(ctx context.Context, pool *pgxpool.Pool, author, architect, projectName, requirements string, result []byte) (string, error) {
	author = strings.TrimSpace(author)
	architect = strings.TrimSpace(architect)
	projectName = strings.TrimSpace(projectName)
	requirements = strings.TrimSpace(requirements)
	if requirements == "" {
		return "", fmt.Errorf("requirements required")
	}
	var id string
	err := pool.QueryRow(ctx,
		`INSERT INTO saved_projects (author, architect, title, requirements, result) VALUES ($1, $2, $3, $4, $5)
		 RETURNING id`, author, architect, projectName, requirements, string(result)).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, nil
}

// updateProjectResult обновляет существующий проект результатом job.
// Существующий title сохраняется, если переданный пуст. Результат мержится с
// текущим содержимым saved_projects.result (top-level merge), поэтому повторная
// генерация не затирает уже сохранённые WBS / дополнительные диаграммы (_c3.._api).
// updateProjectResult сохраняет результат перегенерации в проект: верхнеуровневое
// слияние result атомарно (jsonb ||, без чтения-записи). Требования и автор
// проекта не трогаются: в задачу перегенерации приходит не исходный PRD, а
// промпт с фидбеком и ошибками схемы — раньше он затирал загруженный PRD.
func updateProjectResult(ctx context.Context, pool *pgxpool.Pool, projectID, title string, result []byte) (string, error) {
	tag, err := pool.Exec(ctx,
		`UPDATE saved_projects SET title=COALESCE(NULLIF($1, ''), title), result=COALESCE(result, '{}'::jsonb) || $2::jsonb, updated_at=NOW() WHERE id=$3`,
		title, string(result), projectID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", fmt.Errorf("project %s not found", projectID)
	}
	return projectID, nil
}

// buildFeedbackBlock собирает блок обратной связи по маппингам технологий.
func buildFeedbackBlock(techMappings []TechMappingItem) string {
	var normContext, riskContext string
	for _, m := range techMappings {
		if m.Action == "norm" && m.NewNorm != nil {
			normContext += "- " + m.Tech + " -> новый норматив: " + m.NewNorm.Title + " (" + m.NewNorm.Category + ")\n"
		} else if m.Action == "client_risk" {
			riskContext += "- " + m.Tech + " -> риск клиента\n"
		}
	}
	block := "\n\nДополнительные инструкции по маппингу технологий:\n\n"
	if normContext != "" {
		block += "Новые нормативы (добавлены в каталог):\n" + normContext + "\n"
	}
	if riskContext != "" {
		block += "Эти технологии переведены в риски клиента (добавь на диаграмму компонент с тегом technology: \"RISK\"):\n" + riskContext + "\n"
	}
	block += "Учти эти маппинги при перегенерации архитектуры."
	return block
}

var _ = time.Second
