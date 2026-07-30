# 2. Архитектура ArcSpace

## 2.1. Общая схема

```mermaid
flowchart TB
    subgraph Frontend ["Фронтенд (React + Vite)"]
        App["App.tsx<br/>State Machine"]
        Pages["pages/*<br/>10 страниц"]
        Components["components/*<br/>18+ компонентов"]
        Hooks["hooks/*<br/>7 хуков"]
        Context["context/*<br/>4 контекста"]
        Services["services/*<br/>api.ts, gpuCalcApi.ts, wbsFlatApi.ts"]
    end

    subgraph Backend ["Бэкенд (Go 1.25)"]
        Routes["routes.go<br/>mux маршрутизация"]
        Handlers["internal/api/*<br/>40+ обработчиков"]
        Pipeline["analyze_orchestrator.go<br/>runPipeline"]
        AI["internal/ai/*<br/>Router, Queue, Providers"]
        MCP["internal/mcp/*<br/>MCPHost, Skills, Providers"]
        DB["internal/db/*<br/>Supabase, Vault"]
        Services2["internal/gpucalc/*<br/>internal/friction/*<br/>internal/plantuml/*"]
    end

    subgraph Storage ["Хранилище"]
        PG[("PostgreSQL<br/>Supabase")]
        FS["Файловая система<br/>(MCP tools)"]
    end

    subgraph External ["Внешние системы"]
        AI_API["AI Providers<br/>NVIDIA / OpenRouter / Groq / Ollama"]
        HF[("HuggingFace<br/>HF Import")]
        Estimator["Estimator Service<br/>(Внешний)"]
    end

    App --> Pages
    Pages --> Components
    Pages --> Hooks
    Pages --> Context
    Hooks --> Services
    Services -->|HTTP| Routes

    Routes --> Handlers
    Handlers --> Pipeline
    Pipeline --> AI
    Handlers --> MCP
    Handlers --> Services2
    Handlers --> DB

    AI --> AI_API
    MCP --> FS
    Services2 --> HF
    Services2 --> Estimator
    DB --> PG
```

## 2.2. Request Flow

### 2.2.1. Анализ PRD (основной сценарий)

```mermaid
sequenceDiagram
    participant U as Пользователь
    participant F as Фронтенд
    participant R as routes.go
    participant H as Хендлер
    participant P as Pipeline
    participant Q as AI Queue
    participant A as AI Router
    participant DB as База

    U->>F: Ввод PRD + кнопка "Анализировать"
    F->>F: Выбор провайдера
    F->>R: POST /api/analyze/stream
    R->>H: StreamAnalyzeHandler
    H->>Q: Acquire()
    Q-->>H: slot
    H->>P: runPipeline(requirements)

    par Параллельные фазы
        P->>A: C1 (System Context) + C2 (Containers)
        A->>A: AI call
        A-->>P: C1Diagram + C2Diagram
    and
        P->>A: WBS Extraction
        A-->>P: WBSPhases, WBSEpics
    and
        P->>A: Other (риски, слайды, BDD)
        A-->>P: Risks, Slides, BDD
    end

    P->>P: runPostProcessing
    P->>DB: Normative lookup
    DB-->>P: MatchedTasks

    P-->>H: AnalysisResponse
    H-->>F: SSE events (thought, c1, c2, ... done)
    F->>U: Dashboard с C4-схемой
```

### 2.2.2. Agent Chat (FCC)

```mermaid
sequenceDiagram
    participant U as Пользователь
    participant F as Фронтенд
    participant R as routes.go
    participant H as AnthropicHandler
    participant MR as ModelRouter
    participant A as AI Router
    participant MCP as MCPHost
    participant TOOL as Tool (builtin/subprocess)

    U->>F: Ввод сообщения
    F->>R: POST /api/fcc/v1/messages
    R->>H: AnthropicHandler
    H->>MR: resolveModel(sonnet)
    MR-->>H: providerID/modelName
    H->>H: Convert Anthropic → OpenAI format
    H->>A: Complete() with system prompt + MCP context
    A-->>H: Response

    alt Tool call
        H->>MCP: CallTool(name, args)
        MCP->>TOOL: Execute
        TOOL-->>MCP: Result
        MCP-->>H: ToolResult
        H->>A: Complete() with tool result (max 3 rounds)
        A-->>H: Final response
    end

    H-->>F: SSE stream or JSON
    F->>U: Ответ ассистента
```

## 2.3. Ключевые паттерны

### 2.3.1. Pipeline (analyze_orchestrator.go)

Пайплайн анализа имеет 3 параллельные горутины:
- **C1→C2**: последовательно (C2 требует summary от C1)
- **WBS Extractor**: извлекает фазы/эпики из ответа AI
- **Other**: слайды, риски, BDD-сценарий

Все горутины пишут в общий `AnalysisResponse` через `sync.Mutex`. Колбэк `eventSink` транслирует прогресс в SSE (или no-op для синхронного режима).

### 2.3.2. AI Router с fallback

`Router.CompleteWithFallback()`:
1. Итерирует провайдеров по порядку
2. Retry 3 раза на 429 / 503 / 504 / ResourceExhausted
3. Пропускает нездоровые провайдеры (health check при старте)
4. `CompleteWithQueuePreferred`: пытается preferred → fallback

### 2.3.3. Request Queue (semaphore)

- `AI_QUEUE_CONCURRENCY` (default 8) — максимум одновременных AI-запросов
- `Acquire()`: пытается немедленно, ждёт до таймаута
- `ErrQueueTimeout` если все слоты заняты

### 2.3.4. SSE Streaming

- `POST /api/analyze/stream` → `text/event-stream`
- События: `start`, `thought`, `c1`, `c2`, `wbsextract`, `other`, `done`
- Mutex-protected writes, flush после каждого события

### 2.3.5. Token Management

- `tokens.go`: `CountTokens()` через tiktoken (cl100k_base), fallback char/4
- `PlanTokens()`: вычисляет max_tokens для ответа AI
- `openai_compatible.go`: `truncateCompletionMessages()` — дропает старые сообщения при превышении 200KB
- `anthropic_proxy.go`: `truncateMessages()` — сохраняет последние N сообщений в пределах 80K токенов

### 2.3.6. MCP Tool Execution

- Встроенные инструменты (файловая система, проекты, нормативы) → Go функции в `mcp_builtins.go`
- Внешние MCP-серверы → подпроцессы (stdio transport, JSON-RPC)
- Агент может вызывать до 3 раундов инструментов за один запрос

## 2.4. Модульная структура бэкенда

```
cmd/server/           — Точка входа, маршруты, встроенные инструменты
internal/
  ai/                 — Провайдеры AI, Router, Queue, Anthropic Proxy
  api/                — HTTP хендлеры, пайплайн анализа, промпты
  config/             — Загрузка конфигурации из env
  db/                 — PostgreSQL клиент, миграции, Vault
  friction/           — Enterprise Friction Matrix
  gpucalc/            — GPU Sizing Calculator
  mcp/                — MCP Host, ProviderStore, SkillStore
  plantuml/           — Рендеринг PlantUML → SVG (Java)

Фронтенд:
  pages/              — 10 страниц
  components/         — 18+ компонентов, wbs/* подсистема
  hooks/              — 7 хуков состояния
  context/            — 4 React контекста
  services/           — HTTP клиенты (api.ts, gpuCalcApi.ts, wbsFlatApi.ts)
  domain/             — Бизнес-логика (расчёты, роли, построитель дерева)
```
