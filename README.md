![ArcSpace](https://img.shields.io/badge/ArcSpace-AI%20Architect-22c55e?style=flat-square)
![Go](https://img.shields.io/badge/Go-1.25-00ADD8?style=flat-square&logo=go)
![React](https://img.shields.io/badge/React-19-61DAFB?style=flat-square&logo=react)
![License](https://img.shields.io/badge/License-MIT-green?style=flat-square)

# ArcSpace — AI-инструмент системного архитектора

**ArcSpace** превращает требования на естественном языке в профессиональные C4-диаграммы архитектуры, WBS-сметы, анализ рисков и слайды для презентаций — за секунды.

Напишите _«Сделайте RAG-структуру с семантическим чанкингом и JWT-аутентификацией»_ — получите полную архитектуру с диаграммами, нормативным маппингом задач и сметой.

---

## ✨ Возможности

| Функция | Описание |
|---|---|
| **C4-диаграммы** | Генерация контекстных (C1), контейнерных (C2), компонентных (C3), deployment, sequence, ER и API map-диаграмм в PlantUML (C4-PlantUML) |
| **Multi-Provider AI** | Маршрутизация запросов между NVIDIA NIM, GitHub Models, OpenRouter, Groq, Ollama, Claude — с автоматическим fallback и health-check |
| **WBS-оценка** | Сопоставление технологий архитектуры с нормативным каталогом задач (Supabase/PostgreSQL): базовые часы, коэффициенты vibecoding, DOR/DOD |
| **Анализ рисков** | Выявление технологий вне нормативного каталога, классификация как клиентских рисков, отслеживание статуса |
| **Агентный чат** | Встроенный MCP-хост с файловыми инструментами — чат с AI-агентами, которые читают файлы, ищут по grep и исследуют проект |
| **Anthropic-совместимый API** | Полноценный прокси Messages API — используйте любой OpenAI-совместимый бэкенд с Anthropic SDK |
| **Презентационный режим** | Автоматически сгенерированные слайды архитектурного ревью со сводкой, рисками и рецептом внедрения |
| **Стриминг и Tool Calls** | SSE-стриминг для ответов в реальном времени, multi-round выполнение инструментов, интеграция MCP-скиллов |

---

## 🏗 Архитектура

```
┌──────────────┐     ┌──────────────────┐     ┌──────────────────┐
│   React SPA  │────▶│   Go API Server  │────▶│   AI-провайдеры  │
│  (Vite 6 +   │     │  (net/http, pgx) │     │  (NVIDIA, Groq,  │
│  Tailwind 4) │◀────│   :8080          │◀────│   OpenRouter...) │
└──────────────┘     └──────┬───────────┘     └──────────────────┘
                            │
                    ┌───────┴────────┐
                    │   Supabase DB  │
                    │  (PostgreSQL + │
                    │   pgvector)    │
                    └────────────────┘
```

**Бэкенд** (`/backend`): Go 1.25, чистая архитектура — HTTP-обработчики, AI-роутер, MCP-хост, рендерер PlantUML, клиент Supabase.

**Фронтенд** (`/frontend`): React 19 + TypeScript + Vite 6 + Tailwind CSS v4 — интерактивный редактор диаграмм, панель нормативных задач, агентный чат.

**Диаграммы**: Все диаграммы рендерятся серверно через PlantUML CLI, кэшируются и дебаунсятся на клиенте.

---

## 🚀 Быстрый старт

### Требования
- Go 1.25+
- Node.js 22+
- Docker (опционально)
- API-ключ хотя бы одного AI-провайдера

### Запуск одной командой
```bash
# Клонировать и настроить
cp .env.example .env   # Добавьте свои API-ключи

# Запуск через docker-compose
docker compose up -d
# Открыть http://localhost:8080
```

### Разработка (бэкенд + фронтенд отдельно)
```bash
# Терминал 1: Бэкенд
cd backend
go mod tidy
go run ./cmd/server        # API на :8080

# Терминал 2: Фронтенд
cd frontend
npm install
npm run dev                # UI на :5173 (проксирует /api → :8080)
```

### Сборка для продакшена
```bash
# Сборка фронтенда
cd frontend && npm run build
# Бэкенд собирается и встраивает фронтенд автоматически
cd backend && go build -o arcspace ./cmd/server
```

---

## 🔧 Конфигурация

Создайте `.env` из `.env.example`:

```env
# AI-провайдеры (нужен хотя бы один)
NVIDIA_API_KEY=nvapi-...
GITHUB_MODELS_TOKEN=ghp_...
OPENROUTER_API_KEY=sk-or-v1-...
GROQ_API_KEY=gsk_...
OLLAMA_BASE_URL=http://localhost:11434/v1

# Supabase (опционально — для нормативного каталога)
SUPABASE_URL=https://project.supabase.co
SUPABASE_SERVICE_ROLE_KEY=eyJ...

# Сервер
SERVER_PORT=8080
CORS_ORIGIN=*

# Аутентификация и роли (обязательно)
AUTH_MODE=dev                     # dev — локально; oidc — за oauth2-proxy (prod)
ADMIN_EMAILS=admin@raftds.com     # админы через запятую
```

### Аутентификация и роли

Все API (кроме `/api/health`) требуют аутентификацию. Идентичность задаёт внешний
провайдер заголовком:

| Режим | Заголовок | Кто выставляет |
|---|---|---|
| `AUTH_MODE=oidc` (prod) | `X-Auth-Request-Email` | oauth2-proxy (GitLab OIDC) |
| `AUTH_MODE=dev` (локально) | `X-Dev-Email` | Vite-прокси из `VITE_DEV_EMAIL` |

Роли (иерархия): `viewer` < `architect` (по умолчанию) < `catalog_editor` < `admin`.

| Роль | Доступ |
|---|---|
| `viewer` | Просмотр схем, нормативов, проектов, статусов |
| `architect` | Анализ требований, генерация диаграмм, чат с агентом |
| `catalog_editor` | Правка каталога нормативов и GPU-каталога |
| `admin` | Провайдеры, MCP, скиллы, файловые инструменты, пользователи |

Новые пользователи создаются автоматически с ролью `architect` при первом входе.
Управление ролями: админ через UI или `PATCH /api/admin/users/{email}`.
В prod за OIDC отвечает oauth2-proxy — см. `deploy/oauth2-proxy.yaml` и
`docker-compose.yml` (сервис `oauth2-proxy`, секреты `OAUTH2_CLIENT_ID`,
`OAUTH2_CLIENT_SECRET`, `OAUTH2_COOKIE_SECRET`).

### Маршрутизация AI-провайдеров

| Провайдер | Переменная окружения | Модель по умолчанию |
|---|---|---|
| **Groq** | `GROQ_API_KEY` | `qwen/qwen3.6-27b` |
| **OpenRouter** | `OPENROUTER_API_KEY` | `nvidia/nemotron-3.5-lightning:free` |
| **Together** | `TOGETHER_API_KEY` | `Prism-ML/Ternary-Bonsai-27B` |
| **NVIDIA NIM** | `NVIDIA_API_KEY` | `nvidia/nemotron-3.5-lightning-30b-a3b` |
| **Ollama** | `OLLAMA_BASE_URL` | `qwen2.5-coder:3b` |

Также поддерживаются ключи `CEREBRAS_API_KEY`, `SAMBANOVA_API_KEY`, `HUGGINGFACE_API_KEY`,
`DEEPSEEK_API_KEY`, `MISTRAL_API_KEY`, `GOOGLE_GENERATIVE_AI_API_KEY`, `ANTHROPIC_API_KEY`
и кастомные `CUSTOM_PROVIDER_{1..5}_*`. Роли FCC (`MODEL`, `MODEL_OPUS`, `MODEL_SONNET`,
`MODEL_HAIKU`) резолвятся через `ModelRouter`; роль HAIKU по умолчанию отведена на
бесплатный OpenRouter как резервный маршрут при недоступности Groq.

Роутер автоматически переключается на следующий доступный провайдер при ошибке.

---

## 📘 Структура проекта

```
arcspace/
├── backend/                 # Go-сервер
│   ├── cmd/server/          # Точка входа + маршруты + встроенные MCP-инструменты
│   ├── internal/
│   │   ├── ai/              # AI-роутер, Anthropic-прокси, очередь запросов
│   │   ├── api/             # HTTP-обработчики (по доменам), промпты
│   │   ├── config/          # Конфигурация окружения
│   │   ├── plantuml/        # Рендеринг PlantUML → SVG
│   │   ├── db/              # Клиент Supabase, сессии агентов, vault
│   │   ├── mcp/             # MCP-хост, загрузчик скиллов, хранилище провайдеров
│   │   ├── gpucalc/         # GPU-калькулятор (модели, железо, VRAM)
│   │   └── friction/        # Enterprise Friction Matrix
│   ├── migrations/          # Схемы PostgreSQL
│   └── Dockerfile           # Multi-stage Docker-сборка
│
├── frontend/                # React SPA
│   ├── src/
│   │   ├── components/      # Переиспользуемые UI-компоненты
│   │   ├── context/         # React-контексты (тема, нормы, диаграммы)
│   │   ├── hooks/           # Кастомные хуки (useAnalyze, useNorms и др.)
│   │   ├── pages/           # Страницы (Landing, Analyze, Dashboard, Agent и др.)
│   │   ├── services/        # API-клиент
│   │   ├── utils/           # CSV-экспорт, логгер
│   │   ├── types.ts         # TypeScript-типы
│   │   └── App.tsx          # Корневой компонент
│   └── vite.config.ts
│
├── architecture/            # ADR, C4-диаграммы, архитектурная документация
├── docs/                    # Changelog, доп. документация
├── scripts/                 # Python-утилиты для БД
├── skills/                  # MCP-скиллы
└── docker-compose.yml       # Docker-стек (один сервис)
```

---

## 📡 API

Интерактивная документация API доступна по `/api/docs` (Redoc UI).

| Метод | Endpoint | Описание |
|---|---|---|
| `GET` | `/api/health` | Health check сервера |
| `GET` | `/api/ai/status` | Статусы провайдеров |
| `POST` | `/api/analyze` | Многошаговый анализ (C1→C2→Epics→Stories→Slides) |
| `POST` | `/api/analyze/stream` | Анализ через SSE-стриминг |
| `POST` | `/api/re-analyze` | Перегенерация с маппингом технологий |
| `POST` | `/api/render-puml` | Рендер PlantUML → SVG |
| `POST` | `/api/diagram/{type}` | Генерация C3/deploy/sequence/ER/API по требованию |
| `GET` | `/api/normative-tasks` | Список нормативных задач |
| `POST` | `/api/normative-tasks/create` | Создание нормативной задачи |
| `POST` | `/api/bdd/evaluate` | Оценка BDD-сценария |
| `POST` | `/api/fcc/v1/messages` | Anthropic-совместимый Messages API |
| `GET` | `/api/fcc/v1/models` | Список доступных моделей |
| `GET/POST` | `/api/projects` | CRUD проектов |
| `GET/POST` | `/api/gpu-calc/models` | GPU-калькулятор: модели |
| `GET/POST` | `/api/gpu-calc/gpus` | GPU-калькулятор: железо |
| `POST` | `/api/gpu-calc/calculate` | Расчёт GPU-сайзинга |
| `GET/POST/DELETE` | `/api/agent/sessions` | Агентные сессии CRUD |
| `GET` | `/api/friction-config` | Enterprise Friction Matrix |

Полная OpenAPI-спецификация: [`/api/openapi.yaml`](docs/api/openapi.yaml)

---

## 🧪 Тестирование

```bash
# Бэкенд
cd backend
go test -v -count=1 ./...
go test -v -tags=integration ./internal/ai/   # Интеграционные тесты (нужны API-ключи)

# Фронтенд (линтер)
cd frontend
npm run lint                                    # tsc --noEmit
```

CI запускается на каждый push через GitLab CI: lint-backend, lint-frontend, test-backend, docker-build.

---

## 🛠 Технологический стек

| Слой | Технология |
|---|---|
| **Бэкенд** | Go 1.25, `net/http`, `pgx/v5` (PostgreSQL), `go-openai` |
| **Фронтенд** | React 19, TypeScript 5.8, Vite 6, Tailwind CSS v4, Lucide Icons |
| **База данных** | Supabase (PostgreSQL + pgvector) |
| **Диаграммы** | PlantUML (C4-PlantUML) |
| **AI** | Multi-provider роутер (NVIDIA NIM, GitHub Models, OpenRouter, Groq, Ollama, Claude) |
| **MCP** | Встроенный MCP-хост с JSON-RPC stdio транспортом |
| **Деплой** | Docker, Kubernetes (on-prem, air-gap опционально) |

---

## 🤝 Участие в разработке

1. Форкните репозиторий
2. Создайте ветку: `git checkout -b feat/my-feature`
3. Коммитьте с conventional commits: `feat:`, `fix:`, `refactor:`, `docs:`, `test:`
4. Запушьте и откройте Pull Request

**Стиль кода:**
- Go: форматирование `gofumpt`, чистота `go vet`
- TypeScript: strict mode, без `any`, без `console.log` в production-коде
- Русские подписи в диаграммах, английский в коде

---

## 📄 Лицензия

MIT — см. [LICENSE](LICENSE).

---

**Сделано с ☕️ архитекторами для архитекторов.**
