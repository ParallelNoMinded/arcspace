# План миграции: Go-бэкенд + рефакторинг architecture/

## Общая стратегия

- Go — единственный бэкенд
- Node.js (server.ts) удаляем
- Фронтенд (Vite) проксирует /api/* на Go :8080
- Вызов Supabase переносим из браузера в Go
- architecture/ переписываем с Manzerok на ArcSpace

---

## Фаза 1 — Переключить фронтенд на Go-бэкенд

### 1.1 `vite.config.ts` — добавить proxy на Go
```ts
server: {
  proxy: {
    '/api': { target: 'http://localhost:8080', changeOrigin: true }
  }
}
```

### 1.2 `package.json` — очистить
```json
{
  "name": "arcspace",
  "version": "0.1.0",
  "scripts": {
    "dev": "vite",
    "build": "vite build",
    "preview": "vite preview",
    "lint": "tsc --noEmit"
  },
  "dependencies": {
    "@tailwindcss/vite": "^4.1.14",
    "@vitejs/plugin-react": "^5.0.4",
    "lucide-react": "^0.546.0",
    "motion": "^12.23.24",
    "react": "^19.0.1",
    "react-dom": "^19.0.1",
    "vite": "^6.2.3"
  },
  "devDependencies": {
    "tailwindcss": "^4.1.14",
    "typescript": "~5.8.2"
  }
}
```
Удалить: express, tsx, esbuild, dotenv, @google/genai, @supabase/supabase-js, openai, @types/express, @types/node, autoprefixer

### 1.3 `src/App.tsx` — переписать импорты и вызовы

**Удалить строки:**
- Строка 23: `import { ALL_NORMS, NormItem } from "./data/mockTasks";`
- Строка 26: `import { supabase } from "./lib/supabaseClient";`
- Весь `useEffect` (строки 142-210) с вызовом `supabase.from("normative_tasks").select()`

**Добавить:**
```ts
interface NormItem {
  id: string;
  title: string;
  category: string;
  description: string;
  recipe: string[];
  bdd: string;
  traditionalHours: number;
  vibecodingHours: number;
}
```

**Заменить useEffect на:**
```ts
useEffect(() => {
  const fetchNormativeTasks = async () => {
    try {
      setIsDbLoading(true);
      const response = await fetch("/api/normative-tasks");
      if (!response.ok) throw new Error("Failed to fetch");
      const data: NormItem[] = await response.json();
      setAllNorms(data);
    } catch (err) {
      console.error("Failed to load norms from backend:", err);
    } finally {
      setIsDbLoading(false);
    }
  };
  fetchNormativeTasks();
}, []);
```

**Заменить в строке 540:**
```ts
const activeSelectedNorm = allNorms.find(n => n.id === selectedNormId) || allNorms[0];
```
(убрать `|| ALL_NORMS[0]`)

### 1.4 Удалить файлы
- `server.ts`
- `src/lib/aiClient.ts`
- `src/lib/supabaseClient.ts`
- `src/data/mockTasks.ts`

### 1.5 `.env` — очистить
Удалить `VITE_SUPABASE_URL`, `VITE_SUPABASE_ANON_KEY`, `VITE_AI_BASE_URL`, `VITE_AI_API_KEY`, `VITE_AI_MODEL_NAME`

Оставить только:
```env
SUPABASE_URL=
SUPABASE_SERVICE_ROLE_KEY=
GOOGLE_GENERATIVE_AI_API_KEY=
AI_BASE_URL=
AI_API_KEY=
AI_MODEL_NAME=
SERVER_PORT=8080
```

### 1.6 `backend/cmd/server/main.go` — добавить эндпоинт `/api/normative-tasks`

Новый хендлер + структура:
```go
type NormTask struct {
    ID              string   `json:"id"`
    Title           string   `json:"title"`
    Category        string   `json:"category"`
    Description     string   `json:"description"`
    Recipe          []string `json:"recipe"`
    BDD             string   `json:"bdd"`
    TraditionalHours float64 `json:"traditionalHours"`
    VibecodingHours  float64 `json:"vibecodingHours"`
}

func normativeTasksHandler(dbConn *db.Client) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if dbConn != nil {
            rows, err := dbConn.Pool.Query(r.Context(), `
                SELECT nt.id, nt.title, d.name, nt.definition_of_ready,
                       nt.base_hours_traditional, nt.base_hours_vibecoding
                FROM normative_tasks nt
                JOIN domains d ON d.id = nt.domain_id
            `)
            if err == nil {
                defer rows.Close()
                var tasks []NormTask
                for rows.Next() {
                    var t NormTask
                    if err := rows.Scan(&t.ID, &t.Title, &t.Category, &t.Description, &t.TraditionalHours, &t.VibecodingHours); err != nil {
                        continue
                    }
                    // fetch recipes
                    t.Recipe = fetchRecipes(dbConn, r.Context(), t.ID)
                    tasks = append(tasks, t)
                }
                if tasks != nil {
                    json.NewEncoder(w).Encode(tasks)
                    return
                }
            }
        }
        // Fallback: return hardcoded norms from mockTasks.ts
        json.NewEncoder(w).Encode(getFallbackNorms())
    }
}
```

Фолбэк-нормы (те же, что в mockTasks.ts) — встроить в `backend/internal/db/norms_fallback.go`.

---

## Фаза 2 — Архитектурная документация

### 2.1 ADR (29 файлов)

**Удалить (26 файлов):**
```
adr-001.md adr-002.md adr-003.md adr-004.md adr-005.md
adr-006.md adr-007.md adr-008.md adr-009.md adr-010.md
adr-011.md adr-012.md adr-013.md adr-014.md adr-015.md
adr-016.md adr-017.md adr-018.md adr-019.md
adr-021.md adr-022.md adr-023.md adr-024.md adr-025.md
adr-026.md adr-027.md
```

**Оставить и переписать:**
- `ADR-020` — переименовать в "Structured Output Standard (Gemini)", обновить контекст под ArcSpace
- `ADR-028` — переписать как "MVP Scope: D2 + WBS + CSV → Доля"
- `ADR-029` — переписать как "Air-Gapped LLM контур (vLLM) + Presidio (TBD)"

**Новые ADR (создать):**
- `ADR-030` — Выбор Go как единого бэкенда
- `ADR-031` — D2 + C4 Model для архитектурных диаграмм
- `ADR-032` — Multi-provider AI Router (Google → OpenAI → vLLM)
- `ADR-033` — Air-gapped LLM контур
- `ADR-034` — WBS-каталог в Supabase с BDD-сценариями
- `ADR-035` — Экспорт смет в CSV / «Доля»

### 2.2 D2-диаграммы (перерисовать)

#### `c1_context.d2`
```d2
direction: right

user: "Системный Архитектор / BDM" {
  shape: person
  style.fill: "#f97316"
}

subgraph arcspace "Контур Приложения ArcSpace" {
  ui: "Frontend UI (Vite + React)" {
    style.fill: "#1e3a8a"
  }
  
  api: "Backend API (Go / Port 8080)" {
    style.fill: "#1e3a8a"
  }
  
  d2_cli: "D2 Compiler CLI" {
    style.fill: "#1e3a8a"
  }
}

subgraph storage "Слой Хранения" {
  supabase: "Supabase DB (PostgreSQL)" {
    shape: cylinder
    style.fill: "#047857"
  }
}

subgraph ai_zone "Изолированный ИИ-Контур" {
  llm: "Local LLM (vLLM)" {
    shape: cloud
    style.fill: "#0ea5e9"
  }
}

user -> ui: "HTTPS"
ui -> api: "REST /api/*"
api -> d2_cli: "exec d2 --layout=elk"
api -> supabase: "TCP 5432"
api -> llm: "OpenAI-compatible API"
```

#### `c2_container.d2`
Бэкенд Go (net/http):
- AI Router (Google / OpenAI / Ollama / vLLM)
- D2 Renderer (d2 --layout=elk)
- Supabase Client (pgx pool)
- CSV Exporter

Данные:
- PostgreSQL (Supabase): normative_tasks, domains, task_recipes, task_bdd_scenarios

#### `er_diagram.d2`
```d2
normative_tasks: {
  id: UUID PK
  title: TEXT
  domain_id: UUID FK
  definition_of_ready: TEXT
  complexity_level: TEXT
  base_hours_traditional: FLOAT
  base_hours_vibecoding: FLOAT
}

domains: {
  id: UUID PK
  name: TEXT
}

task_recipes: {
  id: UUID PK
  task_id: UUID FK
  step_number: INT
  instruction: TEXT
}

task_bdd_scenarios: {
  id: UUID PK
  task_id: UUID FK
  scenario_title: TEXT
  given_clause: TEXT
  when_clause: TEXT
  then_clause: TEXT
}

domains.id <-> normative_tasks.domain_id
normative_tasks.id <-> task_recipes.task_id
normative_tasks.id <-> task_bdd_scenarios.task_id
```

#### `deployment_onprem.d2`
- 1 Deployment: Backend API (Go) — 2 реплики
- 1 StatefulSet: PostgreSQL / Supabase
- 1 Deployment: vLLM (GPU node, air-gapped)
- HashiCorp Vault для секретов
- Один сетевой контур, без внешних DNS

#### `deployment_cloud.d2` — удалить (ArcSpace = on-prem только)

#### `sequence_unified.d2`
```
User → Frontend: ввод requirements
Frontend → Go API: POST /api/analyze
Go API → AI Router: запрос к LLM
AI Router → vLLM: генерация D2 + WBS
vLLM → Go API: JSON {d2Code, thoughts, analysisSummary}
Go API → D2 CLI: рендер SVG
Go API → Frontend: {d2Code, svg, analysisSummary}
Frontend → Go API: GET /api/normative-tasks (для карточки WBS)
Go API → Supabase: SELECT ... JOIN task_recipes
Go API → Frontend: нормированные задачи
User → Frontend: экспорт CSV
Frontend → User: CSV → «Доля»
```

#### `dfd_mobile_app_ai_service.d2` — удалить

### 2.3 OpenAPI spec (`api/openapi.yaml`)

```yaml
openapi: 3.0.3
info:
  title: ArcSpace Architecture API
  version: 0.1.0
servers:
  - url: http://localhost:8080
paths:
  /api/health:
    get:
      summary: Health check
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema:
                type: object
                properties:
                  status: { type: string }
                  mode: { type: string }
  /api/analyze:
    post:
      summary: Analyze requirements and generate D2 diagram
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              properties:
                requirements: { type: string }
      responses:
        '200':
          description: Analysis result
          content:
            application/json:
              schema:
                type: object
                properties:
                  thoughts: { type: array, items: { type: string } }
                  d2Code: { type: string }
                  analysisSummary: { type: string }
                  presentationSlides:
                    type: array
                    items:
                      type: object
                      properties:
                        title: { type: string }
                        points: { type: array, items: { type: string } }
  /api/render-d2:
    post:
      summary: Render D2 code to SVG
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              properties:
                code: { type: string }
      responses:
        '200':
          description: SVG output
          content:
            application/json:
              schema:
                type: object
                properties:
                  svg: { type: string }
                  error: { type: string }
  /api/normative-tasks:
    get:
      summary: List all normative tasks with recipes
      responses:
        '200':
          description: Array of normative tasks
          content:
            application/json:
              schema:
                type: array
                items:
                  type: object
                  properties:
                    id: { type: string }
                    title: { type: string }
                    category: { type: string }
                    description: { type: string }
                    recipe: { type: array, items: { type: string } }
                    bdd: { type: string }
                    traditionalHours: { type: number }
                    vibecodingHours: { type: number }
```

### 2.4 `report/report.md`

Переписать заголовок и содержимое:
- Введение: ArcSpace — инструмент архитектора
- C1 Context: пользователь → ArcSpace → Supabase + vLLM
- C2 Containers: Go + React + D2 + Supabase
- ER-модель: normative_tasks
- Deployment: on-prem K8s
- Sequence: requirements → D2 → WBS → CSV
- ADR summary

### 2.5 `README.md` в `architecture/`
Обновить: убрать Manzerok, описать ArcSpace

### 2.6 SVG/PNG
Перерендерить через `d2 --layout=elk` после обновления D2-файлов.

### 2.7 `.gitlab-ci.yml`
- stage `test`: `go test ./...`
- stage `build-backend`: `go build ./cmd/server`
- stage `build-diagrams`: `d2 --layout=elk` (оставить)
- stage `deploy`: GitLab Pages (оставить)

---

## Фаза 3 — Удалить мёртвый код

Файлы для удаления:
- `server.ts`
- `src/lib/aiClient.ts`
- `src/lib/supabaseClient.ts`
- `src/data/mockTasks.ts`
- `architecture/docs/diagrams/dfd_mobile_app_ai_service.d2`
- `architecture/docs/backlog_schema/`

---

## Фаза 4 — Валидация

```bash
# Go tests
cd backend && go test ./...

# Frontend build
cd .. && npm run build

# Dev mode
npm run dev    # Vite на порту 3000, Go на 8080
```

---

## Ключевые файлы для изменений

| Файл | Действие |
|------|----------|
| `vite.config.ts` | Добавить proxy |
| `package.json` | Удалить зависимости |
| `.env` | Удалить VITE_* ключи |
| `src/App.tsx` | Убрать Supabase client, заменить fetch |
| `server.ts` | Удалить |
| `src/lib/aiClient.ts` | Удалить |
| `src/lib/supabaseClient.ts` | Удалить |
| `src/data/mockTasks.ts` | Удалить |
| `backend/cmd/server/main.go` | + /api/normative-tasks |
| `backend/internal/db/norms_fallback.go` | Создать (хардкод-нормы) |
| `architecture/adr/*` | Оставить 020/028/029, удалить остальные, добавить 030-035 |
| `architecture/docs/diagrams/*.d2` | Перерисовать все |
| `architecture/api/openapi.yaml` | Переписать |
| `architecture/report/report.md` | Переписать |
| `architecture/README.md` | Переписать |
