# 2. Архитектура ArcSpace

## 2.1. Общая схема

```mermaid
flowchart TB
    subgraph Frontend ["Фронтенд (React 19 + Vite)"]
        App["App.tsx<br/>State machine + роутинг"]
        Pages["pages/*<br/>11 страниц"]
        Components["components/*<br/>включая wbs/*"]
        Hooks["hooks/*"]
        Context["context/*"]
        Services["services/*<br/>api.ts, wbsFlatApi.ts"]
    end

    subgraph Backend ["Бэкенд (Go 1.26, stdlib net/http)"]
        Routes["cmd/server/routes.go<br/>http.ServeMux + middleware"]
        Handlers["internal/api/*<br/>хендлеры"]
        Pipeline["analyze_orchestrator.go<br/>runPipeline"]
        AI["internal/ai/*<br/>Router, Queue, Providers, FCC"]
        MCP["internal/mcp/*<br/>MCPHost, Skills, Providers"]
        DB["internal/db/*<br/>pgxpool клиент, миграции"]
        Services2["internal/gpucalc/*<br/>internal/friction/*<br/>internal/plantuml/*"]
        Auth["internal/auth/*<br/>RBAC по email"]
        Domain["internal/archmodel/*<br/>internal/wbsapi/*<br/>internal/mldelivery/*<br/>internal/platforms/*"]
        Integrations["internal/gitlabx/*<br/>internal/sirin/*<br/>internal/hermes/*"]
    end

    subgraph Storage ["Хранилище"]
        PG[("PostgreSQL<br/>pgxpool")]
        FS["Файловая система<br/>(skillsDir, providers)"]
    end

    subgraph External ["Внешние системы"]
        OAuth["oauth2-proxy<br/>GitLab OIDC"]
        AI_API["AI Providers<br/>NVIDIA / OpenRouter / Groq / Ollama / ..."]
        HF[("HuggingFace<br/>GPU import")]
        Estimator["Estimator Service<br/>(Внешний)"]
        GL["GitLab<br/>REST API v4"]
    end

    App --> Pages
    Pages --> Components
    Pages --> Hooks
    Pages --> Context
    Hooks --> Services
    Services -->|HTTP| Routes

    OAuth2 -->|X-Forwarded-Email| Routes
    Routes --> Handlers
    Routes --> RBAC
    Handlers --> Pipeline
    Pipeline --> AI
    Handlers --> MCP
    Handlers --> Services2
    Handlers --> DB
    Handlers --> Domain
    Handlers --> Integrations

    AI --> AI_API
    MCP --> FS
    Services2 --> Estimator
    Handlers --> GitLab
    DB --> PG
```

## 2.2. Аутентификация и RBAC

- Внешний провайдер: **oauth2-proxy** с GitLab OIDC (production, `AUTH_MODE=oidc`) → заголовок `X-Forwarded-Email` (oauth2-proxy заменяет присланное клиентом значение; `X-Auth-Request-Email` не доверяется — клиент может его подделать).
- В dev (`AUTH_MODE=dev`) — заголовок `X-Dev-Email`, который задаёт Vite-прокси.
- Роли: `viewer` (0) < `architect` (1, по умолчанию) < `catalog_editor` (2) < `admin` (3).
- Таблица `app_users` в PostgreSQL; `ADMIN_EMAILS` бустапятся в admin при старте.
- Middleware: `auth.Authenticate(mode, store)` → email из заголовка; `checkRole` / `checkRoleRW` (read для GET, write для оcтальных методов).

## 2.3. Request Flow

### 2.3.1. Анализ PRD (основной сценарий)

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

    U->>F: Ввод PRD + кнопка "Анализировать PRD"
    F->>F: Выбор провайдера (ProviderSelectPage)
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
        P->>A: Other (слайды, риски, BDD)
        A-->>P: Risks, Slides, BDD
    end

    P->>P: runPostProcessing / enrichPumlCode
    P->>DB: Нормативы (normative_tasks)
    DB-->>P: MatchedTasks

    P-->>H: AnalysisResponse
    H-->>F: SSE events (start, thought, c1, c2, other, done)
    F->>U: Dashboard с C4-схемой (автосохранение проекта)
```

После `done` фронтенд автоматически вызывает `saveProject` → `POST /api/projects` и открывает проект во вкладке.

### 2.3.2. Agent Chat (FCC)

```mermaid
sequenceDiagram
    participant U as Пользователь
    participant F as AgentPage
    participant R as routes.go
    participant H as AnthropicHandler
    participant MR as ModelRouter
    participant A as AI Router
    participant MCP as MCPHost
    participant TOOL as Tool (builtin/subprocess)

    U->>F: Ввод сообщения
    F->>R: POST /api/fcc/v1/messages
    R->>H: AnthropicHandler
    H->>MR: resolveModel(model)
    MR-->>H: providerID/modelName
    H->>H: Convert Anthropic → OpenAI формат
    H->>A: Complete() with system prompt + MCP context

    alt Tool call
        H->>MCP: CallTool(name, args)
        MCP->>TOOL: Execute
        TOOL-->>MCP: Result
        MCP-->>H: ToolResult
        H->>A: Complete() с tool result (до 3 раундов)
        A-->>H: Final response
    end

    H-->>F: SSE stream или JSON
    F->>U: Ответ ассистента
```

### 2.3.3. Экспорт WBS в GitLab

```
Пользователь нажимает «В GitLab» в WBS-редакторе
→ POST /api/projects/{id}/wbs-flat/export-to-gitlab
   { projectName, displayName?, namespace? }
→ ExportToGitLab():
   1. slugify(name) → path
   2. gitlabResolveNamespace(namespace) — группа или личный неймспейс токена
   3. gitlabCreateProject (visibility=internal, default_branch=main)
   4. gitlabCommitFiles — один коммит в main:
      architecture/.gitlab-ci.yml  (рендер PlantUML→SVG, отчёты, Pages, Redocly)
      architecture/README.md
      architecture/adr/adr-000-{slug}.md
      architecture/docs/diagrams/{c1,c2,deploy,sequence,er,api}.puml
      architecture/docs/images/*.png (из RenderPNG)
      architecture/report/report.md
      architecture/api/openapi.yaml (если есть OpenAPISpec)
   5. 204/200 → return
-- Возвращает { status, gitlabProjectId, gitlabProjectUrl, filesCount, warnings? }
-- Без GITLAB_TOKEN → 502
```

## 2.4. Ключевые паттерны

### 2.4.1. Pipeline (analyze_orchestrator.go)

- Параллельные горутины пишут в общий `AnalysisResponse`; колбэк `eventSink` → SSE.

### 2.4.2. AI Router с fallback

`Router.CompleteWithFallback()` и `CompleteWithQueuePreferred()`:
- ретрай на 429/503/504/ResourceExhausted (max 3)
- пропуск нездоровых провайдеров по health-check
- RequestQueue — semaphore `AI_QUEUE_CONCURRENCY` (по умолчанию 8)

### 2.4.3. SSE Streaming

- `POST /api/analyze/stream` → `text/event-stream`; события `start`, `thought`, `c1`, `c2`, `other`, `done`.

### 2.4.4. PlantUML Render

`internal/plantuml/render.go`:
- `Render(ctx, puml) ([]byte, error)` — SVG;
- `RenderPNG(ctx, puml) ([]byte, error)` — PNG (для GitLab-экспорта);
- оба через `renderToFile(ctx, puml, format)` → `java -Djava.awt.headless=true -jar plantuml.jar -t{svg|png}` в tempdir, таймаут 60с;
- пост-процессинг: авто-обёртка @startuml/@enduml, injection skinparams, нормализация.

### 2.4.5. Token Management

- `CountTokens()` через tiktoken (cl100k_base), fallback char/4; обрезка long-сообщений.

### 2.4.6. MCP Tool Execution

- Встроенные инструменты → Go-функции (`mcp_builtins.go`); внешние MCP-серверы → подпроцессы (stdio, JSON-RPC).
- До 3 раундов инструментов за запрос.

## 2.5. Модульная структура бэкенда

```
cmd/server/           — Точка входа, routes.go, обвязка middleware (CORS, Auth, RBAC)
internal/
  ai/                 — Провайдеры AI, Router, Queue, Anthropic-совместимый FCC-прокси
  api/                — HTTP хендлеры, пайплайн анализа, проекты, WBS flat, GitLab export, промпты
  auth/               — RBAC: роли, Store (PG + кэш), middleware
  config/             — Загрузка конфигурации из env
  db/                 — PostgreSQL клиент (pgx), миграции, supabase-совместимость
  friction/           — Enterprise Friction Matrix
  gpucalc/            — GPU Sizing Calculator
  mcp/                — MCP Host, ProviderStore, SkillStore, встроенные инструменты
  plantuml/           — Рендеринг PlantUML → SVG/PNG (Java)

Фронтенд:
  pages/              — 11 страниц (Landing, ProviderSelect, Analyzing, Dashboard, Agent, ...)
  components/         — общие компоненты, wbs/* подсистема
  hooks/              — useAnalyze, useAIStatus, useNorms, useAgentChat, ...
  context/            — DashboardContext, DiagramContext, NormsContext, AgentChatContext, Theme
  services/           — HTTP клиенты (api.ts, wbsFlatApi.ts)
  domain/             — расчёты, роли, построитель дерева, friction, fixMojibake