# ADR-051: Observability — OpenTelemetry + Loki/Tempo/Phoenix/Prometheus/Grafana + вкладка «Мониторинг»

**Status:** Accepted
**Date:** 2026-08-30
**Author:** ArcSpace Team

## Context

Приложение не имело наблюдаемости: логи только в stdout, нет трейсов,
метрик и системных дашбордов. Диагностика «почему не сгенерировалась
диаграмма/API» сводилась к ручному чтению логов. Требовалось:
- полный observability-стек (traces, logs, metrics, LLM-трейсы) с
  ретеншном не более 7 дней в S3 (SeaweedFS);
- отдельная вкладка «Мониторинг» в UI рядом с Архитектура/Агенты/Инструменты/Проекты;
- прод должен работать без изменений (no-op) до явного включения стека.

## Decision

### 1. Backend: пакет `internal/observability`

- **no-op по умолчанию**: трейсы и OTLP-логи активируются только при
  `OTEL_EXPORTER_OTLP_ENDPOINT`. Без переменной — stdout JSON-логи, как раньше;
  никаких сетевых попыток, прод не меняется.
- **TracerProvider + LoggerProvider + MeterProvider** (OTLP → otel-collector;
  метрики — отдельный Prometheus-реестр, не global default).
- **Спаны**: `job.process` (jobs.Manager), `gen_ai.chat` (провайдер LLM,
  OpenInference-атрибуты для Phoenix), `c4.parse` (парсинг ответа модели —
  главная точка диагностики «не сгенерировалось»).
- **Метрики**: `arcspace_http_*`, `arcspace_jobs_*`, `arcspace_ai_*`
  (provider/model/outcome, токены), `arcspace_ai_queue_waiting`.
- **HTTP**: mux оборачивается otelhttp + access-лог + `X-Request-Id`;
  `/metrics` на внутреннем порту `METRICS_ADDR` (наружу не публикуется).
- **Миграция `021_analysis_jobs_trace_id`**: колонка `trace_id` в jobs для
  перехода «job → трейс» из UI.

### 2. Стек: `docker-compose.observability.yml` (opt-in)

Подключение: `docker compose -f docker-compose.yml -f docker-compose.observability.yml up -d`.
Состав: SeaweedFS (S3), otel-collector (OTLP + Envoy ALS), Loki (168h),
Tempo (168h), Prometheus (7d), Grafana (provisioning as code), Phoenix (Arize OSS),
Envoy (внутренний шлюз после oauth2-proxy). Базовый `docker-compose.yml` не меняется —
oauth2-proxy указывает на arcspace напрямую, пока override не применён.

### 3. Дашборды Grafana (as code)

`deploy/observability/grafana/` — datasources (Prometheus/Loki/Tempo с derived
fields trace↔logs) и дашборды: Overview, AI/LLM, Jobs.

### 4. UI: вкладка «Мониторинг»

- `SectionTab` += `"monitoring"`; NavDropdown «Мониторинг» в ряду с остальными.
- Под-табы: **Обзор** (iframe Grafana kiosk), **Jobs** (нативная панель из БД,
  работает и без стека), **LLM** (iframe Phoenix), **Логи** (Grafana Explore).
- Бэкенд: `GET /api/monitoring/status` (доступность стека), `GET /api/admin/jobs/recent`.
- Graceful degradation: без стека показываются empty-states, панель Jobs
  работает всегда (данные из собственной БД приложения).

## Consequences

- «Не сгенерировалось» диагностируется за минуты: Grafana Jobs → failed job →
  лог → Tempo-трейс → Phoenix span модели → `c4.parse`.
- Прод после мержа: no-op (поведение не меняется), панель Jobs полезна сразу.
- Включение стека на проде — осознанное действие одной командой (переносимо).
- Ретеншн: логи/трейсы 7 дней (S3), метрики 7 дней (локальный TSDB).
- Риск: grafana/phoenix на dev-машине без своей аутентификации (anonymous);
  при выносе наружу закрываются oauth2-proxy (path-based) или SSH-туннелем.
