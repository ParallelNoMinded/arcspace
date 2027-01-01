package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"arcspace/backend/internal/hermes"
	"arcspace/backend/internal/jobs"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Генерация WBS агентом Hermes (ADR-030). ArcSpace ставит задачу через Runs API
// Hermes (POST /v1/runs) и опрашивает статус; Hermes работает со своими
// навыками и памятью, читает PRD и каталог нормативов через MCP-сервер ArcSpace
// (/mcp) и сдаёт результат инструментом submit_wbs — ArcSpace проверяет и
// сохраняет его. ArcSpace в этом режиме WBS только показывает (правки — в Доле).

// HermesConfig — настройки из окружения.
type HermesConfig = hermes.Config

func HermesConfigFromEnv() HermesConfig { return hermes.ConfigFromEnv() }

// WBSReadOnlyFromEnv — WBS только для просмотра (правки — в Доле): только при
// явном WBS_READONLY=true. Основной флоу WBS — встроенный конвейер с правкой;
// Hermes — экспериментальная генерация по кнопке (ADR-038).
func WBSReadOnlyFromEnv() bool { return hermes.WBSReadOnlyFromEnv() }

// HermesJobMaxDuration — лимит задачи wbs_hermes (HERMES_JOB_MAX_DURATION, сек).
func HermesJobMaxDuration() time.Duration { return hermes.JobMaxDuration() }

// ─── Клиент Runs API ─────────────────────────────────────────────────────────
// Клиент вынесен в internal/hermes (ADR-065, MR-3); здесь — алиасы.

type hermesClient = hermes.Client
type hermesRunRequest = hermes.RunRequest

// HermesUsage — токены задачи Hermes (поле usage завершённого run).
type HermesUsage = hermes.Usage

func newHermesClient(cfg HermesConfig) *hermesClient { return hermes.NewClient(cfg) }

// ─── Задача очереди wbs_hermes ───────────────────────────────────────────────

const hermesWBSSkill = hermes.WBSSkill

// hermesWBSPrompt — задание агенту. Порядок работы и правила оценки — в навыке
// arcspace-wbs-estimation (deploy/hermes/skills), здесь только привязка к job.
func hermesWBSPrompt(jobID, projectName string) (input, instructions string) {
	instructions = "Ты — агент оценки проектов ArcSpace. Используй навык " + hermesWBSSkill +
		" (загрузи его через skill_view, если он не загружен). Работай только через инструменты MCP-сервера arcspace. " +
		"Результат считается сданным только после успешного вызова submit_wbs; если он вернул ошибки — исправь и сдай снова."
	input = fmt.Sprintf("Сгенерируй WBS проекта «%s» по его PRD: фазы, эпики, истории и задачи двух наборов — "+
		"полная разработка (track=full) и AI-разработка (track=ai) — с оценками по нормативам и обоснованиями.\n"+
		"job_id: %s\n"+
		"Начни с mcp_arcspace_get_wbs_task(job_id), сообщай о ходе работы через mcp_arcspace_report_progress, "+
		"сдай результат через mcp_arcspace_submit_wbs. После успешной сдачи коротко подведи итог: что было неочевидно в этом PRD.",
		strings.TrimSpace(projectName), jobID)
	return input, instructions
}

// activeHermesWBSJob — id генерации WBS Hermes проекта в очереди или в работе.
func activeHermesWBSJob(ctx context.Context, pool *pgxpool.Pool, projectID string) string {
	if pool == nil {
		return ""
	}
	var id string
	// осознанно игнорируем: активной задачи может не быть — это обычный случай,
	// тогда id останется пустым и вызывающий создаст новую задачу.
	// осознанно игнорируем: ошибка не влияет на результат операции.
	_ = pool.QueryRow(ctx,
		`SELECT id::text FROM analysis_jobs WHERE type=$1 AND status IN ('queued','running') AND payload->>'projectId'=$2
		 ORDER BY created_at DESC LIMIT 1`, string(jobs.JobWBSHermes), projectID).Scan(&id)
	return id
}

// enqueueHermesWBSJob ставит генерацию WBS Hermes; если для проекта она уже
// идёт — возвращает идущую (existing=true), дублей не создаёт.
func enqueueHermesWBSJob(ctx context.Context, mgr *jobs.Manager, pool *pgxpool.Pool, projectID, author, projectName string) (*jobs.Job, bool, error) {
	if id := activeHermesWBSJob(ctx, pool, projectID); id != "" {
		if j, err := mgr.Get(ctx, id); err == nil && j != nil {
			return j, true, nil
		}
	}
	payload, _ := json.Marshal(map[string]string{"projectId": projectID})
	j, err := mgr.Enqueue(ctx, jobs.JobWBSHermes, author, projectName, payload)
	return j, false, err
}

const hermesPollInterval = 5 * time.Second

// wbsHermesProcessor ставит задачу Hermes и ждёт её завершения; WBS сдаёт сам
// агент через MCP (submit_wbs), процессор проверяет, что сдача состоялась.
func (s *JobProcessorSet) wbsHermesProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	var payload struct {
		ProjectID string `json:"projectId"`
	}
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return nil, "", err
	}
	if payload.ProjectID == "" {
		return nil, "", fmt.Errorf("projectId required")
	}
	// Только личный рантайм автора (ADR-045): общего нет.
	cfg, _, err := runtimeTarget(ctx, s.Pool, job.Author)
	if err != nil {
		return nil, "", err
	}
	var projectName string
	if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(title, ''), 'Проект') FROM saved_projects WHERE id=$1`, payload.ProjectID).Scan(&projectName); err != nil {
		return nil, "", fmt.Errorf("project not found")
	}

	input, instructions := hermesWBSPrompt(job.ID, projectName)
	output, usage, err := runHermes(ctx, cfg, job.ID, "arcspace-wbs-", input, instructions, emit)
	if err != nil {
		return nil, "", err
	}
	s.saveWBSUsage(ctx, job.ID, payload.ProjectID, usage)
	return s.hermesSubmittedResult(ctx, job.ID, payload.ProjectID, output)
}

// runHermes ставит задачу Hermes (Runs API) и ждёт её завершения; возвращает
// итоговый текст агента и потраченные токены (и при ошибке run, если Hermes их
// сообщил). Результат агент сдаёт сам через MCP — вызывающий проверяет, что
// сдача состоялась.
func runHermes(ctx context.Context, cfg HermesConfig, jobID, sessionPrefix, input, instructions string, emit func(string, interface{})) (string, *HermesUsage, error) {
	client := newHermesClient(cfg)
	run, err := client.StartRun(ctx, hermesRunRequest{
		Input:        input,
		Instructions: instructions,
		SessionID:    sessionPrefix + jobID,
		Model:        cfg.Model,
		Provider:     cfg.Provider,
	}, jobID)
	if err != nil {
		return "", nil, err
	}
	slog.Info("hermes run started", "job", jobID, "run", run.RunID)
	emit("progress", map[string]any{"message": "Задание передано Hermes", "runId": run.RunID})

	failures := 0
	ticker := time.NewTicker(hermesPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			if err := client.StopRun(stopCtx, run.RunID); err != nil {
				slog.Warn("hermes stop run", "run", run.RunID, "error", err)
			}
			cancel()
			return "", nil, ctx.Err()
		case <-ticker.C:
		}
		st, err := client.GetRun(ctx, run.RunID)
		if err != nil {
			failures++
			slog.Warn("hermes poll", "run", run.RunID, "attempt", failures, "error", err)
			if failures >= 12 { // ~минута без ответа
				return "", nil, fmt.Errorf("Hermes недоступен: %w", err)
			}
			continue
		}
		failures = 0
		switch st.Status {
		case "queued", "running":
			continue
		case "completed":
			slog.Info("hermes run completed", "job", jobID, "run", run.RunID, "usage", st.Usage)
			return st.Output, st.Usage, nil
		default:
			msg := strings.TrimSpace(st.Output)
			if st.Error != nil {
				msg = strings.TrimSpace(fmt.Sprint(st.Error) + " " + msg)
			}
			slog.Warn("hermes run ended", "job", jobID, "run", run.RunID, "status", st.Status, "usage", st.Usage)
			return "", st.Usage, fmt.Errorf("Hermes: run %s: %s", st.Status, truncate(msg, 400))
		}
	}
}

// saveWBSUsage дописывает токены задачи в сведения о генерации WBS, если WBS
// сдал этот job.
func (s *JobProcessorSet) saveWBSUsage(ctx context.Context, jobID, projectID string, usage *HermesUsage) {
	if usage.Empty() {
		return
	}
	raw, _ := json.Marshal(usage)
	if _, err := s.Pool.Exec(ctx,
		`UPDATE saved_projects SET result = jsonb_set(result, '{wbsGeneration,usage}', $1::jsonb)
		 WHERE id = $2 AND result->'wbsGeneration'->>'jobId' = $3`,
		string(raw), projectID, jobID); err != nil {
		slog.Warn("hermes wbs usage save", "job", jobID, "error", err)
	}
}

// hermesSubmittedResult — WBS проекта, если её сдал этот job (submit_wbs).
func (s *JobProcessorSet) hermesSubmittedResult(ctx context.Context, jobID, projectID, output string) ([]byte, string, error) {
	var resultJSON []byte
	if err := s.Pool.QueryRow(ctx, `SELECT result FROM saved_projects WHERE id=$1`, projectID).Scan(&resultJSON); err != nil {
		return nil, "", fmt.Errorf("project not found")
	}
	var resp AnalysisResponse
	if err := json.Unmarshal(resultJSON, &resp); err != nil {
		return nil, "", fmt.Errorf("project result: %w", err)
	}
	if resp.WBSGeneration == nil || resp.WBSGeneration.JobID != jobID {
		return nil, "", fmt.Errorf("Hermes завершил работу, но не сдал WBS (submit_wbs): %s", truncate(strings.TrimSpace(output), 400))
	}
	out, err := json.Marshal(WBSFlatPayload{
		Phases:  resp.WBSPhases,
		Epics:   resp.WBSEpics,
		Stories: resp.WBSStories,
		Tasks:   resp.WBSTasks,
		Risks:   resp.WBSRisks,
	})
	return out, projectID, err
}
