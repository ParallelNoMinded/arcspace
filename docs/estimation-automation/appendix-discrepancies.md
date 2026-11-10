# Расхождения документации и кода

Найдено при изучении ArcSpace (по отчётам разведки, `file:line` из них; рантайм не проверялся). Правило: следуем коду, документацию не правим без просьбы.

## Документация и код

1. Роли: `docs/manual/01-entities.md:219,241` и `02-architecture.md:67` описывают четыре роли, в коде две (`auth.go:26-31`, ADR-024).
2. Колонка `vibecoding_hours`: `manual/01-entities.md:111,243`, `08-database.md:39`. В миграции 003 её нет, значение считается `baseHours × 0.125` (`handlers_norms.go:221`).
3. `manual/08-database.md:178`: seed роли «Data Scientist». В коде нет, есть «ML-инженер»; таблица `wbs_roles` Go-кодом не читается.
4. I_corp «поправляет оценку» (`manual/06-tutorial.md:217`, `README.md:34`, `onboarding/tours.ts:201`). По коду только превью на фронте, на часы не влияет.
5. `riskMultiplier` 1.0–2.0 (`manual/06-tutorial.md:212`). В коде clamp [1;5] (`wbs_flat.go:751`), множит только стоимость.
6. `docs/CHANGELOG.md:369,375,383`, `adr/005-wbs-enhancement.md:46–102`: `handlers_wbs_enrich.go`, `applyIcorpToTasks`, `crossReferenceTasksWithNorms` не существуют.
7. ADR-017: состав колонок CSV и «генерация из /api/normative-tasks» не совпадают с `wbs-export.ts:12–16`.
8. Комментарий `wbs_prd_dolya.go:16`: temperature 0.3, код ставит 0 (`:227`).
9. Миграции: `AGENTS.md` и `manual/08-database.md:235-260` ссылаются на `backend/migrations`. Реальный DDL инлайн в `internal/db/pool.go`, метки отличаются.
10. `manual/08-database.md`: живые `wbs_*` таблицы (в коде не используются); нет `generation_runs`, `llm_cache`, `analysis_presets`, `project_favorites`, `consistency_reports`, `calibration_*`, `hermes_runtimes`, `sirin_*`; у `saved_projects` нет `title`, `architect`, `archived_at`.
11. `manual/03` и `05`: `AgentPage`. Файла нет, чат это `AgentDialog` (`DashboardPage.tsx:737`).
12. `project/AGENTS.md`: «adr/ (001-023)», в коде до 060; «deploy/ неактуальные K8s» не совпадает с `deploy/README.md`.
13. Git-правила: корневой `AGENTS.md` (dev → main, без feature-веток) против `project/AGENTS.md` и `project/rules/deploy.md` (`no-jira-*` → MR в main).
14. `workspace/claude/rules/architecture.md`: «chi router, raft-postgres-repository-sdk». В `go.mod` chi нет, код на stdlib.
15. `workspace/mcp/README.md`: MCP-серверы подхватываются при старте сессии. На деле при старте процесса.
16. `skills/READMe.md`: «normative_lookup в Go нет». Builtin есть (`mcp_builtins.go:513`); `wbs_estimate` из `arcspace-core/SKILL.md` в Go нет.
17. ADR-030 (Accepted) заменён ADR-038, `WBS_GENERATOR` удалён.
18. Гейты `POST /api/fcc/providers` (`routes.go:200-203`) дают developer 403, хотя ADR-024 п.3-5 разрешает ему личные ключи.

## Подозрительное в коде (не расхождение с доками, проверить)

- `handlers_norms.go:359`: `req.Category[:3]` паникует при категории короче 3 байт.
- `migrations/002_task_extras.sql:6` и `db/pool.go:243`: FK UUID → `normative_tasks.id`, а в миграции 003 это TEXT.
- `PUT` и `DELETE` проекта не проверяют владельца (`project_handlers.go:367, 431`).
- `guessTaskRole`: ключ `"ml"` (`wbs_roles.go:133`) ловит «HTML», «XML», «YAML».
- Пункты «Консистентность» и «Стабильность» видны developer (`DashboardPage.tsx:306-320`), а `MonitoringPage` рендерится только для admin (`:679`).
- `/api/estimation-guide/rollback` доступен developer (`routes.go:276-277`).

## Дополнительные находки (вторая волна разведки)

- Частичный сбой «В Долю» (`failPushEstimator`, `wbs_flat.go:473`): id проекта «Доли» не сохраняется, повторный push создаст второй проект.
- `/api/estimation-guide/rollback` доступен developer и без проверки роли внутри: разработчик может откатить версию руководства по оценке.
- Выбор базового проекта для патча PRD (`prd_patch.go:133`) не ограничен автором: берётся последний проект по документу среди всех пользователей.
- `diagramsTotal` в сводке проекта захардкожен как 7 (`project_handlers.go`): новый артефакт в счётчик сам не попадёт.
- Параметр `fresh` у `generate-tasks` есть в бэкенде (`project_router.go:214`), фронтенд его не отправляет.

## Найдено при реализации P0

- **Миграции не проходят на пустой БД.** `002_task_extras` ссылается на `normative_tasks`, которой нет (её создаёт Supabase/импорт нормативов). Из-за этого падает и существующий тест `TestProjectTitleRoundTrip` на чистом PostgreSQL. Обход для тестов: создать заглушку `CREATE TABLE normative_tasks (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), title TEXT)` до прогона. Тип `UUID` согласуется с FK в `pool.go:243`; в миграции `003` тип `TEXT`.
- **Тесты `App.navigation.test.tsx` падают на Node v26** (`localStorage` не определён в тестовой среде), 8 из 8 и без моих правок. Нужна версия Node, на которой проект запускается в CI.
- **`gofmt -l` помечает много существующих файлов** (в `pool.go` комментарий `/// calibrationRunsSQL`); в новых файлах замечаний нет.
- **Запрос списка тредов Rocket Chat** первым запуском вернул не JSON при запросе из моего окружения; через `rc_probe.sh` у владельца отвечает корректно (200, `application/json`). Причина первого сбоя не выяснена.
- **Обход проблемы Node v26 для тестов фронта:** запуск с `NODE_OPTIONS="--localstorage-file=<новый файл>"` (файл удалять перед каждым прогоном, иначе сохранённые настройки WBS ломают соседние тесты). С ним проходят `features/mlDelivery`, `components/wbs`, `ProjectList` (47 из 47).
- **`gofmt -w` по всему пакету `internal/api` меняет около 15 чужих файлов**: форматировать только свои файлы.
