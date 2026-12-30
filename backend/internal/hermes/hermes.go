// Package hermes — интеграция с агентом Hermes: конфиг из окружения,
// клиент Runs API, кеш промпта Claude и задание агенту (ADR-030, ADR-034, ADR-037).
//
// Пакет не знает об HTTP-адаптерах ArcSpace и БД: HTTP-прокси, рантайм
// пользователя и задачи очереди живут в internal/api.
package hermes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config — настройки из окружения.
type Config struct {
	URL      string // HERMES_API_URL, например http://arcspace-hermes:8642
	APIKey   string // HERMES_API_KEY — API_SERVER_KEY Hermes
	Model    string // HERMES_MODEL, например anthropic/claude-opus-5.5
	Provider string // HERMES_PROVIDER; пусто — провайдер из config.yaml Hermes (прокси ArcSpace)
}

// ConfigFromEnv читает настройки из переменных окружения.
func ConfigFromEnv() Config {
	return Config{
		URL:      strings.TrimRight(strings.TrimSpace(os.Getenv("HERMES_API_URL")), "/"),
		APIKey:   strings.TrimSpace(os.Getenv("HERMES_API_KEY")),
		Model:    strings.TrimSpace(os.Getenv("HERMES_MODEL")),
		Provider: strings.TrimSpace(os.Getenv("HERMES_PROVIDER")),
	}
}

// Enabled — заданы URL и ключ.
func (c Config) Enabled() bool { return c.URL != "" && c.APIKey != "" }

// WBSReadOnlyFromEnv — WBS только для просмотра (правки — в Доле): только при
// явном WBS_READONLY=true. Основной флоу WBS — встроенный конвейер с правкой;
// Hermes — экспериментальная генерация по кнопке (ADR-038).
func WBSReadOnlyFromEnv() bool {
	b, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("WBS_READONLY")))
	return err == nil && b
}

// JobMaxDuration — лимит задачи wbs_hermes (HERMES_JOB_MAX_DURATION, сек).
func JobMaxDuration() time.Duration {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("HERMES_JOB_MAX_DURATION"))); err == nil && v > 0 {
		return time.Duration(v) * time.Second
	}
	return time.Hour
}

// ─── Клиент Runs API ─────────────────────────────────────────────────────────

// Client — клиент Runs API Hermes.
type Client struct {
	Cfg  Config
	HTTP *http.Client
}

// NewClient создаёт клиент Runs API.
func NewClient(cfg Config) *Client {
	return &Client{Cfg: cfg, HTTP: &http.Client{Timeout: 60 * time.Second}}
}

// RunRequest — запрос на запуск агента.
type RunRequest struct {
	Input        string `json:"input"`
	Instructions string `json:"instructions,omitempty"`
	SessionID    string `json:"session_id,omitempty"`
	Model        string `json:"model,omitempty"`
	Provider     string `json:"provider,omitempty"`
}

// Run — состояние запуска агента.
type Run struct {
	RunID  string  `json:"run_id"`
	Status string  `json:"status"`
	Output string  `json:"output"`
	Error  any     `json:"error,omitempty"`
	Usage  *Usage  `json:"usage,omitempty"`
}

// Usage — токены задачи Hermes (поле usage завершённого run).
type Usage struct {
	InputTokens      int64 `json:"input_tokens"`
	OutputTokens     int64 `json:"output_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
	CacheReadTokens  int64 `json:"cache_read_tokens"`
	CacheWriteTokens int64 `json:"cache_write_tokens"`
}

// Empty — токенов нет.
func (u *Usage) Empty() bool {
	return u == nil || u.TotalTokens+u.InputTokens+u.OutputTokens == 0
}

func (c *Client) do(ctx context.Context, method, path string, body any, idempotencyKey string, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Cfg.URL+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := c.HTTP.Do(req)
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

// StartRun запускает агента.
func (c *Client) StartRun(ctx context.Context, r RunRequest, idempotencyKey string) (Run, error) {
	var run Run
	err := c.do(ctx, http.MethodPost, "/v1/runs", r, idempotencyKey, &run)
	if err == nil && run.RunID == "" {
		err = fmt.Errorf("hermes: пустой run_id")
	}
	return run, err
}

// GetRun — состояние запуска.
func (c *Client) GetRun(ctx context.Context, id string) (Run, error) {
	var run Run
	err := c.do(ctx, http.MethodGet, "/v1/runs/"+id, nil, "", &run)
	return run, err
}

// StopRun — остановка запуска.
func (c *Client) StopRun(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/v1/runs/"+id+"/stop", map[string]any{}, "", nil)
}

// ─── Задание агенту ──────────────────────────────────────────────────────────

// WBSSkill — имя навыка оценки WBS.
const WBSSkill = "arcspace-wbs-estimation"

// WBSPrompt — задание агенту. Порядок работы и правила оценки — в навыке
// arcspace-wbs-estimation (deploy/hermes/skills), здесь только привязка к job.
func WBSPrompt(jobID, projectName string) (input, instructions string) {
	instructions = "Ты — агент оценки проектов ArcSpace. Используй навык " + WBSSkill +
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

// truncate — обрезка длинной строки для сообщения об ошибке.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
