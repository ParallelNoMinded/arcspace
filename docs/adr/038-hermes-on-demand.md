# ADR-038: Hermes — экспериментальная генерация WBS по кнопке

**Статус:** Accepted · **Дата:** 2026-10-10 · **Связано:** ADR-030 (заменяет режим `WBS_GENERATOR=hermes`)

## Context

По ADR-030 режим `WBS_GENERATOR=hermes` целиком переводил WBS на Hermes: анализ пропускал
встроенный разбор PRD и сам ставил Hermes генерацию WBS, а WBS становилась только для
просмотра. Hermes — экспериментальная функция: генерация долгая и дорогая, качество ещё
калибруется, поэтому основной флоу WBS должен остаться прежним.

## Decision

1. **Основной флоу — как раньше:** анализ всегда строит WBS встроенным конвейером, WBS
   редактируется, «Перегенерировать задачи» работает. Переменная `WBS_GENERATOR` больше
   не используется.
2. **Hermes — только по кнопке** «Сгенерировать через Hermes» рядом с обычными действиями на
   вкладке WBS; кнопка есть, если Hermes настроен (`HERMES_API_URL`, `HERMES_API_KEY`).
   Генерация заменяет WBS проекта (с подтверждением); если она уже идёт (вкладку переоткрыли) —
   вкладка подключается к ней. Автозапуска после анализа нет.
3. **Только просмотр** — лишь при явном `WBS_READONLY=true`, без связи с Hermes.

## Consequences

- Hermes не тратит деньги без явного запроса пользователя.
- WBS, сгенерированная Hermes, тоже редактируется; пометка «Сгенерировано Hermes» над ней остаётся.

## Files Affected

- `backend/internal/api/{hermes,analyze_orchestrator,job_processors,project_router}.go`, тест `wbs_prd_dolya_test.go`, `backend/cmd/server/server.go`
- `frontend/src/components/wbs/{WBSArcspaceActions,WBSEditor}.tsx`, тест `wbs-hermes.test.tsx`
- `docker-compose.yml`, `deploy/hermes/README.md`
