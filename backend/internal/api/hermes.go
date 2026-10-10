package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"arcspace/backend/internal/jobs"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Генерация WBS агентом Hermes (ADR-030). ArcSpace ставит задачу через Runs API
// Hermes (POST /v1/runs) и опрашивает статус; Hermes работает со своими
// навыками и памятью, читает PRD и каталог нормативов через MCP-сервер ArcSpace
// (/mcp) и сдаёт результат инструментом submit_wbs — ArcSpace проверяет и
// сохраняет его. ArcSpace в этом режиме WBS только показывает (правки — в Доле).

// HermesConfig — настройки из окружения.
type HermesConfig struct {
	URL      string // HERMES_API_URL, например http://arcspace-hermes:8642
	APIKey   string // HERMES_API_KEY — API_SERVER_KEY Hermes
	Model    string // HERMES_MODEL, например anthropic/claude-opus-5.5
	Provider string // HERMES_PROVIDER; пусто — провайдер из config.yaml Hermes (прокси ArcSpace)
}

func HermesConfigFromEnv() HermesConfig {
	return HermesConfig{
		URL:      strings.TrimRight(strings.TrimSpace(os.Getenv("HERMES_API_URL")), "/"),
		APIKey:   strings.TrimSpace(os.Getenv("HERMES_API_KEY")),
		Model:    strings.TrimSpace(os.Getenv("HERMES_MODEL")),
		Provider: strings.TrimSpace(os.Getenv("HERMES_PROVIDER")),
	}
}

func (c HermesConfig) Enabled() bool { return c.URL != "" && c.APIKey != "" }

// WBSGeneratorFromEnv — кто генерирует WBS: "hermes" или встроенный конвейер.
func WBSGeneratorFromEnv() string {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("WBS_GENERATOR")), "hermes") {
		return "hermes"
	}
	return "builtin"
}

// WBSReadOnlyFromEnv — WBS только для просмотра (правки — в Доле). По
// умолчанию включено вместе с генерацией через Hermes.
func WBSReadOnlyFromEnv() bool {
	if v := strings.TrimSpace(os.Getenv("WBS_READONLY")); v != "" {
		b, err := strconv.ParseBool(v)
		return err == nil && b
	}
	return WBSGeneratorFromEnv() == "hermes"
}

// HermesJobMaxDuration — лимит задачи wbs_hermes (HERMES_JOB_MAX_DURATION, сек).
func HermesJobMaxDuration() time.Duration {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("HERMES_JOB_MAX_DURATION"))); err == nil && v > 0 {
		return time.Duration(v) * time.Second
	}
	return time.Hour
}

// ─── Клиент Runs API ─────────────────────────────────────────────────────────

type hermesClient struct {
	cfg  HermesConfig
	http *http.Client
}

func newHermesClient(cfg HermesConfig) *hermesClient {
	return &hermesClient{cfg: cfg, http: &http.Client{Timeout: 60 * time.Second}}
}

type hermesRunRequest struct {
	Input        string `json:"input"`
	Instructions string `json:"instructions,omitempty"`
	SessionID    string `json:"session_id,omitempty"`
	Model        string `json:"model,omitempty"`
	Provider     string `json:"provider,omitempty"`
}

type hermesRun struct {
	RunID  string       `json:"run_id"`
	Status string       `json:"status"`
	Output string       `json:"output"`
	Error  any          `json:"error,omitempty"`
	Usage  *HermesUsage `json:"usage,omitempty"`
}

// HermesUsage — токены задачи Hermes (поле usage завершённого run).
type HermesUsage struct {
	InputTokens      int64 `json:"input_tokens"`
	OutputTokens     int64 `json:"output_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
	CacheReadTokens  int64 `json:"cache_read_tokens"`
	CacheWriteTokens int64 `json:"cache_write_tokens"`
}

func (u *HermesUsage) empty() bool {
	return u == nil || u.TotalTokens+u.InputTokens+u.OutputTokens == 0
}

func (c *hermesClient) do(ctx context.Context, method, path string, body any, idempotencyKey string, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.URL+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("hermes %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("hermes %s %s: HTTP %d: %s", method, path, resp.StatusCode, truncate(strings.TrimSpace(string(data)), 300))
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("hermes %s %s: decode: %w", method, path, err)
		}
	}
	return nil
}

func (c *hermesClient) StartRun(ctx context.Context, r hermesRunRequest, idempotencyKey string) (hermesRun, error) {
	var run hermesRun
	err := c.do(ctx, http.MethodPost, "/v1/runs", r, idempotencyKey, &run)
	if err == nil && run.RunID == "" {
		err = fmt.Errorf("hermes: пустой run_id")
	}
	return run, err
}

func (c *hermesClient) GetRun(ctx context.Context, id string) (hermesRun, error) {
	var run hermesRun
	err := c.do(ctx, http.MethodGet, "/v1/runs/"+id, nil, "", &run)
	return run, err
}

func (c *hermesClient) StopRun(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/v1/runs/"+id+"/stop", map[string]any{}, "", nil)
}

// ─── Задача очереди wbs_hermes ───────────────────────────────────────────────

const hermesWBSSkill = "arcspace-wbs-estimation"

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
	cfg := HermesConfigFromEnv()
	if !cfg.Enabled() {
		return nil, "", fmt.Errorf("Hermes не настроен: задайте HERMES_API_URL и HERMES_API_KEY")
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
		Model:        hermesModel(ctx),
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
	if usage.empty() {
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
