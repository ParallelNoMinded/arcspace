![ArcSpace](https://img.shields.io/badge/ArcSpace-AI%20Architect-22c55e?style=flat-square)
![Go](https://img.shields.io/badge/Go-1.25-00ADD8?style=flat-square&logo=go)
![React](https://img.shields.io/badge/React-19-61DAFB?style=flat-square&logo=react)
![License](https://img.shields.io/badge/License-MIT-green?style=flat-square)

# ArcSpace — рабочее пространство системного архитектора

**ArcSpace** превращает PRD в архитектуру проекта, оценку работ и пакет документов для защиты — и показывает, насколько этим артефактам можно доверять: каждый элемент связан с пунктом PRD или решением архитектора, любое изменение видно как нормальный или ненормальный дрейф.

> **Руководство пользователя** — в приложении: кнопка «Руководство» на верхней панели (`/guide`). Сценарии, все разделы и бэклог развития.

---

## ✨ Возможности

| Функция | Описание |
|---|---|
| **Модель архитектуры и 7 схем** | C1, C2, C3, Deploy, ER, контракт API (OpenAPI) и Sequence рисуются кодом из одной модели — согласованы по построению. Платформа (облако, среды, песочница, секреты) — из PRD, не от LLM |
| **Паспорт PRD** | Факты с проверенными цитатами, пробелы с ≥3 альтернативами (влияние на часы, риск, конфликт с PRD), решения архитектора — обязательные ограничения для всех генераций |
| **Контроль архитектуры** | Граф проекта (система, бизнес, причинность), матрица дрейфов, индекс доверия, база и предложения изменений с поштучным принятием, устаревшие схемы, сверка дизайна с кодом (Structurizr DSL, OpenAPI) |
| **Схемы контроля** | Безопасность, наблюдаемость, пайплайны — из графа, каждая мера с источником или пометкой «пробел» |
| **WBS и оценка** | Фазы → эпики → истории → задачи; оценка по нормативам для полной и AI-разработки, обоснование часов, риски без норматива, план обязательных работ по архитектуре, калибровка по эталону и по «Доле», экспорт в «Долю», Estimator, GitLab |
| **Пакеты документов** | POC / MVP / Production: схемы `.puml`+`.svg`, `api.yaml`, WBS `.xlsx`, отчёты |
| **PRD из Сирин** | Загрузка PRD из SalesWiki; новая версия PRD — патч от прошлой |
| **Мониторинг** | Алерты (LLM, задачи, дрейф), журнал LLM-вызовов с версией промпта, задачи генерации, консистентность и стабильность; внешний стек Grafana / Loki / Tempo / Phoenix опционально |
| **Чат и агенты** | Ассистент с инструментами, Skills, MCP; Hermes — экспериментальная генерация WBS на личной подписке |
| **Модели** | Мультипровайдерный роутер, плашки RnD / MVP / Production, ключи и модели по группам задач, кэш генерации, консенсус прогонов для Production |

---

## 🏗 Архитектура

```
Браузер ──▶ oauth2-proxy (GitLab OIDC) ──▶ [Envoy] ──▶ ArcSpace (Go, :8080)
                                                         │   ├─ React SPA (встроен в бинарник)
                                                         │   ├─ очередь задач генерации
                                                         │   └─ /metrics, OTLP (опционально)
                                                         ├──▶ PostgreSQL
                                                         ├──▶ AI-провайдеры (роутер, fallback)
                                                         ├──▶ PlantUML (рендер SVG)
                                                         └──▶ Hermes, Сирин, Estimator, GitLab
```

**Бэкенд** (`/backend`) — Go 1.26. Предметные модули — отдельные пакеты за своими интерфейсами, `internal/api` — адаптеры HTTP и задач.

Предметные пакеты (вынесены из `internal/api`, ADR-068):

| Пакет | Назначение |
|---|---|
| `internal/archmodel` | Единая модель архитектуры: C1–C4, Deploy, ER, sequence, dataflow, HTML-вьюер |
| `internal/gpucalc` | Сайзинг LLM: физика инференса, тарифы, смета, режимы A/B/C, резерв N+1 |
| `internal/platforms` | Справочник площадок: Cloud.ru, Yandex Cloud, on-prem |
| `internal/gitlabx` | Клиент GitLab REST API v4 (экспорт архитектуры) |
| `internal/sirin` | Интеграция с Сирин (SalesWiki/Outline): PRD-документы |
| `internal/hermes` | Агент Hermes: конфиг, клиент Runs API, кеш промпта Claude |
| `internal/wbsapi` | Доменные типы и функции WBS: фазы, эпики, истории, задачи, роли, треки |
| `internal/mldelivery` | ML Delivery Pipeline: документы, проверка, метрики |
| `internal/jobs` | Очередь задач генерации |
| `internal/ai` | Роутер AI-провайдеров и fallback |
| `internal/vault` | Хранилище ключей провайдеров |
| `internal/observability` | OpenTelemetry, логи, метрики |

**Фронтенд** (`/frontend`) — React 19, TypeScript 5.8, Vite 6, Tailwind CSS 4; крупные экраны — модули `src/features/*`, грузятся отдельными чанками.

---

## 🚀 Быстрый старт

### Требования
- Go 1.26+, Node.js 22+, Java 17+ (PlantUML), PostgreSQL 16+
- API-ключ хотя бы одного AI-провайдера

### Docker Compose
```bash
cp .env.example .env   # ключи провайдеров, DATABASE_URL, AUTH_MODE
docker compose up -d   # http://localhost:8080
```

### Разработка
```bash
# Бэкенд
cd backend && go run ./cmd/server          # :8080

# Фронтенд
cd frontend && npm install && npm run dev  # :5173, /api → :8080
```

### Сборка
```bash
cd frontend && npm run build               # dist встраивается в бинарник
cd backend && go build -o arcspace ./cmd/server
```

---

## 🔧 Конфигурация

Все переменные — в [`docs/manual/07-configuration.md`](docs/manual/07-configuration.md). Главное:

```env
DATABASE_URL=postgres://...
AUTH_MODE=dev                     # dev — локально; oidc — за oauth2-proxy (prod)
ADMIN_EMAILS=admin@raftds.com     # администраторы через запятую
# ключи провайдеров: GROQ_API_KEY, OPENROUTER_API_KEY, NVIDIA_API_KEY, ANTHROPIC_API_KEY, …
```

### Роли

| Роль | Доступ |
|---|---|
| `developer` (по умолчанию) | Вся работа над проектами: Архитектура, Чат, Расчёт, Проекты |
| `admin` | Плюс Мониторинг и Администрирование (доступы, подбор моделей, бэклог обращений) |

Идентичность: `X-Forwarded-Email` от oauth2-proxy (prod) или `X-Dev-Email` из Vite-прокси (локально).

---

## 📘 Структура проекта

```
arcspace/
├── backend/
│   ├── cmd/server/            # точка входа, маршруты, встроенные MCP-инструменты
│   └── internal/
│       ├── api/               # HTTP-обработчики, задачи генерации, адаптеры модулей
│       ├── ai/                # роутер провайдеров, очередь, Anthropic-совместимый прокси
│       ├── promptcore/        # единый системный промпт (версия → трейсы и журнал)
│       ├── passport/          # паспорт PRD: факты, пробелы, альтернативы, решения
│       ├── archgraph/         # граф проекта, валидация, дифф ревизий (+ pgstore)
│       ├── views/             # схемы безопасности, наблюдаемости, пайплайнов
│       ├── artifacts/         # зависимости артефактов и устаревание
│       ├── wbsplan/           # обязательные работы по графу, калибровка по эталону
│       ├── codegraph/         # сверка дизайна с кодом (Structurizr DSL, OpenAPI)
│       ├── alerting/          # движок алертов, правила (+ pgstore)
│       ├── llmlog/            # журнал LLM-вызовов (+ pgstore)
│       ├── observability/     # OTel, Prometheus, логи
│       ├── jobs/ db/ auth/ mcp/ plantuml/ vault/ gpucalc/ friction/ config/
├── frontend/src/
│   ├── features/              # archControl, monitoring, proposal, staleness, c3, guide
│   ├── pages/ components/ context/ hooks/ services/
├── deploy/                    # observability (compose-стек), hermes, k8s-манифесты (не используются)
├── docs/                      # manual/, adr/ (48 ADR), api/, CHANGELOG
├── docker-compose.yml         # ArcSpace, PostgreSQL, oauth2-proxy, Hermes
└── docker-compose.observability.yml  # Grafana, Loki, Tempo, Prometheus, Phoenix, otel-collector
```

---

## 📡 API

Полная спецификация — [`docs/api/openapi.yaml`](docs/api/openapi.yaml), интерактивно — `/api/docs`. Основное:

| Endpoint | Описание |
|---|---|
| `POST /api/analyze/stream` | Анализ PRD (задача в очереди, SSE) |
| `POST /api/diagram/{type}` | Генерация / перегенерация схемы |
| `GET/PUT /api/projects/{id}` | Проект |
| `/api/projects/{id}/passport` | Паспорт PRD, решения |
| `/api/projects/{id}/graph` | Граф, находки, ревизии, база, дифф |
| `/api/projects/{id}/views/{kind}` | Схемы контроля |
| `/api/projects/{id}/staleness` | Устаревшие схемы |
| `/api/projects/{id}/model-proposal` | Предложение изменений модели |
| `/api/projects/{id}/wbs-plan` | План работ, эталон, калибровка |
| `/api/projects/{id}/code-model`, `/code-drift` | Сверка с кодом |
| `/api/projects/{id}/wbs-flat` | WBS |
| `/api/monitoring/status`, `/alerts`, `/llm/*` | Мониторинг (admin) |
| `/api/fcc/v1/messages` | Anthropic-совместимый Messages API |

---

## 🧪 Тестирование

```bash
cd backend && go test ./internal/<пакет>/...      # точечно; полный прогон — перед релизом
cd frontend && npx tsc --noEmit && npx vitest run src/features
```

Регрессия конвейера схем на реальных PRD: `backend/internal/api/pipeline_golden_test.go` по папкам `testdata/golden/<проект>/` (`prd.md`, `c2.puml`, `er.puml`, `expect.json`). Новый эталонный PRD — новая папка.

Тесты с БД — при `TEST_DATABASE_URL`.

Линтер и ошибки:

```bash
cd backend && golangci-lint run --timeout 5m   # errcheck, govet, staticcheck, unused — 0 issues
```

Правило: ошибка или логируется, или алертится, или игнорируется осознанно с комментарием `// осознанно игнорируем: <почему>`. Подробнее — `AGENTS.md`, раздел «Ошибки под контролем».

---

## 🚢 Деплой

GitLab CI: сборка образа из `main` → Harbor (`harbor.raftds.com/arcspace/arcspace`) → ручной деплой по SSH через `docker compose` на прод-сервер. Миграции применяются при старте.

Стек наблюдаемости на проде — [`deploy/README.md`](deploy/README.md), раздел 4 (образы из Harbor, Grafana и Phoenix под `/grafana` и `/phoenix` за авторизацией).

---

## 📚 Документация

- **Руководство в приложении** — `/guide` (сценарии, разделы, бэклог)
- [`docs/manual`](docs/manual/README.md) — сущности, архитектура, сервисы, конфигурация, БД
- [`docs/adr`](docs/adr) — архитектурные решения
- [`docs/CHANGELOG.md`](docs/CHANGELOG.md)

---

## 🤝 Участие в разработке

- Ветка `dev` — рабочая, `main` — продакшен (MR `dev` → `main`), коммиты с префиксом задачи (`[NO JIRA] …`).
- Go: `gofmt`, `go vet`, `golangci-lint run` — 0 issues. TypeScript: strict, без `any`.
- Ошибки не глотаем: логируем, алертим или помечаем комментарием `// осознанно игнорируем: <почему>`.
- Код, комментарии в коде на английском или русском по месту, подписи в интерфейсе и схемах — по-русски.

---

## 📄 Лицензия

MIT (файл `LICENSE` в репозиторий пока не добавлен).
