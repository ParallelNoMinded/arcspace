# 7. Конфигурация и запуск

## 7.1. Переменные окружения

### Сервер

| Переменная | По умолчанию | Описание |
|-----------|-------------|----------|
| `SERVER_PORT` | `8080` | HTTP порт |
| `CORS_ORIGIN` | `*` | Разрешённый CORS origin |
| `LOG_DEBUG` | — | `"1"` для debug-логирования |
| `LOG_FORMAT` | `json` | `"text"` для читаемого формата |
| `SHOW_FINANCIALS` | — | `"true"` — показывать стоимость работ (бюджет, колонка «Стоимость, руб») в отчёте экспорта в GitLab. По умолчанию скрыта |
| `VITE_SHOW_FINANCIALS` | — | Переменная **сборки фронтенда**: `"true"` — показывать стоимость и ставки ролей в WBS (шапка, строки, диалог задачи). По умолчанию скрыты, видны только часы |

### База данных

| Переменная | Описание |
|-----------|----------|
| `DATABASE_URL` | PostgreSQL connection string: `postgres://user:pass@host:5432/db` |
| `SUPABASE_URL` | Supabase project URL (для REST API fallback) |
| `SUPABASE_SERVICE_ROLE_KEY` | Service role key Supabase |
| `SUPABASE_ANON_KEY` | Anon key Supabase |

### AI-провайдеры

Основные (встраиваются в providers.json):

| Переменная | По умолчанию | Описание |
|-----------|-------------|----------|
| `NVIDIA_API_KEY` | — | NVIDIA NIM API key |
| `NVIDIA_BASE_URL` | `https://integrate.api.nvidia.com/v1` | NVIDIA base URL |
| `NVIDIA_MODEL` | `meta/llama-3.1-8b-instruct` | Модель NVIDIA |
| `OPENROUTER_API_KEY` | — | OpenRouter API key |
| `OPENROUTER_BASE_URL` | `https://openrouter.ai/api/v1` | OpenRouter base URL |
| `OPENROUTER_MODEL` | `nvidia/nemotron-3.5-lightning:free` | Модель OpenRouter (:free модели бесплатны) |
| `GROQ_API_KEY` | — | Groq API key |
| `GROQ_BASE_URL` | `https://api.groq.com/openai/v1` | Groq base URL |
| `GROQ_MODEL` | `llama-3.1-8b-instant` | Модель Groq |
| `OLLAMA_BASE_URL` | — | Ollama base URL (локальный) |
| `OLLAMA_MODEL` | `gemma4:26b` | Модель Ollama |
| `GITHUB_MODELS_TOKEN` | — | GitHub Models token |
| `GITHUB_MODELS_MODEL` | `gpt-4o` | Модель GitHub |
| `ANTHROPIC_API_KEY` | — | Anthropic API key |
| `ANTHROPIC_BASE_URL` | `https://api.anthropic.com/v1` | Anthropic base URL |
| `ANTHROPIC_MODEL` | `claude-sonnet-4-20250514` | Модель Anthropic |

### FCC Model Router

| Переменная | По умолчанию | Описание |
|-----------|-------------|----------|
| `MODEL` | `nvidia/z-ai/glm-5.2` | Модель по умолчанию (формат: `provider/model`) |
| `MODEL_OPUS` | `nvidia/z-ai/glm-5.2` | Opus-класс (самая мощная) |
| `MODEL_SONNET` | `nvidia/z-ai/glm-5.2` | Sonnet-класс (баланс) |
| `MODEL_HAIKU` | `nvidia/z-ai/glm-5.2` | Haiku-класс (быстрая) |

### Кастомные провайдеры

Можно добавить до 5 кастомных провайдеров через env:

| Переменная | Описание |
|-----------|----------|
| `CUSTOM_PROVIDER_1_NAME` | Имя провайдера |
| `CUSTOM_PROVIDER_1_BASE_URL` | Base URL |
| `CUSTOM_PROVIDER_1_MODEL` | Модель |
| `CUSTOM_PROVIDER_1_API_KEY` | API ключ |

(Аналогично для `_2`...`_5`)

### Очередь AI-запросов

| Переменная | По умолчанию | Описание |
|-----------|-------------|----------|
| `AI_QUEUE_CONCURRENCY` | `8` | Максимум одновременных AI-запросов |
| `AI_QUEUE_TIMEOUT` | `2` | Таймаут ожидания очереди (сек) |

### Внешние сервисы

| Переменная | По умолчанию | Описание |
|-----------|-------------|----------|
| `ESTIMATOR_BASE_URL` | `http://localhost:3000` | URL внешнего estimator |
| `ESTIMATOR_API_KEY` | — | API ключ estimator |
| `SALESWIKI_URL` | `https://saleswiki.raftds.com` | URL SalesWiki (Outline): PRD из Сирин, публикация документов ML Delivery |
| `SALESWIKI_API_TOKEN` | — | API-токен SalesWiki. Без него «Из Сирин» отвечает 503. Токен несёт права своего пользователя |
| `SIRIN_SYNC_SINCE` | `2026-09-06` | Дата отсечки синхронизации PRD (YYYY-MM-DD) |
| `SIRIN_TITLE_FILTER` | `(?i)\bPRD\b` | Регулярное выражение: какие документы считать PRD |
| `ROCKETCHAT_BASE_URL` | — | URL Rocket Chat (тред Opportunity для ML Delivery) |
| `ROCKETCHAT_API_KEY` | — | Токен личного доступа Rocket Chat (`X-Auth-Token`) |
| `ROCKETCHAT_USER_ID` | — | id пользователя токена (`X-User-Id`) |

В `docker-compose.yml` бэкенд получает окружение через `env_file: .env`, отдельные строки для этих переменных не нужны.

### Аутентификация и роли

| Переменная | По умолчанию | Описание |
|-----------|-------------|----------|
| `AUTH_MODE` | — | `"oidc"` (prod, заголовок `X-Forwarded-Email` от oauth2-proxy) или `"dev"` (заголовок `X-Dev-Email`). Пустое значение — сервер не стартует |
| `ADMIN_EMAILS` | — | Email админов через запятую (получают роль `admin` при старте) |

Роли (иерархия): `viewer` < `architect` (по умолчанию) < `catalog_editor` < `admin`.
Все маршруты, кроме `/api/health`, требуют аутентификацию. Управление ролями —
`GET/PATCH /api/admin/users[/{email}]` (admin).

### Наблюдаемость (observability)

Трейсы и логи экспортируются через OpenTelemetry только если задан
`OTEL_EXPORTER_OTLP_ENDPOINT` (иначе no-op: stdout-логи, поведение как раньше).
Метрики Prometheus всегда доступны на `METRICS_ADDR`.

| Переменная | По умолчанию | Описание |
|-----------|-------------|----------|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | — | OTLP HTTP эндпоинт otel-collector (напр. `http://localhost:4318`); пусто → no-op |
| `OTEL_EXPORTER_OTLP_INSECURE` | `true` | Без TLS (локальный collector) |
| `OTEL_SERVICE_NAME` | `arcspace` | service.name в трейсах/логах |
| `DEPLOY_ENV` | `dev` | deployment.environment.name |
| `METRICS_ADDR` | `:9090` | Адрес `/metrics` (Prometheus); `"off"` отключает |
| `GRAFANA_URL` | — | URL Grafana для iframe «Мониторинг → Обзор/Логи» (напр. `http://localhost:4181`) |
| `PHOENIX_URL` | — | URL Phoenix для вкладки «LLM» (напр. `http://localhost:4182`) |
| `TEMPO_URL` | — | URL Tempo для ссылок на трейсы из Jobs (напр. `http://localhost:3200`) |
| `PRD_SUMMARY_TOKENS` | `0` | Сжимать PRD длиннее N токенов пересказом модели перед схемами. По умолчанию выключено: пересказ теряет факты PRD и даёт дрейф; включать только для моделей с маленьким контекстом |
| `LLM_DAILY_BUDGET_USD` | `0` | Алерт «расход на LLM за сутки выше бюджета» (с 80% — предупреждение); `0` — правило выключено |
| `LLM_RUN_BUDGET_USD` | `0` | Алерт «прогон генерации потратил на LLM больше лимита» за последние 24 ч; `0` — правило выключено |
| `DISK_ALERT_PATH` | `/` | Файловая система для алерта «диск заполняется»; в контейнере `/` — диск хоста |
| `DISK_WARN_PERCENT` | `80` | Порог предупреждения (medium) по заполнению диска, % |
| `DISK_CRIT_PERCENT` | `90` | Порог критического алерта по заполнению диска, % |
| `SEAWEEDFS_MAX_VOLUMES` | `40` | Потолок SeaweedFS в томах по 1 ГБ (логи и трейсы); переменная compose, не бэкенда |
| `AI_PRICING_JSON` | — | Путь к JSON с ценами моделей `{"<модель>": {"prompt_usd_per_m": 3, "completion_usd_per_m": 15}}`; дополняет и переопределяет встроенную таблицу. Цены, заданные администратором в «Мониторинг → LLM → Цены моделей» (таблица `model_prices`), важнее обеих |
| `AI_PRICE_INPUT_USD_PER_M` / `AI_PRICE_OUTPUT_USD_PER_M` | — | Запасная цена (USD за 1M токенов) только для моделей, которых нет в таблице; цены из таблицы не переопределяет. Без цены вызов учитывается как $0 и даёт алерт «Нет цены модели» |
| `LLM_P95_LIMIT_SECONDS` | `180` | Алерт «модель отвечает медленно» (p95 за 15 минут) |
| `GRAFANA_PG_USER` / `GRAFANA_PG_PASSWORD` | `POSTGRES_USER` / `POSTGRES_PASSWORD` | Источник «ArcSpace DB» в Grafana (таблицы `llm_calls`, `alerts`); лучше пользователь только на чтение |

Алерты (колокольчик и «Мониторинг → Алерты», только admin) проверяются раз в минуту: доля ошибок и задержка LLM по модели, суточный бюджет, модели без цены, падения и зависания задач, критичные и ненормальные дрейфы архитектуры проекта (по последнему снимку графа). Журнал LLM-вызовов (`llm_calls`, версия промпта, токены, стоимость, ошибки) хранится 30 дней. Дашборд Grafana «Архитектура, алерты и LLM-вызовы» провижнится вместе со стеком.

Вкладки «Мониторинг» (Обзор, Jobs, LLM, Логи) наполняются так:

1. Поднять стек:
   `docker compose -f docker-compose.yml -f docker-compose.observability.yml up -d`
   (Grafana на `:4181`, Phoenix на `:4182`, Tempo на `:3200`; otel-collector
   публикует OTLP `4317/4318` на хост).
2. Добавить в `.env` (вручную): `OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318`,
   `GRAFANA_URL=http://localhost:4181`, `PHOENIX_URL=http://localhost:4182`,
   `TEMPO_URL=http://localhost:3200` — и перезапустить сервер (`start-dev.ps1`
   подхватывает `.env` автоматически).
3. Проверка: `GET /api/monitoring/status` → `{"grafana":true,"phoenix":true,"tempo":true,...}`.

Для нативного бэкенда Prometheus скрейпит `host.docker.internal:9090`
(см. `deploy/observability/prometheus.yml`); для контейнерного — `arcspace:9090`.

---

## 7.2. Пример .env файла

```bash
# Сервер
SERVER_PORT=8080
CORS_ORIGIN=*
LOG_DEBUG=1

# База данных
DATABASE_URL=postgres://postgres:postgres@localhost:5432/arcspace
SUPABASE_URL=https://your-project.supabase.co
SUPABASE_SERVICE_ROLE_KEY=your-service-role-key

# AI-провайдер (минимум один)
NVIDIA_API_KEY=nvapi-xxxxxxxxxxxx
NVIDIA_MODEL=meta/llama-3.1-8b-instruct

# FCC Model Router
MODEL=nvidia/meta/llama-3.1-8b-instruct

# GPU Calculator
ESTIMATOR_BASE_URL=http://estimator:3000
```

---

## 7.3. Запуск в production

### Docker

```dockerfile
FROM golang:1.25 AS backend
WORKDIR /app
COPY backend/ .

FROM node:20 AS frontend
WORKDIR /app
COPY frontend/ .
RUN npm ci && npm run build

FROM alpine:3.20
RUN apk add --no-cache openjdk17-jre
COPY --from=backend /app/arcspace-server /app/
COPY --from=frontend /app/dist /app/dist/
COPY plantuml.jar /app/plantuml.jar
CMD ["/app/arcspace-server"]
```

### Development (без пересборки фронтенда)

```bash
# Терминал 1: Бэкенд (прокси на Vite)
cd backend
go run ./cmd/server

# Терминал 2: Фронтенд (hot reload)
cd frontend
npm run dev

# Открыть: http://localhost:5173
# Бэкенд на :8080, фронтенд проксирует /api → :8080
```

---

## 7.4. Supabase настройка

1. Создайте проект в [supabase.com](https://supabase.com)
2. Получите:
   - `SUPABASE_URL` — Project Settings → API → Project URL
   - `SUPABASE_SERVICE_ROLE_KEY` — Project Settings → API → service_role key
3. База данных создаётся автоматически через `RunMigrations()` при старте сервера
4. Для Vault (AICredentials): включите Vault в Supabase dashboard

---

## 7.5. PlantUML установка

```bash
# Скачать plantuml.jar
curl -L https://github.com/plantuml/plantuml/releases/latest/download/plantuml.jar -o /usr/local/lib/plantuml.jar

# Проверка
java -jar /usr/local/lib/plantuml.jar -version

# Путь указывается в .env или в коде
# По умолчанию ищется в:
# 1. PLANTUML_JAR_PATH env
# 2. ./plantuml.jar
# 3. /usr/local/lib/plantuml.jar
```

---

## 7.6. Полезные команды

```bash
# Сборка бэкенда
cd backend
go build -o arcspace-server.exe ./cmd/server

# Сборка фронтенда
cd frontend
npm run build    # → dist/

# Запуск тестов
cd backend
go test ./...

# Форматирование
gofmt -s -w .
```
