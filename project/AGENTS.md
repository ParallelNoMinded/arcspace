# ArcSpace — правила для агентов

## Стек

- **Backend:** Go 1.25, stdlib `net/http` + `http.ServeMux`, pgx/v5, godotenv. Без фреймворков.
- **Frontend:** React 19 + TypeScript + Vite + Tailwind CSS v4.
- **БД:** PostgreSQL 18 (docker-compose, миграции `backend/migrations`, авто-миграции на старте).
- **AI-провайдеры:** NVIDIA NIM (основной), GitHub Models / OpenRouter / Groq / Ollama / Anthropic (fallback), единый multi-provider router.
- **Auth:** oauth2-proxy + GitLab OIDC (`AUTH_MODE=oidc`), заголовок `X-Auth-Request-Email`.
- **Схемы:** PlantUML (C4-PlantUML), рендер через Java-движок (SVG/PNG).
- **Экспорт:** GitLab REST API v4, Доля (Estimator), PDF/CSV/SVG/PNG/слайды.

## Структура

- `backend/` — Go-сервер (`cmd/server`, `internal/{ai,api,auth,config,db,friction,gpucalc,jobs,mcp,plantuml}`), Dockerfile.
- `frontend/` — React SPA (Vite), собирается в `backend/cmd/server/dist` (embed).
- `skills/` — runtime MCP-скиллы агента (пути зашиты в Dockerfile и Go — **не перемещать**).
- `workspace/` — рабочая директория агентов (FCC/Claude), `WORKDIR` в контейнере.
- `scripts/` — initdb-скрипты БД, git-hooks, plantuml.jar.
- `docs/` — документация: `adr/` (001–023), `manual/`, `api/`, `diagrams/`, `report/`, CHANGELOG.
- `project/` — данная папка: правила агента (`AGENTS.md`, `rules/`) и evals.
- `deploy/` — неактуальные K8s-манифесты (прод работает на docker-compose).

## Правила

- Перед работой над кодом читай файлы из `rules/`: `architecture.md`, `security.md`, `code-style.md`, `infra.md`, `deploy.md`.
- Проектные правила (CHANGELOG, ADR) — см. `../.opencode/skills/project-rules/SKILL.md`.

## Git-воркфлоу (обязательно)

- **НИКОГДА не пушить напрямую в `main`/`master`.** На сервере GitLab прямой push в `main` запрещён для всех (Protected branch: push = No one, merge = Maintainers) — push в `main` будет отклонён.
- Все изменения доставляются только через: **ветка → коммит → push ветки → Merge Request в `main` → merge**.
- Имена веток: `no-jira-<краткое-описание>` (или `jira-<KEY>-<краткое-описание>` при наличии тикета).
- Коммиты: префикс `[NO JIRA]` или `[JIRA-<KEY>]`, описание на русском, в конце строки (summary).
- Push ветки: `git push -u origin <branch>`.
- MR создаётся через glab/GitLab API: `glab mr create --source-branch <branch> --target-branch main`.
- Локальный pre-push hook (`../scripts/git-hooks/pre-push`) блокирует случайный push на `refs/heads/main` — обходить его не нужно.
- Merge MR выполняется только с явного разрешения пользователя (или maintainer'ом).
