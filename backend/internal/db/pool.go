package db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	alertstore "arcspace/backend/internal/alerting/pgstore"
	"arcspace/backend/internal/archgraph/pgstore"
	llmlogstore "arcspace/backend/internal/llmlog/pgstore"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RetryOnce выполняет fn, и при ошибке соединения повторяет один раз.
func RetryOnce(ctx context.Context, pool *pgxpool.Pool, fn func(context.Context) error) error {
	err := fn(ctx)
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if !isConnError(err) {
		return err
	}
	slog.Warn("db retry after connection error", "error", err)
	// ждём короткую паузу перед повторной попыткой
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(500 * time.Millisecond):
	}
	return fn(ctx)
}

func isConnError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "EOF") ||
		strings.Contains(s, "broken pipe") ||
		strings.Contains(s, "connection") ||
		strings.Contains(s, "closed pool") ||
		strings.Contains(s, "no connection") ||
		strings.Contains(s, "reset by peer") ||
		strings.Contains(s, "unexpected EOF") ||
		strings.Contains(s, "conn closed") ||
		strings.Contains(s, "closed connection")
}

type Client struct {
	Pool *pgxpool.Pool
	DSN  string
}

func NewClient(ctx context.Context) (*Client, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return nil, fmt.Errorf("DATABASE_URL environment variable is empty")
	}

	sslDSN := dsn
	if !strings.Contains(sslDSN, "sslmode") {
		if strings.Contains(sslDSN, "?") {
			sslDSN += "&sslmode=require"
		} else {
			sslDSN += "?sslmode=require"
		}
	}

	poolConfig, err := pgxpool.ParseConfig(sslDSN)
	if err != nil {
		return nil, fmt.Errorf("failed to parse database url: %w", err)
	}

	poolConfig.MaxConns = 10
	poolConfig.MinConns = 2
	poolConfig.MaxConnIdleTime = 4 * time.Minute
	poolConfig.MaxConnLifetime = 10 * time.Minute
	poolConfig.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	if err := RetryOnce(ctx, pool, func(ictx context.Context) error {
		return RunMigrations(ictx, pool)
	}); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrations failed: %w", err)
	}

	return &Client{Pool: pool, DSN: dsn}, nil
}

func (c *Client) Close() {
	if c.Pool != nil {
		c.Pool.Close()
	}
}

func RunMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	run := func(label, sql string) error {
		// Skip if already applied.
		var name string
		if err := pool.QueryRow(ctx, `SELECT name FROM _migrations WHERE name=$1`, label).Scan(&name); err == nil {
			return nil
		}

		slog.Info("migration", "name", label)
		var lastErr error
		for attempt := 0; attempt < 2; attempt++ {
			ictx, cancel := context.WithTimeout(ctx, 120*time.Second)
			_, err := pool.Exec(ictx, sql)
			cancel()
			if err == nil {
				if _, merr := pool.Exec(ctx, `INSERT INTO _migrations (name) VALUES ($1) ON CONFLICT DO NOTHING`, label); merr != nil {
					slog.Warn("migration: mark applied", "name", label, "error", merr)
				}
				return nil
			}
			if isConnError(err) || errors.Is(err, context.DeadlineExceeded) {
				lastErr = err
				slog.Warn("migration retry", "name", label, "error", err)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(500 * time.Millisecond):
				}
				continue
			}
			return fmt.Errorf("migration %s: %w", label, err)
		}
		return fmt.Errorf("migration %s (after retry): %w", label, lastErr)
	}

	if err := run("_migrations table",
		`CREATE TABLE IF NOT EXISTS _migrations (name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ DEFAULT NOW())`,
	); err != nil {
		return fmt.Errorf("migration bootstrap: %w", err)
	}

	migrations := []struct{ label, sql string }{
		{"002_task_extras", taskExtrasSQL},
		{"004_agent_sessions", agentSessionsSQL},
		{"005_agent_thread_config", agentThreadConfigSQL},
		{"004_friction_config", frictionConfigSQL},
		{"005_gpu_calc", gpuCalcSQL},
		{"007_gpu_calc_defaults", gpuCalcDefaultsSQL},
		{"010_saved_projects", savedProjectsSQL},
		{"011_app_users", appUsersSQL},
		{"012_analysis_jobs", analysisJobsSQL},
		{"013_saved_projects_title", savedProjectsTitleSQL},
		{"020_vault", vaultSQL},
		{"021_analysis_jobs_trace_id", analysisJobsTraceIDSQL},
		{"022_gpu_bandwidth", gpuBandwidthSQL},
		{"023_gpu_calc_v2", gpuCalcV2SQL},
		{"025_gpu_calc_v4", gpuCalcV4SQL},
		{"026_gpu_calc_v41", gpuCalcV41SQL},
		{"027_gpu_calc_v5", gpuCalcV5SQL},
		{"028_vault_shared_models", vaultSharedModelsSQL},
		{"029_roles_two", rolesTwoSQL},
		{"030_consistency_reports", consistencyReportsSQL},
		{"031_calibration_runs", calibrationRunsSQL},
		{"032_estimation_guide", estimationGuideSQL},
		{"033_calibration_usage", calibrationUsageSQL},
		{"034_sirin_documents", sirinDocumentsSQL},
		{"035_access_audit", accessAuditSQL},
		{"036_consistency_quality", consistencyQualitySQL},
		{"037_prd_digest_hash_idx", prdDigestHashIdxSQL},
		{"038_llm_cache", llmCacheSQL},
		{"039_generation_runs", generationRunsSQL},
		{"040_hermes_runtimes", hermesRuntimesSQL},
		{"041_analysis_presets", analysisPresetsSQL},
		{"042_saved_projects_architect", savedProjectsArchitectSQL},
		{"043_arch_graph_revisions", pgstore.Schema},
		{"044_llm_calls", llmlogstore.Schema},
		{"045_alerts", alertstore.Schema},
		{"046_feedback", feedbackSQL},
		{"047_sirin_user_since", sirinUserSinceSQL},
		{"048_feedback_backlog", feedbackBacklogSQL},
		{"049_user_onboarding", userOnboardingSQL},
		{"050_user_tours", userToursSQL},
		{"051_project_docs_integrations", projectDocsIntegrationsSQL},
		{"052_project_list_scopes", projectListScopesSQL},
		{"053_llm_calls_attribution", llmlogstore.AttributionSchema},
		{"054_finops_projects_view", finopsProjectsViewSQL},
		{"055_model_prices", modelPricesSQL},
		{"056_ml_delivery_sources", mlDeliverySourcesSQL},
		{"057_ml_delivery_docs", mlDeliveryDocsSQL},
	}

	for _, m := range migrations {
		if err := run(m.label, m.sql); err != nil {
			return fmt.Errorf("migration %s: %w", m.label, err)
		}
	}

	slog.Info("migrations complete")
	return nil
}

// modelPricesSQL — цены моделей, заданные администратором (FinOps B5). Они
// перекрывают встроенную таблицу и AI_PRICING_JSON; удаление строки
// возвращает цену из них.
const modelPricesSQL = `
CREATE TABLE IF NOT EXISTS model_prices (
    model                TEXT PRIMARY KEY,
    prompt_usd_per_m     DOUBLE PRECISION NOT NULL CHECK (prompt_usd_per_m >= 0),
    completion_usd_per_m DOUBLE PRECISION NOT NULL CHECK (completion_usd_per_m >= 0),
    updated_by           TEXT NOT NULL DEFAULT '',
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
`

// finopsProjectsViewSQL — названия проектов для дашборда FinOps в Grafana.
// Роль grafana_ro читает только id и название через представление, без
// доступа к saved_projects (там PRD и результаты). Права выдаются, если роль
// уже создана; иначе их выдаёт wizard наблюдаемости.
const finopsProjectsViewSQL = `
CREATE OR REPLACE VIEW finops_projects AS
SELECT id::text AS project_id, COALESCE(NULLIF(title, ''), id::text) AS project_name FROM saved_projects;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'grafana_ro') THEN
        GRANT SELECT ON finops_projects TO grafana_ro;
    END IF;
END $$;
`

// analysisJobsTraceIDSQL — аддитивная миграция: OTel trace последней попытки
// выполнения job (переход «job → трейс» из UI мониторинга). Идемпотентна.
const analysisJobsTraceIDSQL = `
ALTER TABLE analysis_jobs ADD COLUMN IF NOT EXISTS trace_id TEXT NOT NULL DEFAULT '';
`

const taskExtrasSQL = `
CREATE TABLE IF NOT EXISTS task_dod_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL REFERENCES normative_tasks(id) ON DELETE CASCADE,
    item_number INT NOT NULL,
    description TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_task_dod_items_task_id ON task_dod_items(task_id);
CREATE TABLE IF NOT EXISTS task_dor_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL REFERENCES normative_tasks(id) ON DELETE CASCADE,
    item_number INT NOT NULL,
    description TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_task_dor_items_task_id ON task_dor_items(task_id);
`

const agentSessionsSQL = `
CREATE TABLE IF NOT EXISTS agent_sessions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at  TIMESTAMPTZ DEFAULT now(),
    updated_at  TIMESTAMPTZ DEFAULT now()
);
CREATE TABLE IF NOT EXISTS agent_messages (
    id           BIGSERIAL PRIMARY KEY,
    session_id   UUID NOT NULL REFERENCES agent_sessions(id) ON DELETE CASCADE,
    role         TEXT NOT NULL CHECK (role IN ('user', 'assistant', 'tool')),
    content      TEXT NOT NULL DEFAULT '',
    tool_calls   JSONB,
    tool_result  TEXT,
    model        TEXT NOT NULL DEFAULT '',
    tokens_in    INT NOT NULL DEFAULT 0,
    tokens_out   INT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_agent_messages_session_id ON agent_messages(session_id);
CREATE INDEX IF NOT EXISTS idx_agent_messages_created_at ON agent_messages(created_at);
CREATE INDEX IF NOT EXISTS idx_agent_sessions_updated_at ON agent_sessions(updated_at);
`

const agentThreadConfigSQL = `
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS title TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS user_id TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS provider TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS model TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS skill_names JSONB NOT NULL DEFAULT '[]';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS mcp_names JSONB NOT NULL DEFAULT '[]';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS claude_md_paths JSONB NOT NULL DEFAULT '[]';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS project_ids JSONB NOT NULL DEFAULT '[]';
CREATE INDEX IF NOT EXISTS idx_agent_sessions_user_id ON agent_sessions(user_id);
`

const frictionConfigSQL = `
CREATE TABLE IF NOT EXISTS friction_config (
    id BIGSERIAL PRIMARY KEY,
    config_json JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- NOTE: initial insert uses '{}'; LoadConfig falls back to DefaultFrictionConfig if domains are empty.
INSERT INTO friction_config (config_json, updated_at)
VALUES ('{}'::jsonb, NOW())
ON CONFLICT DO NOTHING;
`

const gpuCalcSQL = `
CREATE TABLE IF NOT EXISTS gpu_models (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT UNIQUE NOT NULL,
    params BIGINT NOT NULL,
    layers INTEGER NOT NULL,
    kv_heads INTEGER NOT NULL,
    head_dim INTEGER NOT NULL,
    url TEXT NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS gpu_hardware (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT UNIQUE NOT NULL,
    vram_gb REAL NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);
INSERT INTO gpu_models (name, params, layers, kv_heads, head_dim, url) VALUES
    ('qwen2.5-32b', 32500000000, 64, 8, 128, 'Qwen/Qwen2.5-32B'),
    ('llama3-8b',    8000000000, 32, 8, 128, 'meta-llama/Llama-3-8B'),
    ('mistral-7b',   7200000000, 32, 8, 128, 'mistralai/Mistral-7B-v0.1')
ON CONFLICT (name) DO NOTHING;
INSERT INTO gpu_hardware (name, vram_gb) VALUES
    ('1x RTX 3090/4090 (24GB)', 24.0),
    ('1x A6000 / L40S (48GB)', 48.0),
    ('1x A100/H100 (80GB)',    80.0)
ON CONFLICT (name) DO NOTHING;
`

// vaultSQL — per-user защищённое хранилище API-ключей (см. internal/vault).
// owner_email=” — sentinel глобального системного ключа.
const vaultSQL = `
CREATE TABLE IF NOT EXISTS vault_secrets (
    owner_email TEXT        NOT NULL DEFAULT '',
    provider    TEXT        NOT NULL,
    ciphertext  BYTEA       NOT NULL,
    nonce       BYTEA       NOT NULL,
    kek_version INT         NOT NULL DEFAULT 1,
    last4       TEXT        NOT NULL DEFAULT '',
    model       TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (owner_email, provider)
);
CREATE INDEX IF NOT EXISTS idx_vault_secrets_provider ON vault_secrets(provider);
CREATE TABLE IF NOT EXISTS vault_audit (
    id          BIGSERIAL PRIMARY KEY,
    actor_email TEXT        NOT NULL,
    action      TEXT        NOT NULL CHECK (action IN ('set','delete','admin_delete')),
    owner_email TEXT        NOT NULL DEFAULT '',
    provider    TEXT        NOT NULL DEFAULT '',
    detail      TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_vault_audit_created_at ON vault_audit(created_at DESC);
`

// vaultSharedModelsSQL — общие модели с ключами их владельцев (Sponsored/Team Keys).
// PK переезжает на (owner_email, provider, model): один владелец может держать
// несколько моделей одного провайдера (например, openrouter/free и
// openrouter/anthropic/claude-opus-5 у админа). `shared=true` + частичный
// unique index гарантируют: каждой общей модели соответствует ровно один ключ
// — поэтому запрос `provider/model` однозначно резолвится в ключ владельца.
const vaultSharedModelsSQL = `
ALTER TABLE vault_secrets DROP CONSTRAINT IF EXISTS vault_secrets_pkey;
ALTER TABLE vault_secrets ADD PRIMARY KEY (owner_email, provider, model);
ALTER TABLE vault_secrets ADD COLUMN IF NOT EXISTS shared BOOL NOT NULL DEFAULT false;
CREATE UNIQUE INDEX IF NOT EXISTS idx_vault_shared_unique
    ON vault_secrets (provider, model) WHERE shared;
ALTER TABLE vault_audit DROP CONSTRAINT IF EXISTS vault_audit_action_check;
ALTER TABLE vault_audit ADD CONSTRAINT vault_audit_action_check
    CHECK (action IN ('set','delete','admin_delete','share','unshare','rotate','system_default','user_default'));
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS model_owner TEXT NOT NULL DEFAULT '';
ALTER TABLE app_users ADD COLUMN IF NOT EXISTS default_model TEXT NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS app_settings (
    key TEXT PRIMARY KEY,
    value JSONB NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
`

// rolesTwoSQL — схлопывание ролей до двух: developer + admin.
// Все существующие не-админы становятся developer; CHECK и DEFAULT сужаются.
// Порядок важен: сначала снимаем старый CHECK (иначе UPDATE отвергается
// ограничением — SQLSTATE 23514, сервер стартует без БД), потом UPDATE,
// потом новый CHECK.
const rolesTwoSQL = `
ALTER TABLE app_users DROP CONSTRAINT IF EXISTS app_users_role_check;
UPDATE app_users SET role = 'developer' WHERE role NOT IN ('developer', 'admin');
ALTER TABLE app_users ALTER COLUMN role SET DEFAULT 'developer';
ALTER TABLE app_users ADD CONSTRAINT app_users_role_check CHECK (role IN ('developer', 'admin'));
`

// accessAuditSQL — управление доступами: отметка первого входа
// (NULL = «ожидает регистрации», белый список добавляет записи заранее)
// и журнал смены ролей. Идемпотентна.
const accessAuditSQL = `
ALTER TABLE app_users ADD COLUMN IF NOT EXISTS last_login_at TIMESTAMPTZ;
CREATE TABLE IF NOT EXISTS role_audit (
    id BIGSERIAL PRIMARY KEY,
    actor TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL DEFAULT '',
    old_role TEXT NOT NULL DEFAULT '',
    new_role TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_role_audit_created ON role_audit (created_at DESC);
`

/// calibrationRunsSQL — прогоны калибровки Hermes (ADR-031): экспертная оценка
// из «Доли» (CSV), сравнение с WBS проекта, отчёт и уроки Hermes.
const calibrationRunsSQL = `
CREATE TABLE IF NOT EXISTS calibration_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id TEXT NOT NULL,
    author TEXT NOT NULL DEFAULT '',
    file_name TEXT NOT NULL DEFAULT '',
    expert_project_name TEXT NOT NULL DEFAULT '',
    track TEXT NOT NULL DEFAULT 'full',
    expert JSONB NOT NULL DEFAULT '[]',
    comparison JSONB NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'compared',
    job_id TEXT NOT NULL DEFAULT '',
    report TEXT NOT NULL DEFAULT '',
    lessons JSONB NOT NULL DEFAULT '[]',
    skill_changes TEXT NOT NULL DEFAULT '',
    error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_calibration_runs_project
    ON calibration_runs (project_id, created_at DESC);
`

// hermesRuntimesSQL — личные рантаймы Hermes (ADR-045): подписка и модель
// пользователя; токены — в его профиле на томе Hermes, не здесь.
const hermesRuntimesSQL = `
CREATE TABLE IF NOT EXISTS hermes_runtimes (
    email TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    model TEXT NOT NULL,
    profile TEXT NOT NULL,
    connected_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
`

// analysisPresetsSQL — пресеты моделей для запуска анализа (ADR-046): слот
// ('rnd' | 'mvp' | 'prod') → провайдер + модель. Настраивает админ, видят все.
const analysisPresetsSQL = `
CREATE TABLE IF NOT EXISTS analysis_presets (
    slot TEXT PRIMARY KEY,
    provider TEXT NOT NULL,
    model TEXT NOT NULL,
    updated_by TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
`

// feedbackSQL — обращения пользователей «Обратная связь» (ADR-047): тип,
// текст, страница и проект, скриншот (PNG/JPEG, ограничен по размеру),
// статус обработки админом.
const feedbackSQL = `
CREATE TABLE IF NOT EXISTS feedback (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    author TEXT NOT NULL,
    kind TEXT NOT NULL,
    text TEXT NOT NULL,
    page TEXT NOT NULL DEFAULT '',
    project_id TEXT NOT NULL DEFAULT '',
    project_title TEXT NOT NULL DEFAULT '',
    screenshot BYTEA,
    screenshot_type TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'new',
    admin_note TEXT NOT NULL DEFAULT '',
    updated_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS feedback_status_created_idx ON feedback (status, created_at DESC);
`

// userOnboardingSQL — прежняя отметка общего тура. Миграция 049 уже применена
// на стендах, поэтому её имя и SQL нельзя переиспользовать для новой таблицы.
const userOnboardingSQL = `
CREATE TABLE IF NOT EXISTS user_onboarding (
    email TEXT PRIMARY KEY,
    version INT NOT NULL,
    completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
`

// userToursSQL — общий тур первого входа (tour = 'intro') и туры разделов.
// Переносим старую отметку, чтобы уже обученные пользователи не проходили
// общий тур повторно после обновления.
const userToursSQL = `
CREATE TABLE IF NOT EXISTS user_tours (
    email TEXT NOT NULL,
    tour TEXT NOT NULL,
    version INT NOT NULL,
    completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (email, tour)
);
INSERT INTO user_tours (email, tour, version, completed_at)
SELECT email, 'intro', version, completed_at FROM user_onboarding
ON CONFLICT (email, tour) DO UPDATE SET
    version = GREATEST(user_tours.version, EXCLUDED.version),
    completed_at = GREATEST(user_tours.completed_at, EXCLUDED.completed_at);
`

// feedbackBacklogSQL — обращения как бэклог (ADR-048): раздел продукта,
// приоритет и исполнитель для сортировки входящих. Статус «backlog» —
// принято в бэклог; «new» — входящие, ждут сортировки.
const feedbackBacklogSQL = `
ALTER TABLE feedback ADD COLUMN IF NOT EXISTS area TEXT NOT NULL DEFAULT '';
ALTER TABLE feedback ADD COLUMN IF NOT EXISTS priority TEXT NOT NULL DEFAULT '';
ALTER TABLE feedback ADD COLUMN IF NOT EXISTS assignee TEXT NOT NULL DEFAULT '';
`

// sirinUserSinceSQL — личная дата отсечки синхронизации «Из Сирин»: у
// пользователя список и «Обновить» работают с его даты, а не с общей
// SIRIN_SYNC_SINCE (ADR-035).
const sirinUserSinceSQL = `
CREATE TABLE IF NOT EXISTS sirin_user_since (
    email TEXT PRIMARY KEY,
    since DATE NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
`

// sirinDocumentsSQL — PRD, синхронизированные из Сирин (SalesWiki): текст и
// ревизия; пользователь выбирает их на стартовом экране (ADR-035).
const sirinDocumentsSQL = `
CREATE TABLE IF NOT EXISTS sirin_documents (
    document_id TEXT PRIMARY KEY,
    title TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL DEFAULT '',
    text TEXT NOT NULL DEFAULT '',
    revision INT NOT NULL DEFAULT 0,
    revision_id TEXT NOT NULL DEFAULT '',
    doc_updated_at TIMESTAMPTZ NOT NULL,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sirin_documents_updated ON sirin_documents (doc_updated_at DESC);
`

// calibrationUsageSQL — токены, потраченные Hermes на анализ прогона калибровки.
const calibrationUsageSQL = `
ALTER TABLE calibration_runs ADD COLUMN IF NOT EXISTS usage JSONB NOT NULL DEFAULT '{}';
`

// estimationGuideSQL — руководство по оценке для Hermes (ADR-032): версии
// (каждая — полный набор правил, откат = новая версия) и предложения
// калибровки, которые принимает или отклоняет человек.
const estimationGuideSQL = `
CREATE TABLE IF NOT EXISTS estimation_guide_versions (
    version INT PRIMARY KEY,
    guide JSONB NOT NULL,
    author TEXT NOT NULL DEFAULT '',
    comment TEXT NOT NULL DEFAULT '',
    run_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS calibration_proposals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id UUID NOT NULL REFERENCES calibration_runs(id) ON DELETE CASCADE,
    seq INT NOT NULL DEFAULT 0,
    action TEXT NOT NULL,
    rule_id TEXT NOT NULL DEFAULT '',
    section TEXT NOT NULL DEFAULT '',
    text TEXT NOT NULL DEFAULT '',
    evidence TEXT NOT NULL DEFAULT '',
    confidence TEXT NOT NULL DEFAULT 'low',
    base_text TEXT NOT NULL DEFAULT '',
    base_version INT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'pending',
    decided_by TEXT NOT NULL DEFAULT '',
    decided_at TIMESTAMPTZ,
    decision_note TEXT NOT NULL DEFAULT '',
    applied_version INT NOT NULL DEFAULT 0,
    applied_text TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_calibration_proposals_run
    ON calibration_proposals (run_id, seq);
`

// consistencyReportsSQL — история отчётов консистентности артефактов
// (метрика дрейфа): скор, вердикт и находки JSONB по проекту.
const consistencyReportsSQL = `
CREATE TABLE IF NOT EXISTS consistency_reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id TEXT NOT NULL DEFAULT '',
    score INT NOT NULL DEFAULT 0,
    verdict TEXT NOT NULL DEFAULT '',
    findings JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_consistency_reports_project
    ON consistency_reports (project_id, created_at DESC);
`

// consistencyQualitySQL — аддитивная миграция: мера качества Q (ADR-039)
// рядом со скором консистентности. Идемпотентна.
const consistencyQualitySQL = `
ALTER TABLE consistency_reports ADD COLUMN IF NOT EXISTS quality JSONB;
`

// llmCacheSQL — кэш ответов LLM генерации артефактов (ADR-042): ключ —
// sha256 маршрута, промпта и параметров. Идемпотентна.
const llmCacheSQL = `
CREATE TABLE IF NOT EXISTS llm_cache (
    key TEXT PRIMARY KEY,
    purpose TEXT NOT NULL DEFAULT '',
    model TEXT NOT NULL DEFAULT '',
    response TEXT NOT NULL,
    prompt_tokens INT NOT NULL DEFAULT 0,
    completion_tokens INT NOT NULL DEFAULT 0,
    hits INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_hit_at TIMESTAMPTZ
);
`

// generationRunsSQL — история генераций проекта (ADR-042): отпечаток вводных,
// снимок артефактов и мера качества — для дрейфа между прогонами. Идемпотентна.
const generationRunsSQL = `
CREATE TABLE IF NOT EXISTS generation_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    fresh BOOLEAN NOT NULL DEFAULT FALSE,
    fingerprint JSONB NOT NULL DEFAULT '{}',
    artifacts JSONB NOT NULL DEFAULT '{}',
    quality JSONB,
    drift_prev JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_generation_runs_project
    ON generation_runs (project_id, created_at DESC);
`

// prdDigestHashIdxSQL — поиск сохранённого сжатия PRD по хэшу (ADR-040)
// без полного прохода по saved_projects.result. Идемпотентна.
const prdDigestHashIdxSQL = `
CREATE INDEX IF NOT EXISTS idx_saved_projects_prd_digest_hash
    ON saved_projects ((result->'requirementsDigest'->>'hash'));
`

const gpuCalcDefaultsSQL = `
ALTER TABLE gpu_models ADD COLUMN IF NOT EXISTS default_rps REAL DEFAULT 10;
ALTER TABLE gpu_models ADD COLUMN IF NOT EXISTS default_latency REAL DEFAULT 0.5;
ALTER TABLE gpu_models ADD COLUMN IF NOT EXISTS default_context_len INTEGER DEFAULT 8192;
`

// gpuBandwidthSQL — пропускная способность памяти GPU (ГБ/с) для throughput-модели
// калькулятора (ТЗ п.3). 1000 ГБ/с — консервативный дефолт (уровень RTX 3090).
const gpuBandwidthSQL = `
ALTER TABLE gpu_hardware ADD COLUMN IF NOT EXISTS bandwidth_gb_s REAL DEFAULT 1000;
`

// gpuCalcV2SQL — физическая модель калькулятора (ТЗ v2): TFLOPS для префилла
// (TTFT) + исправление bandwidth существующих строк (A100 считалась как
// 1000 ГБ/с из-за дефолта миграции 010 — занижение вдвое). Идемпотентна.
const gpuCalcV2SQL = `
ALTER TABLE gpu_hardware
    ADD COLUMN IF NOT EXISTS tflops_fp16 NUMERIC(10, 2) NOT NULL DEFAULT 312.0,
    ADD COLUMN IF NOT EXISTS tflops_fp8  NUMERIC(10, 2) NOT NULL DEFAULT 0.0;

UPDATE gpu_hardware SET bandwidth_gb_s = 2039.0, tflops_fp16 = 312.0, tflops_fp8 = 0.0
WHERE (name ILIKE '%A100%') AND (bandwidth_gb_s IS NULL OR bandwidth_gb_s <= 1000.0);
UPDATE gpu_hardware SET bandwidth_gb_s = 3350.0, tflops_fp16 = 989.0, tflops_fp8 = 1978.0
WHERE (name ILIKE '%H100%') AND (bandwidth_gb_s IS NULL OR bandwidth_gb_s <= 1000.0);
UPDATE gpu_hardware SET bandwidth_gb_s = 864.0, tflops_fp16 = 366.0, tflops_fp8 = 733.0
WHERE name ILIKE '%L40S%';
UPDATE gpu_hardware SET bandwidth_gb_s = 1008.0, tflops_fp16 = 165.0, tflops_fp8 = 330.0
WHERE name ILIKE '%4090%';
UPDATE gpu_hardware SET bandwidth_gb_s = 1000.0 WHERE bandwidth_gb_s IS NULL;
ALTER TABLE gpu_hardware ALTER COLUMN bandwidth_gb_s SET NOT NULL;
ALTER TABLE gpu_hardware ALTER COLUMN bandwidth_gb_s SET DEFAULT 2039.0;
`

// gpuCalcV4SQL — архитектурные параметры модели для корректного KV/TTFT:
// sliding_window + full_attn_layers (SWA: Gemma), active_params (MoE: Qwen-A3B),
// mla_kv_per_token (MLA: DeepSeek). 0 = dense с полным вниманием.
const gpuCalcV4SQL = `
ALTER TABLE gpu_models
    ADD COLUMN IF NOT EXISTS sliding_window    INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS full_attn_layers  INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS active_params     BIGINT  NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS mla_kv_per_token  INTEGER NOT NULL DEFAULT 0;
`

// gpuCalcV41SQL — MoE-модель decode-трафика: доля затронутых экспертов
// зависит от батча (top-k из E); shared_params — не-экспертная часть весов.
const gpuCalcV41SQL = `
ALTER TABLE gpu_models
    ADD COLUMN IF NOT EXISTS num_experts      INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS experts_per_tok  INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS shared_params    BIGINT  NOT NULL DEFAULT 0;
`

// gpuCalcV5SQL — рекуррентное состояние линейных слоёв (GatedDeltaNet/Mamba):
// элементов на слой на последовательность; константа — не растёт с контекстом.
// 0 = состояние не моделируется (поведение v4.3 + warning в ответе).
const gpuCalcV5SQL = `
ALTER TABLE gpu_models
    ADD COLUMN IF NOT EXISTS linear_state_per_layer INTEGER NOT NULL DEFAULT 0;
`

const savedProjectsSQL = `
CREATE TABLE IF NOT EXISTS saved_projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    author TEXT NOT NULL DEFAULT '',
    requirements TEXT NOT NULL DEFAULT '',
    result JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now()
);
`

const savedProjectsTitleSQL = `
ALTER TABLE saved_projects ADD COLUMN IF NOT EXISTS title TEXT NOT NULL DEFAULT '';
`

// savedProjectsArchitectSQL — имя архитектора проекта (поле на старте анализа);
// author — email из авторизации, при выключенной авторизации пуст.
const savedProjectsArchitectSQL = `
ALTER TABLE saved_projects ADD COLUMN IF NOT EXISTS architect TEXT NOT NULL DEFAULT '';
`

// projectListScopesSQL хранит архив проекта и личное избранное. Архив —
// свойство проекта, избранное — свойство конкретного пользователя.
const projectListScopesSQL = `
ALTER TABLE saved_projects ADD COLUMN IF NOT EXISTS archived_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_saved_projects_active_updated
    ON saved_projects (updated_at DESC) WHERE archived_at IS NULL;
CREATE TABLE IF NOT EXISTS project_favorites (
    project_id UUID NOT NULL REFERENCES saved_projects(id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, email)
);
CREATE INDEX IF NOT EXISTS idx_project_favorites_email ON project_favorites (email, created_at DESC);
`

// projectDocsIntegrationsSQL — связь проекта ArcSpace с публикуемым репозиторием
// документации. ArcSpace хранит только идентификаторы и контрольную сумму
// источника; содержимое документации остаётся проекцией данных проекта.
const projectDocsIntegrationsSQL = `
CREATE TABLE IF NOT EXISTS project_docs_integrations (
    project_id UUID PRIMARY KEY REFERENCES saved_projects(id) ON DELETE CASCADE,
    gitlab_group_id BIGINT NOT NULL,
    gitlab_group_path TEXT NOT NULL,
    gitlab_project_id BIGINT NOT NULL,
    gitlab_project_path TEXT NOT NULL,
    gitlab_project_url TEXT NOT NULL DEFAULT '',
    pages_url TEXT NOT NULL DEFAULT '',
    last_source_digest TEXT NOT NULL DEFAULT '',
    last_gitlab_commit TEXT NOT NULL DEFAULT '',
    last_mr_url TEXT NOT NULL DEFAULT '',
    last_synced_at TIMESTAMPTZ,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
`

// mlDeliverySourcesSQL — тексты источников ML Delivery (тред Rocket Chat). Отдельно от
// saved_projects.result, чтобы длинные треды не раздували список проектов.
const mlDeliverySourcesSQL = `
CREATE TABLE IF NOT EXISTS ml_delivery_sources (
    project_id UUID NOT NULL REFERENCES saved_projects(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    ref TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL DEFAULT '',
    messages INT NOT NULL DEFAULT 0,
    fetched_by TEXT NOT NULL DEFAULT '',
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, kind, ref)
);
`

// mlDeliveryDocsSQL — документы ML Delivery проекта (01–08): по строке на документ.
const mlDeliveryDocsSQL = `
CREATE TABLE IF NOT EXISTS ml_delivery_docs (
    project_id UUID NOT NULL REFERENCES saved_projects(id) ON DELETE CASCADE,
    num TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    version INT NOT NULL DEFAULT 1,
    na BOOLEAN NOT NULL DEFAULT FALSE,
    na_reason TEXT NOT NULL DEFAULT '',
    markdown TEXT NOT NULL DEFAULT '',
    tbd JSONB NOT NULL DEFAULT '[]'::jsonb,
    warnings JSONB NOT NULL DEFAULT '[]'::jsonb,
    generated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    edited_by TEXT NOT NULL DEFAULT '',
    edited_at TIMESTAMPTZ,
    PRIMARY KEY (project_id, num)
);
`

const appUsersSQL = `
CREATE TABLE IF NOT EXISTS app_users (
    email      TEXT PRIMARY KEY,
    role       TEXT NOT NULL DEFAULT 'developer' CHECK (role IN ('developer', 'admin')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
`

const analysisJobsSQL = `
CREATE TABLE IF NOT EXISTS analysis_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    type TEXT NOT NULL,
    author TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'queued',
    payload JSONB NOT NULL DEFAULT '{}',
    result JSONB,
    error TEXT,
    project_id UUID,
    project_name TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_analysis_jobs_status ON analysis_jobs(status, created_at);
CREATE INDEX IF NOT EXISTS idx_analysis_jobs_author ON analysis_jobs(author);

CREATE TABLE IF NOT EXISTS analysis_job_events (
    seq BIGSERIAL PRIMARY KEY,
    job_id UUID NOT NULL REFERENCES analysis_jobs(id) ON DELETE CASCADE,
    event TEXT NOT NULL,
    data JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_analysis_job_events_job ON analysis_job_events(job_id, seq);
`
