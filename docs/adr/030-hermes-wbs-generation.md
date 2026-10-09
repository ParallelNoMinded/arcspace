# ADR-030: Генерация WBS агентом Hermes, ArcSpace — просмотр

**Статус:** Accepted · **Дата:** 2026-10-09 · **Связано:** ADR-027, ADR-029

## Context

Оценку ArcSpace нужно приближать к экспертной оценке из «Доли». Встроенный
конвейер — фиксированные промпты: улучшается только ручной правкой. Hermes Agent
(Nous Research) — агент с инструментами, навыками и памятью, который уточняет
свои навыки по опыту. Решено: WBS генерирует Hermes, ArcSpace её проверяет и
показывает, все правки вносятся в «Доле».

## Decision

1. **Hermes — исполнитель задач.** ArcSpace ставит задачу `wbs_hermes` в свою
   очередь; процессор вызывает Runs API Hermes (`POST /v1/runs`, Idempotency-Key =
   job id) и опрашивает статус. Лимит задачи — свой (`HERMES_JOB_MAX_DURATION`,
   по умолчанию час); сборщик зависших задач учитывает лимиты по типам.
2. **MCP-сервер ArcSpace** (`/mcp`, Bearer `ARCSPACE_MCP_TOKEN`, streamable HTTP без
   сессий): `get_wbs_task`, `get_prd` (страницы по символам), `list_norm_categories`,
   `search_norms`, `calc_norm_hours`, `report_progress`, `submit_wbs`. Инструменты
   работают только для running-задачи `wbs_hermes` и только с её проектом.
3. **Единая точка приёма — `submit_wbs`.** Вложенная структура фазы → эпики →
   истории → задачи (`track` full/ai). Проверка: структура, роли из канонического
   списка, нормативы из каталога, у каждой истории задачи обоих наборов. Id назначает
   ArcSpace; часы по нормативам считает тот же код, что и встроенная генерация;
   задачи без норматива — в риски. Ошибки возвращаются агенту с путём до поля.
   WBS и `result.wbsGeneration` (источник, job, модель, заметки, итоги) пишутся атомарно.
4. **Hermes**: Docker-сервис (профиль compose `hermes`), модель Claude Opus 5.5 через
   OpenRouter, разрешены только навыки, память, план, поиск по сессиям и MCP
   `arcspace` (терминал, файлы, браузер, веб выключены). Стартовый навык
   `arcspace-wbs-estimation` собран из промптов встроенной генерации; раздел «Уроки»
   Hermes пополняет сам. Навыки и память — в томе `hermesdata`.
5. **ArcSpace — просмотр.** `WBS_GENERATOR=hermes` включает режим только для
   просмотра (`WBS_READONLY`): PUT wbs-flat отклоняется, в интерфейсе нет правки,
   перетаскивания и решений по рискам; кнопка «Сгенерировать WBS (Hermes)»
   показывает ход работы агента.

## Consequences

- Качество оценки зависит от навыка Hermes, а не от промптов в коде; навык
  меняется со временем — каждая сохранённая WBS хранит источник и модель.
- Следующий шаг — обратная связь: загрузка утверждённой оценки «Доли» (CSV),
  сравнение и передача расхождений Hermes для уточнения навыка.
- Встроенный конвейер остаётся (`WBS_GENERATOR=builtin`).

## Files Affected

- `backend/internal/api/{hermes,mcp_arcspace,wbs_submission}.go`, тесты `hermes_wbs_test.go`;
  `project_router.go`, `job_processors.go`, `internal/jobs/{manager,store}.go`, `cmd/server/{server,routes}.go`
- `frontend/src/services/{wbsConfig,wbsFlatApi}.ts`, `components/wbs/{readonly.ts,WBSEditor,WBSTableView,
  WBSArcspaceActions,PhaseRow,EpicRow,StoryRow,TaskRow}`, `components/NormRiskPanel.tsx`
- `deploy/hermes/*`, `docker-compose.yml`
