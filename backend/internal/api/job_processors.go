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
	"arcspace/backend/internal/db"
	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/vault"

	"github.com/jackc/pgx/v5/pgxpool"
)

// JobProcessorSet — набор процессоров AI-операций для menеджера очереди.
type JobProcessorSet struct {
	Router *ai.Router
	Queue  *ai.RequestQueue
	DB     *db.Client
	Pool   *pgxpool.Pool
	Vault  *vault.Vault
	// AdminEmails — админы используют глобальные env-ключи builtin-провайдеров.
	AdminEmails []string
}

// errNoProviderHint — подсказка пользователю, когда генерация невозможна без
// его персонального ключа.
var errNoProviderHint = errors.New("AI-провайдер не настроен: добавьте API-ключ и модель на странице «Провайдеры» перед генерацией")

// isAdmin проверяет, входит ли email в ADMIN_EMAILS.
func (s *JobProcessorSet) isAdmin(email string) bool {
	for _, a := range s.AdminEmails {
		if strings.EqualFold(strings.TrimSpace(a), email) {
			return true
		}
	}
	return false
}

// resolveJobRouter возвращает роутер для job с учётом per-user изоляции ключей:
//   - dev-режим (author="") — глобальный роутер с env-ключами;
//   - админ — глобальный роутер, персональные ключи перекрывают env;
//   - обычный пользователь — только провайдеры с ЕГО ключами из vault; если
//     ключей нет вовсе (или нет ключа для запрошенного providerName) —
//     ошибка-подсказка вместо тихого использования чужих ключей.
func (s *JobProcessorSet) resolveJobRouter(ctx context.Context, author, providerName string) (*ai.Router, error) {
	author = strings.TrimSpace(author)
	if author == "" {
		return s.Router, nil
	}
	if s.Vault == nil || !s.Vault.Enabled() {
		if s.isAdmin(author) {
			return s.Router, nil
		}
		return nil, errNoProviderHint
	}
	userKeys := s.Vault.HydrateUser(ctx, author)
	if s.isAdmin(author) {
		if len(userKeys) == 0 {
			return s.Router, nil
		}
		cloned, ok := s.Router.CloneWithUserKeys(userKeys, s.Vault.HydrateUserModels(ctx, author))
		if !ok {
			return s.Router, nil
		}
		slog.Info("job uses personal vault keys (admin override)",
			"author", author, "providers", len(userKeys))
		return cloned, nil
	}
	if len(userKeys) == 0 {
		slog.Info("job uses global router (no personal vault keys)","author",author);
		return s.Router,nil;
	}
	if providerName != "" {
		if _, ok := userKeys[providerName]; !ok {
			return nil, fmt.Errorf("нет персонального ключа для провайдера %q: добавьте ключ и модель на странице «Провайдеры»", providerName)
		}
	}
	cloned, ok := s.Router.CloneWithUserKeysStrict(userKeys, s.Vault.HydrateUserModels(ctx, author))
	if !ok {
		return nil, errNoProviderHint
	}
	slog.Info("job uses personal vault keys",
		"author", author, "providers", len(userKeys), "provider", providerName)
	return cloned, nil
}


// Processors возвращает map процессоров для jobs.Manager.
func (s *JobProcessorSet) Processors() map[jobs.JobType]jobs.Processor {
	return map[jobs.JobType]jobs.Processor{
		jobs.JobAnalyze:    s.analyzeProcessor,
		jobs.JobReanalyze:  s.reanalyzeProcessor,
		jobs.JobDiagram:    s.diagramProcessor,
		jobs.JobDiagramAll: s.diagramAllProcessor,
		jobs.JobWBSTasks:   s.wbsProcessor,
	}
}

// analyzeProcessor — фоновый анализ: pipeline + post-processing + авто-сейв.
func (s *JobProcessorSet) analyzeProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	var req EnqueueAnalysisReq
	if err := json.Unmarshal(job.Payload, &req); err != nil {
		return nil, "", fmt.Errorf("invalid analyze payload: %w", err)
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
	pr := newPhaseResult(&result)

	sink := func(event string, data interface{}) bool {
		emit(event, data)
		return true
	}

	router, rErr := s.resolveJobRouter(ctx, job.Author, req.Provider)
	if rErr != nil {
		return nil, "", rErr
	}
	runPipeline(ctx, s.Queue, router, req.Requirements, pr, sink, req.Provider)
	runPostProcessing(ctx, s.DB, s.Queue, router, pr, req.Provider)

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
		if pid, saveErr := autoSaveProject(ctx, s.Pool, job.Author, projectName, req.Requirements, resultJSON); saveErr == nil {
			projectID = pid
			slog.Info("analyze job auto-saved", "job", job.ID, "project", pid)
		} else {
			slog.Warn("auto-save failed", "job", job.ID, "error", saveErr)
		}
	}
	return resultJSON, projectID, nil
}

// reanalyzeProcessor — перегенерация архитектуры по маппингам технологий.
func (s *JobProcessorSet) reanalyzeProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	var req EnqueueAnalysisReq
	if err := json.Unmarshal(job.Payload, &req); err != nil {
		return nil, "", err
	}
	req.Requirements = strings.TrimSpace(req.Requirements)
	if req.Requirements == "" {
		return nil, "", fmt.Errorf("requirements required")
	}

	router, rErr := s.resolveJobRouter(ctx, job.Author, req.Provider)
	if rErr != nil {
		return nil, "", rErr
	}

	feedback := buildFeedbackBlock(req.TechMappings)

	ctx, cancel := context.WithTimeout(ctx, ReAnalyzeTimeout)
	defer cancel()

	var c1Diagram *C4Diagram
	c1Prompt := BuildPrompt(PTC1Context, req.Requirements, "") + feedback
	if resp, err := callAIWithChunkingPurpose(ctx, s.Queue, router, c1Prompt, "diagram.c1"); err == nil {
		c1Diagram = parseC4Response(ctx, resp.Content)
		if c1Diagram == nil {
			slog.Warn("C1 re-gen parse failed", "preview", truncate(resp.Content, 200))
		}
	} else {
		slog.Warn("C1 re-gen failed", "error", err)
	}

	var c2Diagram *C4Diagram
	c1PumlCode := ""
	if c1Diagram != nil {
		c1PumlCode = c1Diagram.PumlCode
	}
	c2Prompt := BuildPrompt(PTC2Containers, req.Requirements, c1PumlCode) + feedback
	if resp, err := callAIWithChunkingPurpose(ctx, s.Queue, router, c2Prompt, "diagram.c2"); err == nil {
		c2Diagram = parseC4Response(ctx, resp.Content)
		if c2Diagram == nil {
			slog.Warn("C2 re-gen parse failed", "err", truncate(resp.Content, 200))
		}
	} else {
		slog.Warn("C2 re-gen failed", "error", err)
	}

	parsed := &AnalysisResponse{Thoughts: []string{"Re-analysis complete"}}
	if c1Diagram != nil {
		parsed.C1Context = c1Diagram
	}
	if c2Diagram != nil {
		parsed.C2Containers = c2Diagram
		parsed.PumlCode = c2Diagram.PumlCode
		parsed.AnalysisSummary = c2Diagram.Summary
	} else if c1Diagram != nil {
		parsed.PumlCode = c1Diagram.PumlCode
		parsed.AnalysisSummary = c1Diagram.Summary
	}

	if parsed.PumlCode != "" && s.DB != nil {
		enrichWithMatchedTasks(ctx, s.DB.Pool, parsed)
		parsed.PumlCode = injectNormativeAnnotations(parsed.PumlCode, parsed.MatchedTasks)
	}
	if parsed.PumlCode == "" {
		parsed.Thoughts = append(parsed.Thoughts, "Не удалось сгенерировать C1 и C2. Проверьте AI-провайдер.")
	}

	resultJSON, err := json.Marshal(parsed)
	if err != nil {
		return nil, "", err
	}

	// Авто-сейв: если клиент указал проект — обновляем существующий.
	projectID := ""
	if req.ProjectID != "" && s.Pool != nil {
		if pid, saveErr := updateProjectResult(ctx, s.Pool, req.ProjectID, job.Author, req.ProjectName, req.Requirements, resultJSON); saveErr == nil {
			projectID = pid
		} else {
			slog.Warn("reanalyze auto-update failed", "job", job.ID, "error", saveErr)
		}
	}
	return resultJSON, projectID, nil
}

// diagramProcessor — генерация отдельной C4-диаграммы.
func (s *JobProcessorSet) diagramProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	var req EnqueueAnalysisReq
	if err := json.Unmarshal(job.Payload, &req); err != nil {
		return nil, "", err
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

	ctx, cancel := context.WithTimeout(ctx, C4Timeout)
	defer cancel()

	router, rErr := s.resolveJobRouter(ctx, job.Author, req.Provider)
	if rErr != nil {
		return nil, "", rErr
	}

	purpose := "diagram." + req.Type
	promptText := BuildPrompt(pt, req.Requirements, req.Context)
	var resp *ai.CompletionResponse
	var err error
	if req.Type == "api" {
		// OpenAPI-спеки объёмные: увеличенный лимит + json_object mode
		resp, err = callAIWithChunkingPurposeWithResponseFormat(
			ctx, s.Queue, router, promptText, purpose,
			MaxAPIMapTokens,
			&ai.ResponseFormat{Type: ai.ResponseFormatJSONObject},
			req.Provider,
		)
	} else {
		resp, err = callAIWithChunkingPurpose(ctx, s.Queue, router, promptText, purpose, req.Provider)
	}
	if err != nil {
		return nil, "", fmt.Errorf("diagram generation failed: %w", err)
	}

	d := parseC4Response(ctx, resp.Content)
	if d == nil {
		// Один retry: модели иногда ломают JSON-обёртку ответа.
		var resp2 *ai.CompletionResponse
		var err2 error
		if req.Type == "api" {
			resp2, err2 = callAIWithChunkingPurposeWithResponseFormat(
				ctx, s.Queue, router, promptText, purpose,
				MaxAPIMapTokens,
				&ai.ResponseFormat{Type: ai.ResponseFormatJSONObject},
				req.Provider,
			)
		} else {
			resp2, err2 = callAIWithChunkingPurpose(ctx, s.Queue, router, promptText, purpose)
		}
		if err2 == nil {
			d = parseC4Response(ctx, resp2.Content)
		}
	}
	if d == nil {
		return nil, "", fmt.Errorf("failed to parse AI response: %s", truncate(resp.Content, 200))
	}


	if d == nil {
		return nil, "", fmt.Errorf("failed to parse AI response: %s", truncate(resp.Content, 200))
	}

	resultJSON, err := json.Marshal(d)
	if err != nil {
		return nil, "", err
	}
	return resultJSON, "", nil
}

// DiagramAllReq — payload для batch-генерации всех 7 диаграмм.
type DiagramAllReq struct {
	Requirements string   `json:"requirements"`
	Context      string   `json:"context,omitempty"`
	ProjectID    string   `json:"projectId,omitempty"`
	Provider     string   `json:"provider,omitempty"`
	Types        []string `json:"types,omitempty"` // Если пусто — генерируются все 7
}

// diagramAllProcessor — batch-генерация всех 7 архитектурных диаграмм.
// Генерирует диаграммы последовательно (не параллельно) для избежания
// превышения rate limit. Результат сохраняется одним UPDATE в saved_projects.
func (s *JobProcessorSet) diagramAllProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	var req DiagramAllReq
	if err := json.Unmarshal(job.Payload, &req); err != nil {
		return nil, "", err
	}
	req.Requirements = strings.TrimSpace(req.Requirements)
	if req.Requirements == "" {
		return nil, "", fmt.Errorf("requirements required")
	}

	// Определяем типы диаграмм для генерации
	diagramTypes := req.Types
	if len(diagramTypes) == 0 {
		diagramTypes = []string{"c1", "c2", "c3", "deploy", "sequence", "er", "api"}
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

	router, rErr := s.resolveJobRouter(ctx, job.Author, req.Provider)
	if rErr != nil {
		return nil, "", rErr
	}

	// Результаты всех диаграмм
	results := make(map[string]interface{})
	total := len(diagramTypes)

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

		ctx2, cancel := context.WithTimeout(ctx, C4Timeout)

		purpose := "diagram." + diagType
		promptText := BuildPrompt(pt, req.Requirements, req.Context)
		var resp *ai.CompletionResponse
		var err error
		if diagType == "api" {
			// OpenAPI-спеки объёмные: увеличенный лимит + json_object mode
			resp, err = callAIWithChunkingPurposeWithResponseFormat(
				ctx2, s.Queue, router, promptText, purpose,
				MaxAPIMapTokens,
				&ai.ResponseFormat{Type: ai.ResponseFormatJSONObject},
				req.Provider,
			)
		} else {
			resp, err = callAIWithChunkingPurpose(ctx2, s.Queue, router, promptText, purpose, req.Provider)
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
			if resp2, err2 := callAIWithChunkingPurpose(ctx3, s.Queue, router, promptText, purpose); err2 == nil {
				d = parseC4Response(ctx3, resp2.Content)
			}
			cancel3()
		}

		if d != nil {
			results["_"+diagType] = d
		} else {
			results["_"+diagType+"_error"] = fmt.Sprintf("parse failed: %s", truncate(resp.Content, 200))
		}
	}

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
		if err := updateProjectDiagrams(ctx, s.Pool, projectID, results); err != nil {
			slog.Warn("auto-save diagrams failed", "project", projectID, "error", err)
		} else {
			slog.Info("diagram_all job saved", "project", projectID, "diagrams", len(results))
		}
	}

	emit("done", map[string]interface{}{"diagrams": len(results)})
	return resultJSON, projectID, nil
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
	var payload struct {
		ProjectID string `json:"projectId"`
		Provider  string `json:"provider,omitempty"`
	}
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return nil, "", err
	}
	if payload.ProjectID == "" {
		return nil, "", fmt.Errorf("projectId required")
	}

	// GenerateTasks обновляет saved_projects сам и возвращает payload.
	router, rErr := s.resolveJobRouter(ctx, job.Author, payload.Provider)
	if rErr != nil {
		return nil, "", rErr
	}
	resultJSON, err := generateTasksCore(ctx, s.Pool, payload.ProjectID, s.Queue, router, payload.Provider)
	if err != nil {
		return nil, "", err
	}
	return resultJSON, payload.ProjectID, nil
}

// autoSaveProject создаёт проект в saved_projects и возвращает его id.
func autoSaveProject(ctx context.Context, pool *pgxpool.Pool, author, projectName, requirements string, result []byte) (string, error) {
	author = strings.TrimSpace(author)
	requirements = strings.TrimSpace(requirements)
	if requirements == "" {
		return "", fmt.Errorf("requirements required")
	}
	var id string
	err := pool.QueryRow(ctx,
		`INSERT INTO saved_projects (author, title, requirements, result) VALUES ($1, $2, $3, $4)
		 RETURNING id`, author, projectName, requirements, string(result)).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, nil
}

// updateProjectResult обновляет существующий проект результатом job.
// Существующий title сохраняется, если переданный пуст. Результат мержится с
// текущим содержимым saved_projects.result (top-level merge), поэтому повторная
// генерация не затирает уже сохранённые WBS / дополнительные диаграммы (_c3.._api).
func updateProjectResult(ctx context.Context, pool *pgxpool.Pool, projectID, author, title, requirements string, result []byte) (string, error) {
	var existingResultJSON []byte
	if err := pool.QueryRow(ctx,
		`SELECT result FROM saved_projects WHERE id=$1`, projectID).Scan(&existingResultJSON); err != nil {
		return "", err
	}

	merged, err := mergeResultJSON(existingResultJSON, result)
	if err != nil {
		return "", fmt.Errorf("merge reanalyze result: %w", err)
	}

	if _, err := pool.Exec(ctx,
		`UPDATE saved_projects SET author=$1, title=COALESCE(NULLIF($2, ''), title), requirements=$3, result=$4, updated_at=NOW() WHERE id=$5`,
		author, title, requirements, string(merged), projectID); err != nil {
		return "", err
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
