# Hermes — генерация WBS для ArcSpace (ADR-030)

Hermes Agent (Nous Research) генерирует WBS проекта по PRD: фазы, эпики, истории
и задачи двух наборов (полная и AI-разработка) с оценкой по нормативам. ArcSpace
ставит задачу через Runs API Hermes, Hermes работает через MCP-сервер ArcSpace
(`/mcp`) и сдаёт результат инструментом `submit_wbs`; ArcSpace проверяет и
показывает его.

**Hermes — экспериментальная функция (ADR-038).** Основной флоу WBS — встроенный конвейер:
анализ строит WBS как раньше, её можно править. Hermes запускается только кнопкой
«Сгенерировать через Hermes» на вкладке WBS (кнопка есть, если Hermes настроен:
`HERMES_API_URL` и `HERMES_API_KEY`) и заменяет WBS проекта своей.

## Что здесь

| Файл | Назначение |
|---|---|
| `config.yaml` | Конфигурация Hermes: модель (OpenRouter, Claude Opus 5.5), MCP-сервер `arcspace`, разрешённые инструменты (только навыки — на чтение, план, поиск по сессиям и MCP), без памяти |
| `skills/arcspace/arcspace-wbs-estimation/SKILL.md` | Навык оценки: порядок работы и общие правила. Ориентиры и уроки — в руководстве по оценке ArcSpace |
| `skills/arcspace/arcspace-wbs-calibration/SKILL.md` | Навык калибровки: разбор расхождений с «Долей» и предложения к руководству |

## Доступ

Генерация WBS через Hermes доступна всем пользователям. Корректировка Hermes — раздел
«Калибровка Hermes» (прогоны, решения по предложениям) и руководство по оценке (версии, откат) —
только администраторам (`ADMIN_EMAILS` / роль admin).

## Переменные окружения

Секреты задаются в `.env` вручную (агенты `.env` не редактируют):

| Переменная | Где | Что |
|---|---|---|
| `HERMES_API_URL` | arcspace | адрес Hermes, по умолчанию в compose — `http://hermes:8642` |
| `HERMES_API_KEY` | arcspace + hermes | общий ключ Runs API: `openssl rand -hex 32` |
| `ARCSPACE_MCP_TOKEN` | arcspace + hermes | доступ Hermes к ArcSpace (MCP-сервер и прокси модели): `openssl rand -hex 32` |
| `HERMES_MODEL` | arcspace | модель, по умолчанию `anthropic/claude-opus-5.5` |
| `HERMES_JOB_MAX_DURATION` | arcspace | лимит задачи генерации, сек (по умолчанию 3600) |
| `WBS_READONLY` | arcspace | `true` — WBS только для просмотра (правки в «Доле»); по умолчанию выключено |

## Личный рантайм (ADR-039)

Общего рантайма нет: каждый пользователь подключает свою подписку в личном кабинете (клик по
своему email в шапке ArcSpace) — **Claude Pro/Max** (вход на claude.ai и вставка кода) или
**ChatGPT Plus/Pro / Codex** (код устройства на auth.openai.com). ArcSpace пишет личный профиль
Hermes `profiles/u-…/` на том Hermes (смонтирован в ArcSpace как `/hermes-data`), Hermes
обслуживает его по `/p/<профиль>/` и сам продлевает токены. Модели по умолчанию:
`claude-sonnet-4-6` и `gpt-5.6-terra`. Без подключённого рантайма кнопка «Сгенерировать через
Hermes» открывает личный кабинет.

Дополнительных переменных не нужно: `HERMES_DATA_DIR` по умолчанию `/hermes-data`, ключи профилей
выводятся из `HERMES_API_KEY`. `hermes-init` при каждом запуске пишет `API_SERVER_KEY` и
`ARCSPACE_MCP_TOKEN` в `/opt/data/.env`: с включёнными профилями Hermes берёт их оттуда.
Для стенда без подписки: `HERMES_RUNTIME_DEV_PROXY=true` — тестовый рантайм через прокси ArcSpace.

## Ключ модели (тестовый рантайм стенда)

Своего ключа OpenRouter у Hermes нет (ADR-034). Модель он вызывает через ArcSpace:
`http://arcspace:8080/hermes-llm/v1` (OpenAI-совместимый прокси, Bearer `ARCSPACE_MCP_TOKEN`).
ArcSpace подставляет глобальный ключ OpenRouter — тот же, что для генерации схем, в порядке:
глобальная запись `openrouter` в хранилище ключей (задаёт админ) → провайдер `openrouter`
в настройках → `OPENROUTER_API_KEY`. Смена ключа в ArcSpace действует сразу, без перезапуска Hermes.

## Запуск (docker compose)

```bash
docker compose --profile hermes up -d
```

**Деплой из CI** (`.gitlab-ci.yml`, компонент docker-compose-deploy): compose запускается без
флагов, поэтому профиль включается в `.env` — переменной `COMPOSE_PROFILES=hermes` (её учитывают
и `docker compose pull`, и `up`). `.env` на сервере при каждом деплое перезаписывается из
CI/CD-переменной `ENV_FILE`, поэтому `COMPOSE_PROFILES` и ключи Hermes добавляются туда.
Каталог `deploy/hermes` CI копирует на сервер сам.

Образ Hermes (~3,2 ГБ) с сервера с Docker Hub не скачивается (таймауты), поэтому он
берётся из Harbor: ручной джоб **`mirror-hermes-image`** (main, стадия build) копирует
`nousresearch/hermes-agent:${HERMES_IMAGE_TAG}` в `harbor.raftds.com/arcspace/hermes-agent`
через skopeo с повторами, а в `ENV_FILE` задаётся
`HERMES_IMAGE=harbor.raftds.com/arcspace/hermes-agent`. Запускать джоб — при первом
включении Hermes и при обновлении версии. `hermes-init` работает на образе
`postgres:18-alpine`, который на сервере уже есть.

`hermes-init` при каждом запуске кладёт в том `hermesdata` `config.yaml` и навыки
`arcspace` из репозитория (перезаписывая). Hermes навыки не меняет: `skills.write_approval: true`
откладывает любую его запись на одобрение, и она не применяется.

Hermes наружу не публикуется: ArcSpace обращается к нему по внутренней сети,
он к ArcSpace — на `http://arcspace:8080/mcp` (снаружи `/mcp` закрыт oauth2-proxy).

## Калибровка (обучение на оценках «Доли», ADR-031)

«Проекты → Калибровка Hermes»: проект + CSV-выгрузка проекта из «Доли». ArcSpace сравнивает
оценки, Hermes по навыку `arcspace-wbs-calibration` разбирает расхождения и сдаёт отчёт
с предложениями к **руководству по оценке** (ADR-032).

Руководство (ориентиры экспертов и уроки) хранит ArcSpace, с версиями. Hermes получает
текущую версию в `get_wbs_task` и указывает её при сдаче WBS — она видна в WBS проекта.
Предложение (добавить / изменить / удалить правило) применяется, только когда человек
принимает его в разделе калибровки (формулировку можно поправить); каждое принятие —
новая версия, на вкладке «Руководство по оценке» — история версий и откат.

## Веб-панель Hermes

Сессии (ход каждой генерации: вызовы инструментов, ответы ArcSpace, исправления
сдачи), навыки, отложенные записи навыков, настройки,
логи и расход токенов. Включается `HERMES_DASHBOARD=1`; порт публикуется только на
`127.0.0.1:9119`. Hermes не поднимает панель без авторизации:

- локально — `HERMES_DASHBOARD_BASIC_AUTH_USERNAME`, `HERMES_DASHBOARD_BASIC_AUTH_PASSWORD`,
  `HERMES_DASHBOARD_BASIC_AUTH_SECRET` (`openssl rand -hex 32`, чтобы сессии переживали рестарт);
- на сервере — вход через GitLab: `HERMES_DASHBOARD_OIDC_ISSUER=https://gitlab.raftds.com`,
  `HERMES_DASHBOARD_OIDC_CLIENT_ID` (приложение OIDC в GitLab).

Консоль Hermes: `docker compose exec hermes hermes`.

## Как это работает

1. «Сгенерировать WBS (Hermes)» в ArcSpace → задача `wbs_hermes` в очереди.
2. ArcSpace: `POST /v1/runs` в Hermes (задание с `job_id`), опрос `GET /v1/runs/{id}`.
3. Hermes по навыку `arcspace-wbs-estimation`: `get_wbs_task` (с руководством по оценке и архитектурой проекта) → PRD (`get_prd`) →
   каталог (`search_norms`, `calc_norm_hours`) → `report_progress` → проверка черновика `check_wbs`
   (приёмка и консистентность со схемами проекта, ADR-033) → `submit_wbs` (без `wbs` — сдаётся проверенный черновик).
4. ArcSpace проверяет сдачу (структура, роли, нормативы, оба набора у каждой истории),
   сам назначает id и считает часы по нормативам; ошибки возвращает агенту с путями.
5. При сдаче ArcSpace проверяет консистентность и пишет отчёт в историю проекта («Мониторинг → Консистентность»);
   над WBS — «консистентность N» с замечаниями к WBS в подсказке.
6. Ход работы виден в интерфейсе (сообщения `report_progress`), WBS — после приёмки.

Инструменты MCP работают только для задачи `wbs_hermes` в статусе running.
