# ADR-009: Серверная очередь AI-заданий (job-модель)

**Status:** Accepted
**Date:** 2026-08-03

## Context

Долгие AI-операции (analyze-stream, re-analyze, diagram, WBS-generate) выполнялись
синхронно внутри HTTP-обработчиков: запрос держал соединение до завершения
(до 1800s). Это приводило к:

- таймаутам и разрывам соединения при медленных провайдерах;
- потере результата при закрытии вкладки браузера;
- отсутствию приоритизации и лимитов параллелизма на уровне операций;
- блокировке одного запроса другим (провайдерный семафор на весь процесс).

## Options Considered

1. **In-memory очередь** — простейшая реализация, но результат теряется при
   рестарте сервера, нет персистентности событий, нельзя масштабировать воркеров.
2. **PostgreSQL job-очередь** (выбрано) — таблицы `analysis_jobs` +
   `analysis_job_events`, воркеры с `SELECT ... FOR UPDATE SKIP LOCKED`,
   heartbeat TTL, персистентные события для SSE-реплея.
3. **Внешний брокер (Redis/AMQP)** — избыточен для одной инстанс-архитектуры.

## Decision

Реализован **вариант 2**: серверная очередь AI-заданий в PostgreSQL.

- **Таблица `analysis_jobs`**: id, type, author, status, payload, result, error,
  project_id, project_name, created_at, updated_at. Статусы: `queued → running →
  done/failed/canceled`.
- **Таблица `analysis_job_events`**: seq (BIGSERIAL), job_id, event, data — журнал
  SSE-событий для реплея после переподключения клиента.
- **Пакет `backend/internal/jobs`**: `Store` (интерфейс, реализация `PgStore`) +
  `Manager` (воркеры, подписки, cancel, reclaimer).
- **Все AI-операции переведены на очередь** одновременно (analyze-stream,
  re-analyze, diagram, WBS-generate). Агент-чат (`anthropic_proxy`) НЕ включён —
  он интерактивный и не использует общую очередь.
- **Результат сохраняет сервер**: воркер analyze авто-сохраняет результат в
  `saved_projects` и возвращает `projectId` в done-событии.
- **Worker lease**: `ClaimNext` через `FOR UPDATE SKIP LOCKED`, heartbeat обновляет
  `updated_at`; stale running (по TTL 3 min) переводится в `failed`, повторная
  постановка в очередь не выполняется.
- **Метрики очереди не экспонируются**: счётчик `rejected` в `ai.RequestQueue` остаётся
  внутренним (этап 0 — решение зафиксировано, при необходимости добавить
  экспонирование позже).
- **JSONB-аппенд отклонён**: события пишутся отдельной строкой в
  `analysis_job_events` — чистый INSERT, без конкурентных UPDATE по массиву.
- **Авторизация**: `author` фиксируется в job из контекста запроса;
  GET-статус и SSE-стрим проверяют владельца.
- **Ограничение времени**: per-type таймауты сохранены (AnalyzeTimeout 1800s,
  ReAnalyzeTimeout 1200s, C4Timeout 900s, GenerateTasksTimeout 1800s).

## API

- `POST /api/analyze/stream`, `POST /api/re-analyze`, `POST /api/diagram/{type}`
  — возвращают `202 {jobId, position}` вместо синхронного выполнения.
- `POST /api/projects/{id}/wbs-flat/generate-tasks` — тоже `202 {jobId}`.
- `GET /api/jobs/{id}` — статус/результат.
- `GET /api/jobs/{id}/stream` — SSE: реплей сохранённых событий + live.
- `DELETE /api/jobs/{id}` — отмена (queued — сразу, running — через cancel-контекст).
- При недоступной БД (dbConn == nil) роуты откатываются к синхронным обработчикам.

## Consequences

- Долгие операции переживают закрытие вкладки: результат сохраняется воркером.
- SSE-стрим восстанавливает пропущенные события из БД (реплей по seq).
- Параллелизм воркеров настраивается `AI_JOB_WORKERS` (по умолчанию 4);
  глобальный семафор провайдеров (`AI_QUEUE_CONCURRENCY=8`) остаётся на месте.
- Старые синхронные обработчики (`StreamAnalyzeHandler`, `ReAnalyzeHandler`,
  `DiagramHandler`, `AnalyzeHandler`) сохранены как fallback без БД.

## Files Affected

- `backend/internal/db/supabase.go` — миграция `012_analysis_jobs`.
- `backend/internal/jobs/{store,manager,helpers}.go` — новый пакет.
- `backend/internal/api/{handlers_jobs,handlers_jobs_test,manager_test}.go` —
  хендлеры 202/status/stream/cancel + тесты.
- `backend/internal/api/job_processors.go` — процессоры analyze/reanalyze/
  diagram/wbs + авто-сейв.
- `backend/internal/api/wbs_flat.go` — `GenerateTasks` → `generateTasksCore`.
- `backend/internal/api/project_router.go` — enqueue generate-tasks.
- `backend/cmd/server/{server,routes}.go` — создание/старт Manager, роуты `/api/jobs/`.
- `frontend/src/services/{api,wbsFlatApi}.ts`, `frontend/src/App.tsx` — клиент.
