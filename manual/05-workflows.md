# 5. Сценарии пользователя

## Сценарий 1: Новый анализ PRD (основной)

**Цель:** Загрузить требования, получить архитектурную схему, WBS-декомпозицию и презентацию.

### Шаг 1: Ввод требований

```
Страница: LandingPage
─────────────────────────────────────────────────────────────
Действие: Открыть браузер → загрузить http://localhost:8080
Видит:   Приветственный экран с лого "ARC SPACE",
         полем ввода, зоной drag-and-drop
Действие: Перетащить .md файл или написать PRD в textarea
Видит:   Счётчик символов, имя файла (если загружали)
Фронтенд: Сохраняет requirementsInput в стейте
         (useState в LandingPage)
Бэкенд:   Пока не задействован
─────────────────────────────────────────────────────────────
```

### Шаг 2: Выбор провайдера AI

```
Страница: ProviderSelectPage
─────────────────────────────────────────────────────────────
Действие: Нажать "Анализировать PRD"
Видит:   Переход на страницу с сеткой AI-провайдеров
         (NVIDIA, OpenRouter, Groq, Ollama, GitHub Models)
Фронтенд: GET /api/fcc/providers → ProviderInfo[]
         Отображает карточки провайдеров
Действие: Выбрать провайдера (клик по карточке)
         → ввести API-ключ, сменить модель (опционально)
Действие: Нажать "Далее"
Фронтенд: POST /api/fcc/providers/{name} (save credentials)
→ переходит на AnalyzingPage
─────────────────────────────────────────────────────────────
```

### Шаг 3: Анализ

```
Страница: AnalyzingPage
─────────────────────────────────────────────────────────────
Видит:   Анимированный экран с thought-шагами
         (пройденные ✓, текущий спиннер, будущие ○)
         Прогресс-бар, анимация частиц

Бэкенд:  POST /api/analyze/stream { requirements, provider }
         StreamAnalyzeHandler:
         1. Acquire() из request_queue
         2. runPipeline():
            ├─ C1: System Context → AI → C1Diagram
            ├─ C2: Containers → AI → C2Diagram
            ├─ WBS: → AI → фазы/эпики
            └─ Other: слайды, риски, BDD → AI
         3. runPostProcessing():
            └─ enrichPumlCode() → DB lookup → MatchedTasks

SSE:     event: start
         event: thought (×N)
         event: c1 { pumlCode, summary }
         event: c2 { pumlCode, summary }
         event: wbsextract { wbsPhases, wbsEpics }
         event: other { slides, risks, bdd }
         event: done { full AnalysisResponse }

Фронтенд: Принимает SSE, обновляет AnalyzerOverlay
         Сохраняет AnalysisData в useAnalyze hook
─────────────────────────────────────────────────────────────
```

### Шаг 4: Dashboard — просмотр C4-схем

```
Страница: DashboardPage (activeSection="architecture")
─────────────────────────────────────────────────────────────
Видит:   C4 Tab Bar: C1, C2, C3, Deploy, Seq, ER, API
         Dashboard Tab Bar: Схема | WBS | BDD | Риски
         SVG-диаграмма C1 справа, код PlantUML слева

Действие: Переключать C1/C2/C3...
         C1 — System Context (автоматически)
         C2 — Containers (автоматически)
         C3+ — генерируются по запросу (POST /api/diagram/{type})

Действие: Клик по узлу SVG → перетаскивание
Бэкенд:   Чисто фронтенд: редактирование SVG через DOM
         (перезапись координат в тэгах g/rect/path)

Действие: Двойной клик по узлу → NodeEditModal
         → изменить label или Technology ID

Действие: Кнопка "Экспорт SVG" → скачать .svg
         Кнопка "Экспорт PNG" → скачать .png

Действие: Редактировать PlantUML код слева
         → авто-рендер через 500ms debounce
         POST /api/render-puml { code } → { svg }
─────────────────────────────────────────────────────────────
```

### Шаг 5: WBS-декомпозиция

```
Страница: DashboardPage → вкладка "WBS"
─────────────────────────────────────────────────────────────
Видит:   WBS-дерево: фазы → эпики → истории → задачи
         Сводка: N фаз, M эпиков, K задач, всего часов, стоимость

Действие: Нажать "Фазу" → PhaseDialog → заполнить Name, Dates
         → фаза появляется в дереве
Действие: Нажать "+" на фазе → EpicDialog → Name, Business value
Действие: Нажать "+" на эпике → StoryDialog → Name, Complexity
Действие: Нажать "+" на истории → TaskDialog → Name, Hours, Role

Действие: Перетащить строки (drag-n-drop через @dnd-kit)

Действие: "Перегенерировать задачи"
         POST /api/projects/{id}/wbs-flat/generate-tasks
         → AI генерирует задачи для историй

Действие: "Экспорт" → CSV / Excel / TXT / PDF
         Чисто фронтенд (js-генерация файлов)

Действие: "В Долю"
         POST /api/projects/{id}/wbs-flat/push-to-estimator
         → отправляет WBS во внешний сервис оценки

Действие: "Сохранить в базу"
         PUT /api/projects/{id}/wbs-flat
         → сохраняет WBS в saved_projects.result
─────────────────────────────────────────────────────────────
```

### Шаг 6: BDD-тест и риски

```
Страница: DashboardPage → вкладка "BDD-тест"
─────────────────────────────────────────────────────────────
Действие: Выбрать норматив → нажать "Запустить BDD-тест"
POST /api/bdd/evaluate { normId, bdd, normTitle }
→ { pass, logs, bdd }

Видит:   pass/fail + лог выполнения

Страница: DashboardPage → вкладка "Риски"
─────────────────────────────────────────────────────────────
Видит:   Список unrecognizedTech (технологии не из каталога)

Действие: Для каждой технологии:
         — "Норматив": AddNormModal → создать новый норматив
         — "Риск": пометить как client_risk

Действие: "Перегенерировать схему"
         POST /api/re-analyze { requirements, techMappings }
         → C1 и C2 обновляются с учётом маппингов
─────────────────────────────────────────────────────────────
```

### Шаг 7: Презентация (слайды)

```
Страница: DashboardPage → кнопка "Защита (Слайды)"
─────────────────────────────────────────────────────────────
Видит:   PresentationModal (полноэкранный)
         Навигация по слайдам (номера слева)
         Текущий слайд: заголовок + буллет-пункты
         Сводка: Traditional vs Vibecoding

Действие: Навигация ← → по слайдам
         Закрытие (X)
─────────────────────────────────────────────────────────────
```

---

## Сценарий 2: Открытие сохранённого проекта

```
Страница: LandingPage
─────────────────────────────────────────────────────────────
Действие: Нажать "Сохранённые проекты"
Видит:   ProjectList: список проектов (name, author, date)

Фронтенд: GET /api/projects → ProjectListItem[]
Действие: Клик по проекту
Фронтенд: GET /api/projects/{id} → ProjectFull (с result)
         Переход на DashboardPage с загруженными данными
Бэкенд:   SELECT FROM saved_projects WHERE id = $1
         JSON.Unmarshal result → AnalysisResponse

Действие: Продолжить редактирование:
         — C4-схемы (DiagramEditor, SVGCanvas)
         — WBS (WBSTreeEditor) — уже загружен
         — Agents (AgentPage) — новая сессия
─────────────────────────────────────────────────────────────
```

---

## Сценарий 3: Работа с AI-агентом

```
Страница: LandingPage → кнопка "AI Agent"
         или DashboardPage → вкладка "Агенты"
─────────────────────────────────────────────────────────────
Видит:   AgentPage:
         — слева: FileTree, Providers, Skills, MCP, PM Specs
         — справа: чат (пустой или история сессий)
         — заголовок: выбор модели, статус подключения

Фронтенд: GET /api/fcc/health → { status }
         GET /api/fcc/providers → ProviderInfo[]
         GET /api/fcc/skills → SkillInfo[]
         GET /api/fcc/mcp → MCPServerEntry[]
         (все параллельно через useAgentChat)

Действие: Выбрать модель → написать сообщение → Enter
POST /api/fcc/v1/messages { model, messages, tools }

Бэкенд:   1. AnthropicHandler
          2. ModelRouter.resolveModel("sonnet")
          3. Convert → OpenAI формат
          4. AI call с MCP-контекстом
          5. Если tool_use → MCPHost.CallTool()

Агент может:
         — Читать/писать файлы (read_file, write_file)
         — Искать в коде (grep_search)
         — Спрашивать нормативы (normative_lookup)
         — Получать проекты (get_project, list_projects)
         — Вызывать GPU калькулятор (get_calculator_results)

Действие: Включить/выключить провайдера (чекбокс в Providers)
         PATCH /api/fcc/providers/{name} { enabled }

Действие: Включить/выключить скилл (чекбокс в Skills)
         PATCH /api/fcc/skills/{name} { enabled }

Действие: Загрузить PM Spec → PRD текст вставляется в input

Действие: Нажать "New Session" → новая сессия
         POST /api/agent/sessions

Действие: Выбрать сессию из истории → загрузить сообщения
         GET /api/agent/sessions/{id}
─────────────────────────────────────────────────────────────
```

---

## Сценарий 4: GPU Calculator + HuggingFace Import

```
Страница: DashboardPage → вкладка "GPU калькулятор"
─────────────────────────────────────────────────────────────
Вкладка "Расчёт":
Действие: Выбрать модели → ввести RPS, latency, ctx, quant
         → "Рассчитать"
POST /api/gpu-calc/calculate { model_ids, target_rps, ... }
→ [{ model_name, weights_gb, vram_gb, gpu, batch, ... }]

Вкладка "Модели":
Действие: Посмотреть/добавить/редактировать LLM модели
GET/POST/PUT/DELETE /api/gpu-calc/models

Вкладка "GPU":
Действие: Посмотреть/добавить/редактировать GPU оборудование
GET/POST/PUT/DELETE /api/gpu-calc/gpus

Вкладка "HF Import":
Действие: Вставить URL модели с HuggingFace
         → "Загрузить с HF"
GET /api/gpu-calc/hf-import?url=https://huggingface.co/...
→ { name, params, layers, kv_heads, head_dim }
         → "Сохранить модель"
POST /api/gpu-calc/models { ... }
─────────────────────────────────────────────────────────────
```

---

## Сценарий 5: Enterprise Friction Matrix

```
Страница: DashboardPage → кнопка Friction (шестерёнка)
─────────────────────────────────────────────────────────────
Видит:   FrictionPage: 6 доменов (аккордеон)

Действие: Развернуть домен → настроить параметры (radio)
         → настроить relevance-слайдеры для каждой категории
         → I_corp preview обновляется в реальном времени

Действие: "Сохранить"
POST /api/friction-config/update { domains }

Цвета I_corp:
  Зелёный (< 1.5) — низкая сложность
  Жёлтый (1.5–2) — средняя
  Красный (> 2) — высокая
─────────────────────────────────────────────────────────────
```
