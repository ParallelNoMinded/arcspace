# ADR-063: Пилот MAI Ship в режиме observe

## Status

Proposed

## Date

2026-12-02

## Author

ArcSpace team

## Context

MR в ArcSpace готовят в основном агенты (Claude Code), проверяет и вливает человек. Нужно понять,
насколько автоматический ревьюер и approver MAI Ship (github.com/crruton/MAI, `docs/SHIP.md`)
совпадают с решениями человека, прежде чем доверять им хоть какую-то часть слияний.

## Decision

- Две недели MAI Ship работает в MR в режиме **observe**: ревьюер пишет находки на строках diff,
  approver — одно решение комментарием и метку `ship::*`. Ship не апрувит, не пушит и не блокирует
  слияние (джобы `allow_failure`, steward выключен).
- Настройки — `.mai-code/ship.yaml`, политика — `.mai-code/approval-policy.yaml` (читаются из target
  branch MR). Джобы подключены `include` в `.gitlab-ci.yml`, образ `ghcr.io/crruton/mai-ship`
  закреплён по SHA.
- Модели через OpenRouter, разные семейства и не Claude: ревьюер — `deepseek-v4.1-flash`, approver —
  `gpt-5.6-luna`. Бюджет — $0.5 на MR, $5 в месяц.
- Бот — токен проекта `mai-ship-approver` с ролью Reporter (комментарии и метки, без push и апрува).
  Переменные CI: `MAI_SHIP_GITLAB_TOKEN`, `MAI_SHIP_BOT_USERNAME`, `SHIP_REVIEWER_*`, `SHIP_APPROVER_*`.

## Consequences

- В MR появляются комментарии и метки Ship; в MR-pipeline — джобы `ship:*` стадии `.post`.
- Через 2 недели — отчёт согласия (`mai-ship report --days 14`). Переход в enforce — только новым ADR.
- Выключить: `MAI_SHIP_DISABLED=true` в переменных CI/CD; удалить — убрать `include` и `.mai-code/`.
- MR в `main` идут из `dev` пачками, поэтому решений за 2 недели будет мало, а MR — крупные
  (почти всегда «нужен человек» по правилу `max_changed_lines`).

## Files Affected

`.gitlab-ci.yml`, `.mai-code/ship.yaml`, `.mai-code/approval-policy.yaml`
