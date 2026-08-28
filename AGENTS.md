# ArcSpace — правила для агентов

## Git-воркфлоу (обязательно)

- **НИКОГДА не пушить напрямую в `main`/`master`.** На сервере GitLab прямой push в `main` запрещён для всех (Protected branch: push = No one, merge = Maintainers) — push в `main` будет отклонён.
- Все изменения доставляются только через: **ветка → коммит → push ветки → Merge Request в `main` → merge**.
- Имена веток: `no-jira-<краткое-описание>` (или `jira-<KEY>-<краткое-описание>` при наличии тикета).
- Коммиты: префикс `[NO JIRA]` или `[JIRA-<KEY>]`, описание на русском, в конце строки (summary).
- Push ветки: `git push -u origin <branch>`.
- MR создаётся через glab/GitLab API: `glab mr create --source-branch <branch> --target-branch main`.
- Локальный pre-push hook (`scripts/git-hooks/pre-push`) блокирует случайный push на `refs/heads/main` — обходить его не нужно.
- Merge MR выполняется только с явного разрешения пользователя (или maintainer'ом).

## Прочее
## Прочее

- **СТРОГО READ ONLY для агентов: `.env` и любые файлы секретов** (`*.env`, `*.env.*`, `secrets/**`, `*.key`, `*.pem`, токены). Агенту ЗАПРЕЩЕНО создавать, изменять, дозаписывать и удалять их содержимое любым инструментом (editor, `Set-Content`, `Add-Content`, перенаправления `>` / `>>`, `echo >` и т.п.). Разрешено только чтение. Любые изменения конфигурации и секретов вносит исключительно пользователь вручную.
- Проектные правила (CHANGELOG, ADR) — см. `.opencode/skills/project-rules/SKILL.md`.

- Проектные правила (CHANGELOG, ADR) — см. `.opencode/skills/project-rules/SKILL.md`.
