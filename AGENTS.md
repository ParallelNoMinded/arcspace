# ArcSpace — правила для агентов

## Git-воркфлоу (обязательно)

В репозитории ровно две ветки, других не создаём:

- **`dev` — рабочая ветка.** Вся разработка идёт только в ней: коммит → `git push origin dev`. Перед работой: `git pull origin dev`.
- **`main` — продакшен.** Код попадает в `main` только через Merge Request `dev` → `main` (`glab mr create --source-branch dev --target-branch main`); с `main` запускается деплой (ручной job `docker-compose-deploy`).
- **НИКОГДА не пушить напрямую в `main`/`master`.** На сервере GitLab прямой push в `main` запрещён для всех (Protected branch: push = No one, merge = Maintainers) — push будет отклонён. Локальный pre-push hook (`scripts/git-hooks/pre-push`) тоже блокирует push на `refs/heads/main` — обходить его не нужно.
- Feature-ветки (`no-jira-*` и т.п.) не создаём; если ветка всё же понадобилась — она живёт до merge в `dev` и сразу удаляется.
- Коммиты: префикс `[NO JIRA]` или `[JIRA-<KEY>]`, описание на русском, в конце строки (summary).
- Merge MR в `main` выполняется только с явного разрешения пользователя (или maintainer'ом).
- Старые ветки удалены 2026-11-04; невлитая работа сохранена тегами `archive/*`.

## Где что лежит

- **Доменный глоссарий** (ubiquitous language: паспорт PRD, пробел, решение ADR-P, база, нормальный/ненормальный дрейф, индекс доверия…) — `frontend/src/features/guide/content/glossary.md`. Используй эти термины в коде, тикетах и обсуждениях; новый термин — сначала туда.
- **Архитектурные решения** — `docs/adr/`, индекс и правила нумерации — `docs/adr/README.md`. Не переоткрывай принятые решения без причины.
- **План развития** — `frontend/src/features/guide/content/backlog.md`.

## Инструменты кодовой базы (Repowise)

MCP-сервер `repowise` поднимается из корня этого репозитория (запись в
`opencode.json`, путь относительный). Индекс собирается локально, без
LLM-вызовов и без API-ключа.

Требуется один раз на машину и на клон:

- `repowise` в PATH: `uv tool install repowise` (нужен Python >= 3.11).
- Собрать индекс: `repowise init --yes --no-prose --no-hook --no-editor-setup
  --no-agents --no-claude-md --no-onboarding -x '.claude/**' -x '.opencode/**'
  -x '.delta/**' -x '.codegraph/**' -x '.theme-backup/**' -x 'workspace/**'
  -x 'template/**' -x 'dist/**' -x 'secrets/**'`.
- Держать индекс свежим: `repowise hook install --no-workspace` — post-commit
  хук, в клон не попадает, ставится каждым разработчиком отдельно. Без него
  индекс устаревает; вручную — `repowise update`.
- Семантический поиск (опционально): нужен запущенный Ollama с моделью
  `embeddinggemma`, затем `repowise reindex --embedder ollama`. Без Ollama
  поиск откатывается на full-text.

Каталог `.repowise/` машинно-локальный и в git не хранится. Если MCP-инструменты
не отвечают, первым делом проверь `repowise doctor` и наличие `.repowise/`.

## Прочее

- **СТРОГО READ ONLY для агентов: `.env` и любые файлы секретов** (`*.env`, `*.env.*`, `secrets/**`, `*.key`, `*.pem`, токены). Агенту ЗАПРЕЩЕНО создавать, изменять, дозаписывать и удалять их содержимое любым инструментом (editor, `Set-Content`, `Add-Content`, перенаправления `>` / `>>`, `echo >` и т.п.). Разрешено только чтение. Любые изменения конфигурации и секретов вносит исключительно пользователь вручную.
- Проектные правила (CHANGELOG, ADR) — см. `.opencode/skills/project-rules/SKILL.md`.
