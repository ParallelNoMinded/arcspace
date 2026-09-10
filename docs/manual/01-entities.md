# 1. Сущности ArcSpace

## 1.1. Типы фронтенда (TypeScript)

### 1.1.1. Анализ и архитектура

```typescript
interface AnalysisData {
  thoughts: string[]                    // Лог выполнения пайплайна
  pumlCode: string                      // PlantUML код (C2 контейнеры)
  analysisSummary: string               // Краткое описание архитектуры
  presentationSlides: Slide[]           // Слайды для презентации
  risks: RiskItem[]                     // Выявленные риски
  unrecognizedTech: string[]            // Технологии не из каталога нормативов
  matchedTasks?: NormItem[]             // Найденные нормативы
  recipeSteps?: string[]               // Шаги внедрения
  bddScenario?: string                  // BDD-сценарий
  c1Context?: C4Diagram                // System Context (C1)
  c2Containers?: C4Diagram             // Контейнеры (C2)
  wbsPhases?: WBSPhase[]
  wbsEpics?: WBSEpic[]
  wbsStories?: WBSStory[]
  wbsTasks?: WBSTask[]
}

interface Slide {
  title: string
  points: string[]
}

interface RiskItem {
  id: string                           // RISK-001
  title: string
  description: string
  source: string
  status: "pending" | "resolved"
  resolution?: "norm" | "client_risk"
  resolvedTo?: string                  // ID норматива
}

interface TechMapping {
  tech: string
  action: "norm" | "client_risk"
  newNorm?: { title, category, description, dod, dor, traditionalHours, vibecodingHours }
}
```

### 1.1.2. C4 Диаграммы

```typescript
interface C4Diagram {
  pumlCode: string
  openapiSpec?: string
  summary: string
}

type C4Tab = "c1" | "c2" | "c3" | "deploy" | "sequence" | "er" | "api";
```

Дополнительные вкладки C3+ хранятся в проекте как `_c3`, `_deploy`, `_sequence`, `_er`, `_api` (генерируются по запросу `POST /api/diagram/{type}`).

### 1.1.3. WBS (Work Breakdown Structure) — Flat

WBS хранится плоским массивом (`WBSFlatData`) и сохраняется в `saved_projects.result`.

```typescript
type WBSPhase  = { id, name, description?, orderIndex }
type WBSEpic   = { id, phaseId, name, description?, orderIndex }
type WBSStory  = { id, epicId, name, description?, acceptanceCriteria?, complexityLabel?, orderIndex }
type WBSTask   = {
  id, storyId, name, description?,
  estimatedHours: number,
  roleId?: string, roleName?: string,
  dailyHours?: number, customRate?: number,
  riskMultiplier?: number,
  orderIndex: number,
  normId?: string,
}

interface WBSFlatData {
  phases: WBSPhase[]
  epics: WBSEpic[]
  stories: WBSStory[]
  tasks: WBSTask[]
}
```

### 1.1.4. Ответы WBS API

```typescript
interface PushEstimatorResult {
  status: string                 // "pushed" | "partial" | "error"
  estimatorProjectId?: string
  mapping?: { projectId, phases, epics, stories, tasks }  // маппинг идентификаторов
  error?: string
}

interface GitLabExportResult {
  status: string                 // "pushed" | "ok"
  gitlabProjectId?: number
  gitlabProjectUrl?: string
  filesCount?: number
  warnings?: string[]
  error?: string
}
```

### 1.1.5. Нормативы

Поставляется с бэкенда в виде `NormTask[]` и дублируется клиенту. Публичный интерфейс фронта (домен):
- `id`, `title`, `category`, `difficultyLevel`, `baseHours`, `vibecodingHours`, `dor`, `dod`, `risksBlockers`, `scaleDescription`, `supportHoursMonthly`, `sheetName`, `dodItems`, `dorItems`.

### 1.1.6. Friction Matrix

```typescript
interface FrictionConfig { domains: DomainConfig[]; updatedAt?: string }
interface DomainConfig {
  domainCode: string; domainName: string
  params: FrictionParam[]
  relevance: Record<string, number>    // веса по категориям (0.0-1.0)
}
interface FrictionParam { code: string; name: string; options: FrictionOption[]; selectedIdx: number }
interface FrictionOption { label: string; value: number; impact: string }
```

### 1.1.7. GPU Калькулятор

```typescript
interface LLMModel { id, name, params, layers, kv_heads, head_dim, url, default_rps, default_latency, default_context_len }
interface GpuHardware { id, name, vram_gb }
interface SizingResult { model_name, weights_gb, kv_cache_gb, vram_gb, vcpu, ram_gb, gpu, batch, multi_gpu, avg_latency, quant }
```

### 1.1.8. Навигация

```typescript
type SectionTab =
  | "architecture" | "agents" | "skills" | "mcp" | "providers"
  | "gpucalc" | "norms" | "claude-md";

type DashboardTab = "schema" | "wbs" | "risks";
```

---

## 1.2. Типы бэкенда (Go)

### 1.2.1. AnalysisResponse (internal/api/types.go)

```go
type AnalysisResponse struct {
    Thoughts           []string
    PumlCode           string
    AnalysisSummary    string
    PresentationSlides []Slide
    Risks              []RiskItem
    UnrecognizedTech   []string
    MatchedTasks       []db.NormTask
    RecipeSteps        []string
    BDDScenario        string
    C1Context          *C4Diagram
    C2Containers       *C4Diagram
    WBSPhases          []WBSPhase
    WBSEpics           []WBSEpic
    WBSStories         []WBSStory
    WBSTasks           []WBSTask
    EstimatorProjectID string
    EstimatorMapping   *EstimatorMapping
    OpenAPISpec        string
    GitLabProjectID    int64   `json:"gitlabProjectId,omitempty"`
    GitLabProjectURL   string  `json:"gitlabProjectUrl,omitempty"`
}
```

### 1.2.2. Агентские сессии

```go
type AgentSession struct {
    ID        string
    Title     string          // 005_agent_thread_config
    UserID    string
    Provider  string
    Model     string
    SkillNames []string
    MCPNames  []string
    ClaudeMdPaths []string
    ProjectIDs []string
    CreatedAt time.Time
    UpdatedAt time.Time
}
type AgentMessage struct {
    ID, SessionID, Role, Content string
    ToolCalls json.RawMessage
    ToolResult string
    Model string
    TokensIn, TokensOut int
    CreatedAt time.Time
}
```

### 1.2.3. Нормативы (db.NormTask) и роли

```go
type NormTask struct {
    ID, Title, Category, CategoryID   string
    DifficultyLevel, DifficultyLevelID string
    BaseHours, VibecodingHours, SupportHoursMonthly float64
    DOR, DOD, RisksBlockers, ScaleDescription, SheetName string
    DODItems, DORItems []string
    ScalingCoefficients []ScalingCoefficient
}
```

Роли WBS вынесены в `frontend/src/domain/roles.ts` (ставки по умолчанию дублируются в `gitlab_export.go` для отчёта).

### 1.2.4. RBAC (internal/auth/auth.go)

```go
type Role string // "viewer" | "architect" | "catalog_editor" | "admin"
type Mode string // "oidc" | "dev"
type User  struct { Email string; Role Role; CreatedAt, UpdatedAt time.Time }
type Store struct { pool *pgxpool.Pool; adminEmails []string; cache map[string]cacheEntry }
```

### 1.2.5. MCP-сущности

```go
type Tool struct { Name, Description string; InputSchema InputSchema }
type AIProvider struct { Name, BaseURL, Model, APIKey string; Enabled, BuiltIn bool }
type Skill struct { Name, Dir string; SKILL *SkillManifest; Config *MCPConfig; Tools []Tool; Enabled bool }
```

---

## 1.3. База данных (PostgreSQL)

### 1.3.1. Таблицы (миграции `RunMigrations()`)

| Таблица | Назначение | Ключевые колонки |
|---------|-----------|------------------|
| `app_users` | RBAC-роли пользователей | email (PK), role (viewer/architect/catalog_editor/admin) |
| `saved_projects` | Проекты (результат + WBS) | id (UUID), author, requirements, result (JSONB) |
| `normative_tasks` | Каталог нормативов | id (TEXT PK), title, category_id, base_hours, vibecoding_hours |
| `categories` | Категории нормативов | id (UUID), name, parent_id |
| `difficulty_levels` | Уровни сложности | id (UUID), name, sort_order |
| `task_dod_items` / `task_dor_items` | DoD/DoR пункты | id, task_id, item_number, description |
| `task_scaling_coefficients` | Коэфф. масштабирования | id, task_id, multiplier, description, sort_order |
| `agent_sessions` | Сессии агента (+ thread config) | id, title, user_id, provider, model, skill_names, mcp_names, claude_md_paths, project_ids |
| `agent_messages` | Сообщения агента | id, session_id, role, content, tool_calls, tool_result, model, tokens_in/out |
| `friction_config` | Конфиг матрицы трения | id, config_json (JSONB), updated_at |
| `gpu_models` | Модели LLM | id, name, params, layers, kv_heads, head_dim, url, default_rps/latency/ctx |
| `gpu_hardware` | GPU оборудование | id, name, vram_gb |
| `wbs_*` | WBS v2 (архивна) | В т.ч. wbs_roles, wbs_projects — **не используются** в flat-модели |

Полная схема и миграции — в [08-database.md](08-database.md).