# ADR-039: Личный рантайм Hermes — своя подписка Claude или ChatGPT

**Статус:** Accepted · **Дата:** 2026-10-10 · **Связано:** ADR-030, ADR-034, ADR-038

## Context

Hermes работал на общем ключе OpenRouter (ADR-034): расходы на генерацию WBS шли с общего
счёта, ключ исчерпывался. Решение: общего рантайма нет — каждый пользователь подключает свою
подписку Claude Pro/Max или ChatGPT Plus/Pro, и его задачи Hermes идут только на неё.

## Decision

1. **Профили Hermes.** Hermes обслуживает несколько профилей на одном сервере
   (`gateway.multiplex_profiles: true`, маршруты `/p/<профиль>/v1/runs`). Профиль пользователя —
   `profiles/u-<sha256(email)[:16]>/` на томе Hermes: `config.yaml` (основной конфиг Hermes с
   моделью подписки, `auth.adopt_external_logins: false`, `skills.external_dirs` → общие навыки),
   `.env` (`API_SERVER_KEY` — HMAC общего ключа от id профиля, хранить не нужно;
   `ARCSPACE_MCP_TOKEN`) и токены подписки. Профиль пишет ArcSpace (том смонтирован в
   `/hermes-data`, `HERMES_DATA_DIR`), атомарно, с владельцем Hermes (uid 10000).
2. **Вход из интерфейса** (личный кабинет — клик по email в шапке):
   - **Claude:** вход OAuth с PKCE, как в Hermes/Claude Code: ссылка на claude.ai → пользователь
     разрешает доступ → вставляет код со страницы Anthropic → ArcSpace обменивает код на токены и
     пишет `.anthropic_oauth.json`;
   - **ChatGPT/Codex:** вход по коду устройства: ArcSpace показывает код и ссылку
     auth.openai.com, опрашивает подтверждение, обменивает и пишет `auth.json`.
   Дальше токены продлевает сам Hermes. ArcSpace хранит только подписку, модель и профиль
   (`hermes_runtimes`), токенов в его базе нет.
3. **Модели по умолчанию:** Claude — `claude-sonnet-4-6`; Codex — `gpt-5.6-terra` (средний уровень
   OpenAI, аналог Sonnet: по прайсу API $2,5/$15 против $3/$15, т.е. меньше расходует лимит;
   младший `gpt-5.6-luna` — класс Haiku, который не справился с генерацией WBS). Модель меняется
   в кабинете; «Проверить» — короткая задача Hermes в профиле.
4. **Запуск.** Генерация WBS и калибровка идут в профиль автора задачи (модель и провайдер из его
   рантайма). Без рантайма — 409 `hermes_runtime_required`, интерфейс открывает личный кабинет.
   Общий профиль Hermes для задач не используется; строка «Hermes» убрана из «Моделей для задач».
5. **Деплой:** `hermes-init` пишет `API_SERVER_KEY` и `ARCSPACE_MCP_TOKEN` в `/opt/data/.env` —
   при включённых профилях Hermes берёт ключ слушателя оттуда, а не из окружения контейнера.
   Для стенда без подписки — `HERMES_RUNTIME_DEV_PROXY=true`: тестовый рантайм через прокси ArcSpace.

## Consequences

- Расходы — на подписках пользователей; общий ключ для Hermes не нужен.
- Условия подписок рассчитаны на личное использование; запросы делает серверный агент от имени
  пользователя — риск ограничения токена со стороны Anthropic/OpenAI.
- Лимиты подписки: генерация большого PRD расходует заметную часть пятичасового лимита.
- Токены подписок лежат в файлах профилей на томе Hermes; том смонтирован в ArcSpace —
  доступ к нему равен доступу к токенам всех подключённых пользователей.

## Files Affected

- `backend/internal/api/hermes_runtime.go`, `hermes_runtime_handler.go` (+ тест), `hermes.go`, `calibration.go`,
  `project_router.go`, `mcp_arcspace.go`, `internal/ai/task_routing.go`, `internal/db/pool.go`, `cmd/server/routes.go`, `go.mod`
- `frontend/src/components/AccountModal.tsx` (+ тест), `Header.tsx`, `services/hermesRuntimeApi.ts`, `services/wbsFlatApi.ts`,
  `components/wbs/WBSArcspaceActions.tsx` (+ тест)
- `deploy/hermes/config.yaml`, `deploy/hermes/README.md`, `docker-compose.yml`
