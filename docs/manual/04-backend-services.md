# 4. Бэкенд: Сервисы и API

## 4.1. Домены и эндпоинты

### 4.1.1. Analysis Domain

| Method | Route | Handler | Request | Response | Ошибки |
|--------|-------|---------|---------|----------|--------|
| POST | `/api/analyze` | `AnalyzeHandler` | `{ requirements, projectId?, provider? }` | `AnalysisResponse` | 400 (validation), 429 (queue), 500 |
| POST | `/api/analyze/stream` | `StreamAnalyzeHandler` | `{ requirements, provider? }` | SSE stream | 400, 429, 500 |
| POST | `/api/re-analyze` | `ReAnalyzeHandler` | `{ requirements, techMappings[] }` | `AnalysisResponse` | 400, 500 |
| POST | `/api/diagram/{type}` | `DiagramHandler` | `{ requirements, context? }` | `C4Diagram` | 400, 500 |
| POST | `/api/render-puml` | `RenderHandler` | `{ code }` | `{ svg, error? }` | 400, 422 |

**SSE Event Format:**
```
event: start
data: {"thoughts":["..."]}

event: thought
data: {"idx":0,"total":5,"text":"..."}

event: c1
data: {"pumlCode":"...","summary":"..."}

event: done
data: {full AnalysisResponse JSON}
```

### 4.1.2. BDD Domain

| Method | Route | Handler | Request | Response |
|--------|-------|---------|---------|----------|
| POST | `/api/bdd/evaluate` | `BDDHandler` | `{ normId, bdd, normTitle }` | `{ pass: bool, logs: string[], bdd: string }` |

### 4.1.3. Normative Tasks Domain

| Method | Route | Handler | Request | Response |
|--------|-------|---------|---------|----------|
| GET | `/api/normative-tasks` | `NormativeTasksHandler` | — | `[]NormTask` |
| POST | `/api/normative-tasks/create` | `CreateNormativeTaskHandler` | `{ title, category, ... }` | `{ status, id }` |

### 4.1.4. FCC Domain (Agent Chat)

| Method | Route | Handler | Описание |
|--------|-------|---------|----------|
| POST | `/api/fcc/v1/messages` | `AnthropicHandler` | Anthropic-совместимый чат. Конвертирует в OpenAI, выполняет MCP-инструменты |
| POST | `/api/fcc/v1/messages/count_tokens` | `AnthropicTokenCountHandler` | Подсчёт токенов (приблизительный) |
| GET | `/api/fcc/v1/models` | `AnthropicModelsHandler` | Список моделей: `[{ id, object }]` |
| GET | `/api/fcc/health` | `JSONHandler` | `{ status: "healthy" }` |

**Skills CRUD:**

| Method | Route | Описание |
|--------|-------|----------|
| GET | `/api/fcc/skills` | Список скиллов с инструментами |
| POST | `/api/fcc/skills` | Создать скилл (body = SKILL.md) |
| PATCH | `/api/fcc/skills/{name}` | Включить/выключить |

**Providers CRUD:**

| Method | Route | Описание |
|--------|-------|----------|
| GET | `/api/fcc/providers` | Список провайдеров (без ключей) |
| POST | `/api/fcc/providers` | Добавить провайдера |
| PATCH | `/api/fcc/providers/{name}` | Обновить: apiKey, model, baseUrl, enabled |

**MCP CRUD:**

| Method | Route | Описание |
|--------|-------|----------|
| GET | `/api/fcc/mcp` | Список MCP-серверов |
| POST | `/api/fcc/mcp` | Добавить сервер |
| PATCH | `/api/fcc/mcp/{name}` | Включить/выключить |
| PUT | `/api/fcc/mcp/{name}` | Обновить конфиг |
| DELETE | `/api/fcc/mcp/{name}` | Удалить |

### 4.1.5. Friction Domain

| Method | Route | Описание |
|--------|-------|----------|
| GET | `/api/friction-config` | Получить конфиг матрицы трения |
| POST | `/api/friction-config/update` | Сохранить конфиг |

### 4.1.6. GPU Calculator Domain

| Method | Route | Описание |
|--------|-------|----------|
| GET | `/api/gpu-calc/models` | Список LLM моделей |
| POST | `/api/gpu-calc/models` | Создать модель |
| PUT | `/api/gpu-calc/models/{id}` | Обновить модель |
| DELETE | `/api/gpu-calc/models/{id}` | Удалить модель |
| GET | `/api/gpu-calc/gpus` | Список GPU |
| POST | `/api/gpu-calc/gpus` | Создать GPU |
| PUT | `/api/gpu-calc/gpus/{id}` | Обновить GPU |
| DELETE | `/api/gpu-calc/gpus/{id}` | Удалить GPU |
| POST | `/api/gpu-calc/calculate` | Рассчитать sizing |
| GET | `/api/gpu-calc/hf-import` | Импорт с HuggingFace |

### 4.1.7. Projects Domain

| Method | Route | Описание |
|--------|-------|----------|
| GET | `/api/projects` | Список проектов |
| POST | `/api/projects` | Сохранить проект |
| GET | `/api/projects/{id}` | Получить проект |
| PUT | `/api/projects/{id}` | Обновить проект |
| DELETE | `/api/projects/{id}` | Удалить проект |
| GET | `/api/projects/{id}/wbs-flat` | Получить плоский WBS |
| PUT | `/api/projects/{id}/wbs-flat` | Сохранить плоский WBS |
| POST | `/api/projects/{id}/wbs-flat/sync-from-analysis` | Синхронизировать из анализа |
| POST | `/api/projects/{id}/wbs-flat/push-to-estimator` | Отправить в estimator |
| POST | `/api/projects/{id}/wbs-flat/generate-tasks` | AI-генерация задач |

### 4.1.8. Agent Sessions Domain

| Method | Route | Описание |
|--------|-------|----------|
| GET | `/api/agent/sessions` | Список сессий (лимит 20) |
| POST | `/api/agent/sessions` | Создать сессию |
| GET | `/api/agent/sessions/{id}` | Получить сессию + сообщения |
| POST | `/api/agent/sessions/{id}` | Добавить сообщение |
| DELETE | `/api/agent/sessions/{id}` | Удалить сессию |

### 4.1.9. Status & Health

| Method | Route | Описание |
|--------|-------|----------|
| GET | `/api/health` | Статус сервера + DB ping |
| GET | `/api/ai/status` | Статус AI провайдеров |
| GET | `/api/openapi.yaml` | OpenAPI 3.0.3 спецификация |
| GET | `/api/docs` | Redoc HTML документация |

### 4.1.10. Tools Domain (File System)

| Method | Route | Описание |
|--------|-------|----------|
| GET | `/api/tools/list-dir` | Список директории |
| GET | `/api/tools/read-file` | Прочитать файл |
| GET | `/api/tools/grep-search` | Поиск по файлам |
| POST | `/api/tools/write-file` | Создать/перезаписать |
| POST | `/api/tools/create-dir` | Создать папку |
| POST | `/api/tools/rename` | Переименовать |
| POST | `/api/tools/delete` | Удалить |

---

## 4.1.11. Структура пакетов бэкенда

`internal/api` — HTTP-адаптеры и задачи. Предметная логика — в отдельных пакетах
(ADR-068):

| Пакет | Назначение |
|---|---|
| `internal/archmodel` | Модель архитектуры: C1–C4, Deploy, ER, sequence, dataflow, HTML-вьюер |
| `internal/c4puml` | Разбор PlantUML/OpenAPI: элементы, связи, артефакты проекта, реестр архитектуры |
| `internal/textsim` | Сопоставление названий: основы слов, коэффициент Жаккара, жадное сопоставление элементов |
| `internal/graphstat` | Связность графа архитектуры: компоненты и сироты |
| `internal/consistency` | Скоринг отчёта консистентности и разбор WBS-элементов |
| `internal/prdreq` | Разбор требований и терминов PRD без LLM |
| `internal/gpucalc` | Сайзинг LLM: физика, тарифы, смета, режимы A/B/C, резерв N+1 |
| `internal/platforms` | Справочник площадок: Cloud.ru, Yandex Cloud, on-prem |
| `internal/gitlabx` | Клиент GitLab REST API v4 |
| `internal/sirin` | Интеграция с Сирин (SalesWiki/Outline) |
| `internal/hermes` | Агент Hermes: конфиг, клиент Runs API, кеш промпта |
| `internal/wbsapi` | Типы WBS, роли, нормализация ответов модели, треки задач, расчёт оценок по нормативам |
| `internal/rocketchat` | Клиент Rocket Chat: тред Opportunity |
| `internal/prompts` | Промпты C4, PlantUML-справочник, разбор ошибок PlantUML |
| `internal/estguide` | Руководство по оценке: правила, версии, предложения калибровки |
| `internal/dolya` | Генерация WBS по образцу Доли |
| `internal/tokens` | Подсчёт токенов и план лимита ответа |
| `internal/pumlprep` | Подготовка PlantUML к рендеру |
| `internal/pumltext` | Чистка и разбор текста PlantUML |
| `internal/aijson` | Устойчивый разбор JSON моделей и адаптеры полей |
| `internal/monitoring` | Проверка компонентов наблюдаемости |
| `internal/catalog` | Каталог типовых компонентов (12 типов) |
| `internal/mldelivery` | ML Delivery Pipeline |
| `internal/jobs` | Очередь задач генерации |
| `internal/ai` | Роутер AI-провайдеров и fallback |
| `internal/vault` | Хранилище ключей провайдеров |
| `internal/observability` | OpenTelemetry, логи, метрики |

### 4.1.12. Обработка ошибок

Правило: **ошибка или логируется, или алертится, или игнорируется осознанно с комментарием**.

- Критичные ошибки (очередь задач, записи в БД, внешние API, файловые права) —
  логируются через `slog.Warn`/`slog.Error` или возвращаются клиенту.
- Осознанное игнорирование — только с комментарием
  `// осознанно игнорируем: <почему>` прямо над строкой.
- `golangci-lint run` (errcheck включён) — 0 issues; исключения в
  `backend/.golangci.yml` снимают шум от идиоматичных паттернов (запись ответа
  клиенту, `Close`/`Rollback` в defer, загрузка `.env`, тесты).
- Все 94 места `_ = err` в `backend/internal/**` разобраны (A3): критичные
  логируются, остальные помечены комментарием.

---

## 4.2. AI Pipeline (подробно)

### 4.2.1. runPipeline()

```
1. Параллельно запускаются 3 горутины:
   ┌─ Горутина 1: Модель архитектуры (ArchModel)
   │   Ждёт истории WBS (канал storiesReady), затем
   │   buildArchModelPrompt(PRD, реестр, истории) → AI → ArchModel
   │   → C1, C2, Deploy, ER рисуются из модели кодом
   │
   ├─ Горутина 2: WBS из PRD (как в Доле)
   │   analyzePrdLikeDolya(PRD) → AI → phases, epics, stories
   │   → по завершении закрывает storiesReady
   │
   └─ Горутина 3: Other (слайды, риски, BDD)
       BuildPrompt(OTHER, requirements) → AI → Slides, Risks, BDD

2. runPostProcessing():
   └─ enrichPumlCode(): DB lookup → находит NormTask по ID в PUML → MatchedTasks

3. Возврат AnalysisResponse
```

Модель архитектуры видит истории WBS уже при анализе: промпт получает блок
«Истории WBS проекта» (id и названия, до 40 штук). При перегенерации и «с нуля»
истории читаются из проекта (`projectStories`).

### 4.2.2. AI Router

```go
// Router.CompleteWithFallback — основной метод
// 1. Итерирует провайдеры из ProviderStore
// 2. Пропускает нездоровые (health check)
// 3. Retry 3 раза на 429/503/504/ResourceExhausted
// 4. Между retry экспоненциальная задержка

// Router.CompleteWithQueuePreferred
// 1. Acquire() из RequestQueue
// 2. Пытается preferred провайдер
// 3. При неудаче — fallback
// 4. Release()
```

### 4.2.3. Anthropic Proxy (FCC)

```
POST /api/fcc/v1/messages
1. AnthropicHandler получает Anthropic-формат:
   { model, messages[], tools[], stream, max_tokens }

2. ModelRouter.resolveModel(model):
   opus → MODEL_OPUS env → "providerID/modelName"

3. Convert Anthropic → OpenAI:
   - system → system message
   - user → user
   - assistant (with tool_use) → assistant + tool_calls
   - tool_result → tool

4. Системный промпт с MCP контекстом:
   - Описание доступных инструментов (MCP tools)
   - Инструкция по вызову

5. Вызов AI:
   - streaming: SSE с content_block_start/delta/message_stop
   - non-streaming: JSON Response

6. Tool Execution (до 3 раундов):
   - Если ответ содержит tool_use → MCPHost.CallTool()
   - Результат → следующее сообщение → повторный вызов AI
   - Максимум MaxToolCallRounds (3)
```

### 4.2.4. Prompt Library (prompts_c4.go)

| Функция | Назначение |
|---------|-----------|
| `C1SystemContextPrompt()` | C1 System Context: участники, внешние системы, границы |
| `C2ContainerPrompt()` | C2 Containers: сервисы, БД, API-шлюзы |
| `C3ComponentPrompt()` | C3 Components: детализация конкретного контейнера |
| `DeployDiagramPrompt()` | Deployment: узлы, окружения, сетевые связи |
| `SequenceDiagramPrompt()` | Sequence: взаимодействие между компонентами |
| `ERDiagramPrompt()` | ER: сущности, атрибуты, связи |
| `APIMapPrompt()` | API Map: эндпоинты, методы, протоколы |

Каждая содержит few-shot примеры с корректным PlantUML C4 синтаксисом и инструкцию начинать ответ с @startuml.

### 4.2.5. PlantUML Render

```
POST /api/render-puml
1. Auto-wrap: если код не начинается с @startuml — добавляет @startuml\n в начало
   Если @startuml есть, но нет @enduml — добавляет \n@enduml в конец

2. Post-processing:
   - injectSkinParams(): dark/light тема, шрифты, цвета
   - fixDeployLayout(): !include C4_Deployment, LAYOUT_TOP_DOWN
   - fixSkinParams(): устаревшие ключи
   - collapsePortLabels(): короткие порты
   - normalizeArrows(): корректные Rel()

3. Вызов java -jar plantuml.jar -tsvg
4. Чтение SVG из temp-файла
5. Возврат { svg: "<?xml...>" }
```

### 4.2.6. Защита от некорректного AI-ответа

При парсинге ответа AI (`parseC4Response` в `handlers_analysis_helpers.go`):
1. `cleanPumlCode()` — удаляет markdown-код-фреймы (```puml, ```plantuml, ```)
2. `ensurePumlWrapping()` — гарантирует наличие @startuml и @enduml
3. Если JSON-парсинг не удался — лог с предупреждением, возвращается nil

---

## 4.3. MCP (Model Context Protocol)

### 4.3.1. MCPHost

Управляет внешними MCP-серверами и встроенными инструментами.

```go
type MCPHost struct {
    servers     map[string]*MCPServer  // внешние подпроцессы
    builtins    map[string]ToolFunc    // встроенные Go-функции
}

// StartAll() — запускает все MCP-серверы из конфига
// CallTool(name, args) — вызывает инструмент
// AllTools() — возвращает все доступные инструменты
```

### 4.3.2. Встроенные инструменты

| Инструмент | Описание |
|-----------|----------|
| `read_file` | Чтение файла по пути |
| `grep_search` | Поиск по regex в файлах |
| `list_dir` | Содержимое директории |
| `write_file` | Запись файла |
| `create_dir` | Создание папки |
| `rename` | Переименование/перемещение |
| `delete` | Удаление файла/папки |
| `list_projects` | Список сохранённых проектов |
| `get_project` | Получить проект по ID |
| `normative_lookup` | Поиск норматива по ID |
| `get_calculator_results` | Результаты GPU-калькулятора |

### 4.3.3. Внешние MCP-серверы

Загружаются из `skills/<name>/SKILL.md`:

```yaml
title: Server Name
description: ...
transport: stdio
command: node
args: ["server.js"]
env:
  KEY: value
```

Общаются через JSON-RPC по stdio. Протокол:

```json
// Initialize
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}

// Tools/List
{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}

// Tools/Call
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"tool_name","arguments":{}}}
```

---

## 4.4. GPU Calculator (sizing logic)

```go
func CalculateSizing(ctx context.Context, req CalculateRequest, models []LLMModel, gpus []GpuHardware) []SizingResult {
    for each model {
        rps := model.DefaultRPS        // если не указан target
        latency := model.DefaultLatency // если не указана
        ctxLen := model.DefaultCtxLen   // если не указан

        batch := ceil(targetRPS * avgLatency)
        weightsGB := params * (quant/8) / (1024^3)
        kvCacheGB := 2 * layers * kv_heads * head_dim * ctxLen * batch * 2 / (1024^3)
        overhead := weightsGB * 0.05
        totalVRAM := weightsGB + kvCacheGB + overhead

        // Выбор GPU
        gpu := first where VRAM >= totalVRAM
        if not found {
            split across multiple largest GPUs
        }

        vCPU := 4 + (batch/4)*2 + (params > 20B ? 4 : 0)
        RAM := ceil(totalVRAM * 1.1 + 8)
    }
}
```

---

## 4.5. Friction Matrix (6 доменов)

| Код | Домен | Параметры |
|-----|-------|-----------|
| A | Сетевой контур и рабочее окружение | A1-A4 |
| B | Безопасность, шифрование и комплаенс | B1-B4 |
| C | Наблюдаемость, логирование и аудит | C1-C3 |
| D | Отказоустойчивость и SLA | D1-D3 |
| E | Нагрузки, кэширование и масштабирование | E1-E4 |
| F | Среды развертывания и GitOps | F1-F3 |

Каждый параметр имеет 3 опции (FrictionOption) со значением 0.0–0.50 и текстовым описанием влияния. Каждый домен имеет relevance-веса по 6 категориям (Backend, Frontend, DevOps, Data, Security, Integration). Значения I_corp = (1 + Σ(domain_sum * relevance)) округлённое до 2 знаков.
