# ADR-018: NVIDIA GLM Pipeline + FCC Agent + C4 Architecture Split
> Номер в реестре: 018 (в тексте документа ранее значился как ADR-009).

**Статус:** Принято
**Дата:** 12 июля 2026 г.
**Автор:** Команда ArcSpace

## 1. Контекст

Текущая архитектура ArcSpace имеет следующие ограничения:

1. **Единственный монолитный промпт** — один AI-запрос генерирует всё сразу (C4, мысли, слайды, риски, BDD, рецепты). Это приводит к нестабильному качеству: модель пытается сделать всё одновременно.
2. **GitHub Models как единственный primary-провайдер** — нет fallback-цепочки с приоритетом.
3. **Нет rate-limiting** — при параллельных запросах от фронтенда можно дедосить API провайдера.
4. **FCC (Free Claude Code) агент спрятан в подменю дашборда** — хотя его агентный каркас (MCP tool calls, автономная работа с кодом) является ключевым ценностным предложением.
5. **Нет C4-декомпозиции** — все архитектурные уровни (контекст, контейнеры, компоненты, деплой) мешаются в одной схеме.
6. **Нет стриминга** — пользователь ждёт полного ответа, нет инкрементального вывода.
7. **Нет динамического управления токенами** — при большом PRD ответ обрезается.

## 2. Решение

### 2.1. Провайдеры: NVIDIA → GitHub → остальные

Добавить `nvidia` как первый built-in провайдер в `ProviderStore.mergeBuiltIn()`:

```go
{
    Name:    "nvidia",
    BaseURL: os.Getenv("NVIDIA_BASE_URL"),  // https://integrate.api.nvidia.com/v1
    Model:   "z-ai/glm-5.2",
    APIKey:  os.Getenv("NVIDIA_API_KEY"),
    Enabled: os.Getenv("NVIDIA_API_KEY") != "",
    BuiltIn: true,
},
```

Порядок провайдеров:
1. `nvidia` (z-ai/glm-5.2) — основной
2. `github_models` (gpt-4o-mini) — фолбэк при падении NVIDIA
3. `openrouter` — второй фолбэк
4. `ollama` — локальный фолбэк

### 2.2. Очередь запросов (Request Queue)

Реализовать semaphore-based queue в новом пакете `backend/internal/ai/request_queue.go`:

- Буферизированный канал `make(chan struct{}, N)` как семафор
- Параметры из env с дефолтами:
  - `AI_QUEUE_CONCURRENCY=2` (макс одновременных AI-запросов)
  - `AI_QUEUE_TIMEOUT=30s` (ждать в очереди перед 429)
  - `AI_QUEUE_CAPACITY=10` (макс размер очереди)
- Метод `Acquire(ctx) error` — ждёт с таймаутом
- Метод `Release()` — освобождает слот
- Обёртка в `Router.CompleteWithQueue(ctx, req) (*CompletionResponse, error)`

### 2.3. Разделение промптов по смыслу (C4 + декомпозиция)

Ввести `PromptType` enum и отдельные функции-билдеры:

| Тип | Уровень C4 | Назначение | MVP |
|-----|-----------|-----------|-----|
| `c1` | System Context | Акторы, внешние системы, границы | Да |
| `c2` | Containers | Приложения, БД, очереди, кэши, порты, сетевые зоны | Да |
| `c3` | Components | Внутренняя структура ключевого контейнера | Нет |
| `deploy` | Deploy | Физическая топология: AZ, ноды, поды, реплики | Нет |
| `sequence` | Sequence | Диаграмма последовательности сквозного сценария | Нет |
| `er` | ER | Структура таблиц, поля, связи, индексы | Нет |
| `api` | API Map | Дерево эндпоинтов REST/gRPC | Нет |
| `epics` | — | Декомпозиция на эпики с AC | Да |
| `stories` | — | User stories с архитектурным маппингом | Да |
| `tasks` | — | Задачи с нормативами + WBS-оценка | Да |
| `other` | — | Слайды, риски, BDD, рецепты | Да |

Каждый билдер принимает `(requirements string, context string) string` и возвращает самодостаточный промпт.

### 2.4. Динамическое управление токенами

Реализовать в `backend/internal/api/tokens.go`:

```
promptTokens  = countTokens(prompt)        // len/4 для MVP
available     = 16000 - promptTokens       // контекст 16k
maxTokens     = min(available, 12000)      // не больше 12k на ответ
if maxTokens < 4000:
    // Чанкинг — разбиваем на части, генерируем последовательно, склеиваем
    parts = ceil(12000 / available) + 1
```

Минимум 4000 токенов гарантируется на ответ.
Если не влезает — автоматический чанкинг с перекрытием контекста.

### 2.5. Multi-prompt AnalyzeHandler

Новый `AnalyzeHandler`:

1. `Acquire(queue)` → C1_Prompt → AI → парсим C1 → `Release(queue)`
2. `Acquire(queue)` → C2_Prompt(C1_context) → AI → парсим C2 → `Release(queue)`
3. `Acquire(queue)` → Epics_Prompt → AI → парсим эпики → `Release(queue)`
4. `Acquire(queue)` → Stories_Prompt(epics) → AI → парсим stories → `Release(queue)`
5. `Acquire(queue)` → Tasks_Prompt(stories) → AI → парсим tasks → `Release(queue)`
6. `Acquire(queue)` → Other_Prompt → AI → парсим остальное → `Release(queue)`
7. Агрегация в единый `AnalysisResponse`

Новый endpoint для on-demand генерации:
```
POST /api/diagram/{type}
```

Используется при клике на C3+ табы в UI.

### 2.6. Стриминг (SSE)

**OpenAI провайдер:**
- Новый метод `CompleteStream(ctx, req) (<-chan StreamChunk, error)`
- Использует `CreateChatCompletionStream` из go-openai

**FCC прокси (Anthropic → SSE):**
- Убрать блокировку `if areq.Stream { error }`
- При `stream: true` — SSE-поток в формате Anthropic Messages API:
  - `message_start`, `content_block_start`, `content_block_delta`, `message_delta`, `message_stop`
- Tool calls в стриме: `content_block_start` с `type: tool_use`

**Analyze стриминг:**
- При `stream: true` в AnalyzeReq — SSE с событиями по типам:
  - `event: c1`, `event: c2`, `event: epics`, `event: complete`

### 2.7. FCC Agent — отдельная страница

**Топ-навигация:**
```
┌──────────────────────────────────────────────────────────────────┐
│ AS ARCSPACE  │  Архитектура  │  Агенты  │  Тесты  │  ...кнопки  │
│              │  C1 | C2 | C3 | ...                              │
└──────────────────────────────────────────────────────────────────┘
```

**AgentPage** (новая страница):
- Три панели: FileTree (слева) | Chat (центр) | FilePreview (справа)
- Чат со стримингом SSE
- Поддержка tool calls (MCP): read_file, grep_search, list_dir и будущие
- Выбор модели из списка провайдеров
- Вкл/выкл провайдеров
- Просмотр скиллов и их тулов

**История сессий в PostgreSQL:**
```sql
CREATE TABLE agent_sessions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at  TIMESTAMPTZ DEFAULT now(),
    updated_at  TIMESTAMPTZ DEFAULT now()
);

CREATE TABLE agent_messages (
    id           BIGSERIAL PRIMARY KEY,
    session_id   UUID REFERENCES agent_sessions(id) ON DELETE CASCADE,
    role         TEXT NOT NULL,
    content      TEXT,
    tool_calls   JSONB,
    tool_result  TEXT,
    model        TEXT,
    tokens_in    INT DEFAULT 0,
    tokens_out   INT DEFAULT 0,
    created_at   TIMESTAMPTZ DEFAULT now()
);
```

### 2.8. Модели в FCC — из провайдеров, не хардкод

Текущий хардкод `const MODELS = [...]` в AgentPanel заменяется на динамический список:
- `GET /api/fcc/providers` — возвращает все провайдеры с их моделями
- `ModelRouter.Resolve()` маппит Claude-имена (opus/sonnet/haiku) на `provider/model`

По умолчанию:
- Default/Opus/Sonnet → `nvidia/z-ai/glm-5.2`
- Haiku → `github_models/gpt-4o-mini`

### 2.9. Изменения в AnalysisResponse

```go
type C4Diagram struct {
    PumlCode  string `json:"pumlCode"`
    Summary string `json:"summary"`
}

type AnalysisResponse struct {
    Thoughts           []string          `json:"thoughts"`
    PumlCode           string            `json:"pumlCode"`     // активная (C2)
    AnalysisSummary    string            `json:"analysisSummary"`
    PresentationSlides []Slide           `json:"presentationSlides"`
    Risks              []RiskItem        `json:"risks"`
    UnrecognizedTech   []string          `json:"unrecognizedTech"`
    MatchedTasks       []dbLib.NormTask  `json:"matchedTasks,omitempty"`
    RecipeSteps        []string          `json:"recipeSteps,omitempty"`
    BDDScenario        string            `json:"bddScenario,omitempty"`
    // Новые поля
    C1Context          *C4Diagram        `json:"c1Context,omitempty"`
    C2Containers       *C4Diagram        `json:"c2Containers,omitempty"`
    Epics              []EpicItem        `json:"epics,omitempty"`
    UserStories        []StoryItem       `json:"userStories,omitempty"`
}
```

## 3. Последствия

### Положительные:

- **GLM 5.2 генерирует качественные C4-диаграммы** — подтверждено тестом, модель понимает сложные архитектурные контексты.
- **Защита от DDoS API** — очередь лимитирует параллельные запросы, таймауты предотвращают зависания.
- **Разделение промптов повышает качество** — каждый промпт фокусируется на одной задаче, а не на всём сразу.
- **FCC Agent как first-class feature** — агентный каркас (MCP, tool calls, автономная работа с кодом) становится основным интерфейсом, а не подменю.
- **C4-декомпозиция** — 7 уровней архитектуры генерируются отдельно, что даёт более точные и читаемые схемы.
- **Стриминг** — пользователь видит ответ инкрементально, UX улучшается.
- **Экономия** — Claude Code CLI через FCC прокси работает на open-source моделях (NVIDIA/GLM), бесплатные токены NVIDIA NIM покрывают потребности одного разработчика.

### Отрицательные:

- **Multi-prompt анализ дольше** — вместо 1 AI-запроса делается 5-6 последовательных. Компенсируется очередью и кэшированием.
- **Сложность тестирования** — 11 типов промптов + их комбинации требуют больше тестов.
- **Зависимость от NVIDIA NIM** — при падении NVIDIA API нагрузка переходит на GitHub Models (платные токены).
- **Чанкинг токенов** — при очень больших PRD (>14k токенов) генерация разбивается на части, что может снижать связность результата.
- **История сессий в PostgreSQL** — новая миграция, дополнительная нагрузка на БД.

## 4. Альтернативы, которые рассматривались

### 4.1. Оставить монолитный промпт
Отклонено: GLM 5.2 показала лучшие результаты при фокусировке на одной задаче. Монолитный промпт приводил к пропуску секций.

### 4.2. Использовать OpenRouter вместо NVIDIA
Отклонено: NVIDIA NIM предоставляет бесплатный лимит токенов (до 40 req/min), что экономически эффективнее для MVP.

### 4.3. Сделать AgentPage простым чатом без файлового дерева
Отклонено: Для полноценной замены Claude Code нужен просмотр и навигация по файлам проекта. FileTree + FilePreview дают визуальный контекст, который MCP-тулы не могут предоставить в чистом тексте.

## 5. Связанные ADR

- **ADR-005** — Multi-Provider AI Router (расширяется добавлением NVIDIA)
- **ADR-006** — Air-Gapped LLM контур (vLLM остаётся как четвёртый фолбэк)
- **ADR-004** — C4 Model (расширяется на 7 C4-уровней)

## 6. План реализации

### Фаза 1: NVIDIA + Queue (шаги 1-4)
- providers.go — nvidia провайдер
- request_queue.go — semaphore queue
- router.go — CompleteWithQueue

### Фаза 2: Промпты + токены (шаги 5-8)
- prompt_types.go — PromptType + билдеры
- prompts.go — рефакторинг
- tokens.go — динамические токены
- types.go — новые типы

### Фаза 3: Multi-prompt анализ (шаги 9-10)
- handlers.go — новый AnalyzeHandler + DiagramHandler
- main.go — роут /api/diagram/

### Фаза 4: Стриминг (шаги 11-12)
- openai_compatible.go — CompleteStream
- anthropic_proxy.go — SSE

### Фаза 5: Фронтенд навигация (шаги 13-16)
- App.tsx, Header.tsx — комбо-табы
- DashboardPage.tsx — C4-подтабы
- types.ts — новые типы

### Фаза 6: AgentPage (шаги 17-24)
- AgentPage.tsx, FileTree.tsx, FilePreview.tsx
- AgentPanel.tsx — стриминг + динамические модели
- api.ts, useAgentSession.ts, useFileTree.ts
- Миграция БД для agent_sessions

### Фаза 7: Документация (шаг 25)
- docs/fcc-claude-setup.md
