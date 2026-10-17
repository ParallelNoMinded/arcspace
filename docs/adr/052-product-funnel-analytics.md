# ADR-052: Продуктовая аналитика воронки и North Star

**Статус:** Proposed · **Дата:** 2026-10-17 · **Связано:** ADR-039, ADR-042, ADR-047, ADR-051

## Context

Ценность ArcSpace — доверие к архитектуре и оценке, которые уходят на защиту.
При этом неизвестно, сколько проектов доходит до пакета документов, сколько
это занимает и с каким индексом доверия пакет выпущен. Обратная связь
(ADR-047/048) появилась только 14.10, но она отвечает на вопрос «что не так»,
а не «работает ли продукт».

Что уже пишет сервер:

| Этап воронки | Источник | Есть |
|---|---|---|
| PRD загружен, анализ запущен и завершён | `analysis_jobs` (`type`, `author`, `status`, `project_id`, время) | да |
| Проект сохранён | `saved_projects` (`author`, `created_at`) | да |
| Решения архитектора по пробелам | `result.passport.decisions` внутри проекта (`by`, `at`) | да |
| База зафиксирована, предложения приняты | `arch_graph_revisions` (`baseline`, `reason`, время) | да |
| Качество прогона Q и D | `generation_runs.quality`, `drift_prev` | да |
| **Пакет POC / MVP / Prod собран** | собирается в браузере (`frontend/src/services/docPackage.ts`) | **нет** |
| **Экспорт в «Долю»** | CSV в браузере (`wbs-store.ts`) | **нет** |
| Экспорт в GitLab и Estimator | сервер (`gitlab_export.go`) | только результат запроса, без журнала |
| **Индекс доверия и гейт Prod-пакета** | считается во фронтенде (`features/archControl/metrics.ts`: `score`, `gateOpen`) | **нет** |
| Стоимость проекта | `llm_calls` без `project_id` | нет (FinOps B4) |

Выпуск пакета — главное событие продукта, и сервер о нём не знает. Индекс доверия,
который решает выпуск Prod-пакета, сервер тоже не видит: он живёт только в браузере.

## Decision

1. **Не дублировать то, что уже есть.** Этапы из таблиц выше считаются из
   них самих, отдельные события для них не пишутся.
2. **Одна таблица событий** только для того, чего сервер не видит или не
   журналирует:

   ```sql
   CREATE TABLE IF NOT EXISTS product_events (
       id         BIGSERIAL PRIMARY KEY,
       at         TIMESTAMPTZ NOT NULL DEFAULT now(),
       user_email TEXT NOT NULL DEFAULT '',
       project_id TEXT NOT NULL DEFAULT '',
       kind       TEXT NOT NULL,
       props      JSONB NOT NULL DEFAULT '{}'
   );
   CREATE INDEX IF NOT EXISTS idx_product_events_kind_at ON product_events (kind, at DESC);
   CREATE INDEX IF NOT EXISTS idx_product_events_project ON product_events (project_id, at);
   ```

3. **Словарь событий закрытый** (whitelist на сервере, неизвестный `kind` → 400):

   | `kind` | Кто пишет | `props` |
   |---|---|---|
   | `package_built` | клиент, после успешной сборки ZIP | `level` (`poc`/`mvp`/`prod`), `trust` (score), `gate_open`, `q`, `stale_count` |
   | `export_dolya` | клиент, после формирования CSV | `track` (`full`/`ai`), `tasks`, `hours` |
   | `export_gitlab` | сервер, после успешного экспорта | `files` |
   | `export_estimator` | сервер, после успешного экспорта | `tasks` |

   Решения паспорта событием не пишутся: у них уже есть `by` и `at`.

   `user_email` берётся из авторизации на сервере, клиент его не передаёт.
   В `props` нет текста PRD, имён клиентов и содержимого артефактов: только
   счётчики, уровни и оценки.
4. **API:** `POST /api/events` `{projectId, kind, props}` (developer+), отправка
   с клиента best-effort: ошибка не мешает пользователю.
5. **North Star — доля «защищённых с первого раза» Prod-пакетов:** Prod-пакет
   собран (`package_built`, `level=prod`) при открытом гейте доверия (`gate_open`), и в
   течение 14 дней после него у проекта не было новой базы или перегенерации
   «с нуля» (`arch_graph_revisions.baseline`, `generation_runs.fresh`).
   Вспомогательные метрики:
   - медиана времени от первого `analysis_jobs` проекта до первого `package_built`;
   - доля проектов, дошедших до пакета (по уровням);
   - число перегенераций на проект;
   - стоимость проекта, после FinOps B4 (`llm_calls.project_id`).
6. **Где смотреть:** дашборд «Продукт» в Grafana поверх `product_events` и
   существующих таблиц (`GRANT SELECT` для `grafana_ro`, ADR-051), без
   отдельного экрана в ArcSpace на первом шаге.

## Consequences

- Значения доверия в `package_built` присылает клиент, их нельзя считать
  проверенными. Когда оценка доверия переедет на сервер (план, модуль оценки
  доверия, D2/A3), `package_built` будет брать их с сервера.

- Воронку и North Star можно посчитать SQL-запросом без новой инфраструктуры.
  Базовое значение появляется через 2–4 недели после выкладки.
- Клиентские события теряются, если вкладку закрыли сразу после скачивания.
  Для метрики это приемлемо (best-effort), для аудита — нет, и аудитом они не являются.
- Порог «14 дней без новой базы» — допущение. Пересмотреть после первого замера.
- Хранение: события лёгкие, ретеншн не ограничиваем до первого пересмотра.

## Открытые вопросы

- Как отличать «переделку» от нормальной новой версии PRD (ADR-043)? Предложение:
  патч PRD переделкой не считается.
- Нужен ли `package_built` для пакетов, собранных при устаревших схемах (⚠)?
  Предложение: писать, а `stale_count` в `props` позволит отфильтровать.

## Files Affected (при реализации)

- `backend/internal/db/pool.go` — миграция `product_events`
- `backend/internal/api/product_events.go` (новый) — обработчик, whitelist, запись
- `backend/cmd/server/routes.go` — `POST /api/events`
- `backend/internal/api/gitlab_export.go` — серверные события экспорта
- `frontend/src/services/docPackage.ts`, `frontend/src/components/wbs/wbs-store.ts` — клиентские события
- `deploy/observability/grafana/dashboards/arcspace-product.json` (новый), `scripts/observability-wizard.sh` — GRANT
