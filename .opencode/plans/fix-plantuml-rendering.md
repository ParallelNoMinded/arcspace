# Fix PlantUML Rendering in Architecture Section

## Step 1: Rewrite DEFAULT_PUML_CODE in useAnalyze.ts

**File:** `frontend/src/hooks/useAnalyze.ts`

Replace the entire `DEFAULT_PUML_CODE` constant (lines 27-62).

**Current (broken):**
```ts
const DEFAULT_PUML_CODE = `direction: right
Client: "Voice User" { shape: person }
...
VoiceBot -> PostgreSQL: "SQL"
`;
```

**Replacement (valid C4-PlantUML):**
```ts
const DEFAULT_PUML_CODE = `@startuml
!include <C4/C4_Container>
LAYOUT_TOP_DOWN()

Person(employee, "Сотрудник", "Пользователь системы")
Person(admin, "Администратор", "Управляет системой")

System_Boundary(platform, "ArcSpace Platform") {
    Container(api_gw, "API Gateway", "Kong", "Маршрутизация запросов, авторизация")
    Container(auth_svc, "Auth Service", "Go / JWT", "Управление сессиями и токенами")
    Container(core, "Core Engine", "Go", "Бизнес-логика и оркестрация")
    Container(rag, "RAG Orchestrator", "Python / LangChain", "Генерация с дополнением контекста")
    ContainerDb(vector_db, "Vector DB", "pgvector / PostgreSQL 16", "Семантический поиск")
}

System_Ext(crm, "CRM System", "Внешняя CRM")
System_Ext(telephony, "Telephony System", "SIP-телефония")

Rel(employee, api_gw, "HTTPS запросы", "HTTPS")
Rel(admin, api_gw, "Управление", "HTTPS")
Rel(api_gw, auth_svc, "Валидация", "gRPC:50051")
Rel(api_gw, core, "Прокси-роутинг", "gRPC:50052")
Rel(core, rag, "Запрос контекста", "gRPC:50053")
Rel(rag, vector_db, "Семантический поиск", "SQL:5432")
Rel(core, crm, "Синхронизация", "REST API")
Rel(core, telephony, "SIPREC запись", "SIP")

SHOW_LEGEND()
@enduml
`;
```

**Why:** The old format (`direction: right`, `{ shape: person }`) is not valid PlantUML C4 syntax. The new code uses `@startuml`, `!include <C4/C4_Container>`, `Person()`, `Container()`, `Rel()` macros which render correctly with PlantUML jar.

---

## Step 2: Add @startuml/@enduml wrapper in handlers_render.go

**File:** `backend/internal/api/handlers_render.go`

**Change 1:** In `RenderHandler()`, before `postProcessPuml()`, add:
```go
// Wrap in @startuml/@enduml if missing
if !strings.Contains(req.Code, "@startuml") {
    req.Code = "@startuml\n" + req.Code + "\n@enduml"
}
```

**Change 2:** In `postProcessPuml()`, at the end before `return`, add:
```go
// Ensure @enduml exists if @startuml is present
if strings.Contains(code, "@startuml") && !strings.Contains(code, "@enduml") {
    code += "\n@enduml"
}
```

**Why:** AI-generated code may miss the wrapping. The backend should auto-wrap to prevent render failures.

---

## Step 3: Add "Reset Default" button in SVGCanvas.tsx

**File:** `frontend/src/components/SVGCanvas.tsx`

**Change 1:** Add `onResetDefault?: () => void` to `SVGCanvasProps` interface.

**Change 2:** Add button in the toolbar next to "Справка":
```tsx
<button
  onClick={() => onResetDefault?.()}
  className="text-[10px] text-muted hover:text-accent font-mono px-2 py-1 border border-subtle rounded"
>
  Сброс
</button>
```

**Change 3:** In the error/empty state, show a more helpful message:
- Instead of "Ожидание рендеринга..." → "Синтаксическая ошибка в PlantUML коде. Проверьте наличие @startuml и корректность синтаксиса."
- Add a "Сбросить" button in the error state.

---

## Step 4: Add @startuml enforcement in prompts_c4.go

**File:** `backend/internal/api/prompts_c4.go`

In `C4PromptForType()`, add to the end of the returned string:
```
ВАЖНО: Начинай ответ с @startuml и заканчивай @enduml.
Никаких пояснений, только код PlantUML между @startuml и @enduml.
```

---

## Step 5: Wrap AI response in analyze_ai.go or postproc

**File:** `backend/internal/api/handlers_analysis_helpers.go` (or similar)

In `parseC4Response()` — after extracting the PlantUML code section, ensure it has @startuml prefix and @enduml suffix. If the AI returns code fences (```), strip them and extract only the content between @startuml and @enduml.

---

## Verification

```bash
# Backend
cd backend && go build ./...

# Frontend
cd frontend && npx tsc --noEmit

# Test default rendering
# Start backend, open http://localhost:8080,
# The initial architecture section should show a valid C4 diagram
```
