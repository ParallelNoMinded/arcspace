# 1. Сущности ArcSpace

## 1.1. Типы фронтенда (TypeScript)

### 1.1.1. Анализ и архитектура

```typescript
// Узловые типы анализа
interface AnalysisData {
  thoughts: string[]                    // Лог выполнения пайплайна
  pumlCode: string                      // PlantUML код (C2 контейнеры)
  analysisSummary: string               // Краткое описание архитектуры
  presentationSlides: Slide[]           // 5+ слайдов для презентации
  risks: RiskItem[]                     // Выявленные риски
  unrecognizedTech: string[]           // Технологии не из каталога нормативов
  matchedTasks?: NormItem[]            // Найденные нормативы
  recipeSteps?: string[]               // Шаги внедрения
  bddScenario?: string                 // BDD-сценарий
  c1Context?: C4Diagram                // Системный контекст (C1)
  c2Containers?: C4Diagram             // Контейнеры (C2)
  wbsPhases?: WBSPhase[]               // Фазы WBS
  wbsEpics?: WBSEpic[]                 // Эпики WBS
  wbsStories?: WBSStory[]              // Истории WBS
  wbsTasks?: WBSTask[]                 // Задачи WBS
}

interface Slide {
  title: string                        // Заголовок слайда
  points: string[]                     // Буллет-пункты
}

interface RiskItem {
  id: string                           // RISK-001
  title: string                        // Название технологии/риска
  description: string                  // Описание
  source: string                       // Из какого требования PRD
  status: "pending" | "resolved"      // Статус
  resolution?: "norm" | "client_risk" // Решение
  resolvedTo?: string                  // ID норматива
}

interface TechMapping {
  tech: string                         // Название технологии
  action: "norm" | "client_risk"      // Действие
  newNorm?: {                          // Новый норматив
    title: string
    category: string
    description: string
    dod: string[]
    dor: string[]
    traditionalHours: number
    vibecodingHours: number
  }
}
```

### 1.1.2. C4 Диаграммы

```typescript
interface C4Diagram {
  pumlCode: string                     // PlantUML @startuml..@enduml
  openapiSpec?: string                 // OpenAPI/YAML спецификация
  summary: string                      // Описание диаграммы
}

type C4Tab = "c1" | "c2" | "c3" | "deploy" | "sequence" | "er" | "api";
```

### 1.1.3. WBS (Work Breakdown Structure)

```typescript
interface WBSPhase {
  id: string; projectId: string
  name: string; description?: string
  startDate?: string; endDate?: string
  orderIndex: number
}
interface WBSEpic {
  id: string; phaseId: string
  name: string; description?: string
  businessValue?: string; orderIndex: number
}
interface WBSStory {
  id: string; epicId: string
  name: string; description?: string
  acceptanceCriteria?: string; constraints?: string
  complexityLabel?: string; orderIndex: number
}
interface WBSTask {
  id: string; storyId: string
  name: string; description?: string
  estimatedHours: number
  roleId?: string; roleName?: string
  dailyHours?: number; customRate?: number
  riskMultiplier?: number
  acceptanceCriteria?: string; constraints?: string
  startDate?: string; endDate?: string
  predecessorTaskId?: string; orderIndex: number
}

interface WBSFlatData {
  phases: WBSPhase[]
  epics: WBSEpic[]
  stories: WBSStory[]
  tasks: WBSTask[]
}
```

### 1.1.4. Нормативы

```typescript
interface NormItem {
  id: string                           // SEC-OP-01, RAG-OP-03 и т.д.
  title: string                        // Название
  category: string                     // Категория
  difficultyLevel: string              // Базовый / С опциями / Продвинутый
  baseHours: number                    // Часы (традиционные)
  vibecodingHours: number              // Часы (vibecoding)
  dor: string                          // Definition of Ready
  dod: string                          // Definition of Done
  risksBlockers: string                // Риски и блокеры
  scaleDescription: string             // Описание масштабирования
  supportHoursMonthly: number          // Часы поддержки в месяц
  sheetName: string
  recipe?: string[]                    // Рецепт внедрения
  bdd?: string                         // BDD-сценарий
  dodItems: string[]                   // DoD пункты (массив)
  dorItems: string[]                   // DoR пункты (массив)
  scalingCoefficients?: ScalingCoefficient[]
}
```

### 1.1.5. Friction Matrix

```typescript
interface FrictionConfig {
  domains: DomainConfig[]
  updatedAt?: string
}
interface DomainConfig {
  domainCode: string                   // A, B, C, D, E, F
  domainName: string                   // Название
  params: FrictionParam[]              // Параметры
  relevance: Record<string, number>    // Веса по категориям (0.0-1.0)
}
interface FrictionParam {
  code: string                         // A1, A2, ..., F3
  name: string
  options: FrictionOption[]            // 3 варианта
  selectedIdx: number                  // Выбранный индекс (0, 1, 2)
}
interface FrictionOption {
  label: string                        // Описание
  value: number                        // 0.0 - 0.50
  impact: string                       // Описание влияния
}
```

### 1.1.6. GPU Калькулятор

```typescript
interface LLMModel {
  id: string; name: string; params: number
  layers: number; kv_heads: number; head_dim: number
  url: string; default_rps: number
  default_latency: number; default_context_len: number
}
interface GpuHardware {
  id: string; name: string; vram_gb: number
}
interface CalculateRequest {
  model_ids: string[]; target_rps: number
  avg_latency: number; context_length: number
  quant?: number                        // 4 | 8 | 16
}
interface SizingResult {
  model_name: string; weights_gb: number
  kv_cache_gb: number; vram_gb: number
  vcpu: number; ram_gb: number
  gpu: string; batch: number
  multi_gpu: number; avg_latency: number
  quant: number
}
```

### 1.1.7. Навигация

```typescript
type SectionTab = 
  | "architecture" | "agents" 
  | "tests" | "gpucalc" 
  | "norms" | "skills" 
  | "mcp" | "providers";
```

---

## 1.2. Типы бэкенда (Go)

### 1.2.1. AnalysisResponse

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
}
```

### 1.2.2. Агентские сессии

```go
type AgentSession struct {
    ID        string
    CreatedAt time.Time
    UpdatedAt time.Time
}
type AgentMessage struct {
    ID             int64
    SessionID      string
    Role           string        // user | assistant | tool
    Content        string
    ToolCalls      json.RawMessage
    ToolResult     string
    Model          string
    TokensIn       int
    TokensOut      int
    CreatedAt      time.Time
}
```

### 1.2.3. Нормативы (db.NormTask)

```go
type NormTask struct {
    ID, Title, Category, CategoryID string
    DifficultyLevel, DifficultyLevelID string
    BaseHours, VibecodingHours, SupportHoursMonthly float64
    DOR, DOD, RisksBlockers, ScaleDescription, SheetName string
    DODItems                            []string
    DORItems                            []string
    ScalingCoefficients                 []ScalingCoefficient
}
```

### 1.2.4. MCP-сущности

```go
type Tool struct {
    Name, Description string
    InputSchema       InputSchema
}
type AIProvider struct {
    Name, BaseURL, Model, APIKey string
    Enabled, BuiltIn             bool
}
type Skill struct {
    Name, Dir string
    SKILL     *SkillManifest
    Config    *MCPConfig
    Tools     []Tool
    Enabled   bool
}
```

---

## 1.3. База данных (PostgreSQL)

### 1.3.1. Таблицы

| Таблица | Назначение | Ключевые колонки |
|---------|-----------|------------------|
| `normative_tasks` | Каталог нормативов | id (TEXT PK), title, category_id, base_hours, vibecoding_hours |
| `categories` | Категории нормативов | id (UUID), name, parent_id |
| `difficulty_levels` | Уровни сложности | id (UUID), name, sort_order |
| `task_dod_items` | DoD пункты норматива | id, task_id (FK), item_number, description |
| `task_dor_items` | DoR пункты норматива | id, task_id (FK), item_number, description |
| `task_scaling_coefficients` | Коэфф. масштабирования | id, task_id (FK), multiplier, sort_order |
| `agent_sessions` | Сессии агента | id (UUID), created_at, updated_at |
| `agent_messages` | Сообщения агента | id (BIGSERIAL), session_id (FK), role, content, tokens_in, tokens_out |
| `friction_config` | Конфиг матрицы трения | id (BIGSERIAL), config_json (JSONB), updated_at |
| `gpu_models` | Модели LLM | id (UUID), name, params, layers, kv_heads, head_dim, url |
| `gpu_hardware` | GPU оборудование | id (UUID), name, vram_gb |
| `saved_projects` | Сохранённые проекты | id (UUID), author, requirements, result (JSONB), created_at, updated_at |
| `wbs_roles` | Роли WBS | id, slug, name, label_ru, default_rate |
| `wbs_projects` | Проекты WBS | id, name, client_name, status |
| `wbs_tasks` | Задачи WBS | id, epic_id (FK), estimated_hours, role_id (FK) |

Полная схема со связями — в [08-database.md](08-database.md).
