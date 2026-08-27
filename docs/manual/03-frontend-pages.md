# 3. Фронтенд: Страницы и Компоненты

## 3.1. Карта навигации

```mermaid
flowchart TD
    Landing["LandingPage<br/>Ввод PRD"] -->|Анализировать| ProvSelect["ProviderSelectPage<br/>Выбор AI"]
    ProvSelect -->|Далее| Analyzing["AnalyzingPage<br/>Процесс анализа"]
    Analyzing -->|Завершён| Dashboard["DashboardPage<br/>Рабочее пространство"]
    Landing -->|AI Agent| Dashboard

    Dashboard -->|Вкладки секций| Arch["Архитектура"]
    Dashboard -->|Вкладки секций| Agents["Агенты (AgentPage)"]
    Dashboard -->|Вкладки секций| GPU["GPU Калькулятор"]
    Dashboard -->|Вкладки секций| Prov["Providers"]
    Dashboard -->|Вкладки секций| Norms["Нормативы"]
    Dashboard -->|Вкладки секций| Skills["Skills"]
    Dashboard -->|Вкладки секций| MCP["MCP"]
    Dashboard -->|Вкладки секций| Tests["Тесты"]

    Arch -->|Подвкладки| C4["C1/C2/C3/Deploy/Seq/ER/API"]
    Arch -->|Подвкладки| Schema["Схема (PUML + SVG)"]
    Arch -->|Подвкладки| WBS["WBS Редактор"]
    Arch -->|Подвкладки| BDD["BDD-тест"]
    Arch -->|Подвкладки| Risks["Риски"]

    Dashboard -->|Кнопка| Friction["FrictionPage<br/>Матрица трения"]
    Dashboard -->|Кнопка| Slides["PresentationModal<br/>Слайды защиты"]
    Dashboard -->|Кнопка| Projects["ProjectList<br/>Проекты"]
```

## 3.2. Страница: LandingPage

**Путь:** `pages/LandingPage.tsx` → `components/Landing.tsx`

**Назначение:** Стартовый экран для ввода PRD-требований.

### Элементы интерфейса

| Элемент | Тип | Действие |
|---------|-----|----------|
| **Лого "AS"** | Декоративный блок | Градиентный badge |
| **Заголовок "ARC SPACE"** | Текст | "Пространство Архитектора" |
| **Зона drag-and-drop** | Область | Перетащить .md / .txt / .mdoc файл |
| **Кнопка "Выбрать .md файл"** | Кнопка | Открыть файловый диалог |
| **Текстовое поле PRD** | Textarea (100k лимит) | Ввод или вставка требований |
| **Счётчик символов** | Индикатор | Красный при превышении 100k |
| **Поле "Имя проекта"** | Input | Опционально |
| **Поле "Архитектор"** | Input | Опционально |
| **Кнопка "AI Agent"** | Кнопка (Bot icon) | Переход в dashboard → agents |
| **Кнопка "Сохранённые проекты"** | Кнопка | Открыть список проектов |
| **Кнопка "Анализировать PRD"** | Primary кнопка | Запуск анализа |
| **Переключатель темы** | Sun/Moon иконка | Dark/Light тема |
| **Анимация частиц** | Фон | Орбитальная → звёздная анимация |

### Состояния

- **Empty:** Пустое текстовое поле, кнопка "Анализировать" активна
- **Over limit:** Поле красное, кнопка заблокирована (>100k символов)
- **Drag active:** Зона подсвечена, показана иконка загрузки
- **File loaded:** Имя файла показано, содержимое вставлено в textarea

---

## 3.3. Страница: ProviderSelectPage

**Путь:** `pages/ProviderSelectPage.tsx`

**Назначение:** Выбор AI провайдера для анализа.

### Элементы

| Элемент | Тип | Действие |
|---------|-----|----------|
| **Сетка провайдеров** | Card grid | Каждая карточка: имя, модель, статус |
| **Карточка провайдера** | Клик | Выбор (галочка) |
| **API Key input** | Password | Ввод ключа для провайдера |
| **Model input** | Text | Смена модели |
| **"Добавить своего провайдера"** | Dashed button | Открыть форму кастомного провайдера |
| **Форма кастомного провайдера** | Name/BaseURL/Model/API Key | + "Сохранить" / "Отмена" |
| **"Назад"** | Кнопка | `onBack()` |
| **"Далее"** | Primary кнопка | Сохранить провайдера → запустить анализ |

### Состояния

- **Loading:** Скелетон/спиннер загрузки списка провайдеров
- **Empty:** Нет провайдеров (показать кастомную форму)
- **Selected:** Карточка подсвечена, галочка
- **Saving:** Спиннер на "Далее"
- **Error:** Сообщение об ошибке

---

## 3.4. Страница: AnalyzingPage

**Путь:** `pages/AnalyzingPage.tsx` → `components/AnalyzerOverlay.tsx`

**Назначение:** Анимация выполнения анализа.

### Элементы

| Элемент | Описание |
|---------|----------|
| **Список thought-шагов** | Каждый шаг: пройденный (✓), текущий (спиннер + прогресс-бар), будущий (○) |
| **Прогресс-бар** | 0-100% анимация |
| **Анимация частиц** | Фаза orbiting → exploding → starry |
| **Сообщение об ошибке** | Если анализ упал |

### Состояния

- **Running:** Шаги выполняются, прогресс-бар анимируется
- **Error:** Показан loadingError с описанием
- **Completed:** Автопереход на DashboardPage

---

## 3.5. Страница: DashboardPage (главная)

**Путь:** `pages/DashboardPage.tsx`

**Назначение:** Основное рабочее пространство после анализа.

### Верхняя навигация (Section Tabs)

| Кнопка | Иконка | activeSection | Описание |
|--------|--------|---------------|----------|
| **Архитектура** | Layers | `architecture` | C4-диаграммы, WBS, BDD, риски |
| **Агенты** | Bot | `agents` | AI-чат с инструментами |
| **GPU калькулятор** | Calculator | `gpucalc` | Расчёт инференса |
| **Providers** | Cpu | `providers` | Настройка провайдеров |
| **Нормативы** | FileText | `norms` | Каталог нормативов |
| **Skills** | Wrench | `skills` | Управление навыками |
| **MCP** | Link | `mcp` | MCP-серверы |
| **Тесты** | TestTube | `tests` | В разработке |

### Правая панель

| Элемент | Действие |
|---------|----------|
| **Проекты** (FolderOpen) | `onGoToProjects` |
| **Изменить требования** (ExternalLink) | `onGoToLanding` |
| **Friction** (Settings) | `onOpenFriction` |

### Подсекция Архитектура

**C4 Tab Bar:** C1, C2, C3, Deploy, Sequence, ER, API

**Dashboard Tab Bar:** Схема | WBS | BDD-тест | Риски

### 3.5.1. Вкладка "Схема"

| Элемент | Описание |
|---------|----------|
| **DiagramEditor** (слева) | Текстовое поле PlantUML с нумерацией строк |
| **SVGCanvas** (справа) | Интерактивное SVG-полотно |
| **Auto-render** | 500ms debounce после изменения PUML |
| **Кнопка Regen** | Перегенерация C3+ диаграммы |
| **Кнопка Сброс** | Сбросить редактор к стандартной C4-схеме (появляется при ошибке или всегда в тулбаре) |
| **Кнопка Справка** | PlantUML C4 syntax reference |
| **Ошибка рендеринга** | Показывает синтаксическую ошибку + подсказку проверить @startuml/@enduml + кнопку "Сбросить" |
| **Пустое состояние** | Спиннер + "Ожидание рендеринга PlantUML C4..." |
| **Zoom In/Out** | Ctrl+scroll или кнопки |
| **Straight Edges** | Переключатель |
| **Экспорт SVG** | Скачать .svg |
| **Экспорт PNG** | Скачать .png |
| **Перетаскивание узлов** | Drag node → линии перерисовываются |
| **Double-click node** | Редактировать label + Technology ID |
| **Double-click edge** | Редактировать label |

### 3.5.2. Вкладка "WBS"

Полноценный редактор WBS-декомпозиции (см. раздел WBS Components).

| Элемент | Действие |
|---------|----------|
| **"Фазу"** | Добавить фазу |
| **"Извлечь"** | Из анализа или из проекта |
| **"Перегенерировать задачи"** | AI-генерация |
| **"Экспорт"** | CSV / Excel / TXT / PDF |
| **"В Долю"** | Push в estimator |
| **"Сохранить в базу"** | Сохранить WBS |
| **Expand/Collapse all** | Свернуть/развернуть всё |

### 3.5.3. Вкладка "BDD-тест"

| Элемент | Действие |
|---------|----------|
| **Выбор норматива** | Выпадающий список |
| **Кнопка "Запустить BDD-тест"** | Отправка на AI-оценку |
| **Результаты** | pass/fail + лог |

### 3.5.4. Вкладка "Риски"

| Элемент | Действие |
|---------|----------|
| **Карточка технологии** | Для каждого unrecognizedTech |
| **Кнопка "Норматив"** | Открыть AddNormModal |
| **Кнопка "Риск"** | Пометить как client_risk |
| **Кнопка "Перегенерировать схему"** | Применить маппинги |

---

## 3.6. Страница: AgentPage

**Путь:** `pages/AgentPage.tsx`

**Назначение:** AI-агент с чатом, файловой системой, управлением провайдерами/скиллами/MCP.

### Левая боковая панель

| Раздел | Элементы |
|--------|----------|
| **FileTree** | Дерево файлов/папок, контекстное меню (New File/Folder, Rename, Delete) |
| **Providers** | Чекбоксы включения провайдеров |
| **Skills** | Чекбоксы включения, иконка просмотра SKILL.md, удаление |
| **MCP Servers** | Чекбоксы включения, иконка редактирования (JSON) |
| **PM Specs** | Список сохранённых проектов, клик — загрузить PRD в чат |

### Чат

| Элемент | Действие |
|---------|----------|
| **Заголовок** | Выбор модели, статус (online/offline) |
| **История сессий** | Выпадающий список + кнопка новой сессии |
| **Сообщения** | User/Assistant иконки, токены, имя модели |
| **Empty state** | Подсказки: "Напиши код REST API на Go" и т.д. |
| **Textarea** | Enter — отправить, Shift+Enter — новая строка |
| **Кнопка Send** | Отправка сообщения |

### Модальные окна

| Модал | Содержимое |
|-------|-----------|
| **Add Skill** | Text (paste) или From GitHub (URL) |
| **Edit Skill** | SKILL.md textarea + Save |
| **Add MCP** | By URL / Config (Command+Args+Env) / From GitHub |
| **Edit MCP** | JSON editor |

---

## 3.7. Страница: SkillsPage

**Путь:** `pages/SkillsPage.tsx`

| Элемент | Действие |
|---------|----------|
| **Кнопка "Назад"** | Возврат |
| **Кнопка "Add Skill"** | Открыть модал |
| **Список скиллов** | Чекбокс on/off, Edit (SKILL.md), Delete |
| **Add modal: Text tab** | Paste content |
| **Add modal: GitHub tab** | Fetch from raw URL |
| **Edit modal** | SKILL.md textarea + Save |

### Состояния

- **Loading:** Спиннер
- **Empty:** "No skills yet"
- **Add:** Переключение вкладок Text/GitHub
- **Error:** Toast при ошибке сохранения

---

## 3.8. Страница: NormsPage

**Путь:** `pages/NormsPage.tsx`

| Элемент | Действие |
|---------|----------|
| **Search input** | Фильтр по ID или названию |
| **Category dropdown** | Фильтр по категории |
| **Norm cards** | Клик — expand/collapse |
| **Expanded card** | DoR, DoD, Recipe, BDD, Metadata |
| **Counter** | `отфильтровано из всего` |
| **Loading** | Спиннер при загрузке из БД |

---

## 3.9. Страница: MCPPage

**Путь:** `pages/MCPPage.tsx`

| Элемент | Действие |
|---------|----------|
| **Кнопка "Назад"** | Возврат |
| **Кнопка "Add MCP Server"** | Открыть модал |
| **Строка сервера** | Чекбокс on/off, имя, URL/Command, env vars |
| **Кнопка Edit** | JSON editor |
| **Кнопка Delete** | Подтверждение |
| **Add modal tabs** | By URL / Config / From GitHub |

---

## 3.10. Страница: GpuCalcPage

**Путь:** `pages/GpuCalcPage.tsx`

**Вкладки:** Расчёт | Модели | GPU | HF Import

### Вкладка "Расчёт"

| Элемент | Действие |
|---------|----------|
| **Чекбоксы моделей** | Выбор LLM для расчёта |
| **Target RPS** | Input |
| **Avg latency (s)** | Input |
| **Context length** | Input |
| **Quant** | INT4 / INT8 / FP16 radio |
| **Use model defaults** | Чекбокс |
| **Кнопка "Рассчитать"** | POST /api/gpu-calc/calculate |
| **Таблица результатов** | Model, VRAM, KV Cache, vCPU, RAM, GPU, Multi-GPU, Batch, Latency |

### Вкладка "Модели"

| Элемент | Действие |
|---------|----------|
| **Список моделей** | Edit (E) / Delete (D) |
| **Create/Update form** | Name, Params, Layers, KV heads, Head dim, Default RPS/Latency/Ctx, URL |

### Вкладка "GPU"

| Элемент | Действие |
|---------|----------|
| **Список GPU** | Edit / Delete |
| **Create/Update form** | Name, VRAM GB |

### Вкладка "HF Import"

| Элемент | Действие |
|---------|----------|
| **HF URL input** | https://huggingface.co/... |
| **Кнопка "Загрузить с HF"** | GET /api/gpu-calc/hf-import |
| **Результат** | Параметры модели + "Сохранить модель" |

---

## 3.11. Страница: FrictionPage

**Путь:** `pages/FrictionPage.tsx`

**Назначение:** Настройка Enterprise Friction Matrix.

| Элемент | Действие |
|---------|----------|
| **Кнопка "Назад"** | Возврат |
| **Кнопка "Сохранить"** | POST /api/friction-config/update |
| **Аккордеон доменов** | Клик на заголовок — развернуть/свернуть |
| **Radio button параметра** | Выбор опции (0, 1, 2) |
| **Слайдер relevance** | 0.0 - 1.0 для каждой категории |
| **I_corp preview** | Таблица 6 категорий × цвета (зелёный <1.5, жёлтый 1.5-2, красный >2) |

---

## 3.12. Компоненты WBS (подсистема)

Все компоненты в `components/wbs/`.

### WBSTreeEditor

| Элемент | Действие |
|---------|----------|
| **PhaseRow** | Drag handle, chevron, имя, кол-во эпиков, Add/Edit/Delete |
| **EpicRow** | Drag handle, chevron, имя, кол-во историй, Add/Edit/Delete |
| **StoryRow** | Drag handle, chevron, имя, сложность, кол-во задач, Add/Edit/Delete |
| **TaskRow** | Drag handle, имя, часы, роль, стоимость, Edit/Delete |

**Модалы:**

| Модал | Поля |
|-------|------|
| **PhaseDialog** | Name, Description, Start/End dates |
| **EpicDialog** | Name, Description, Business value |
| **StoryDialog** | Name, Description, Complexity (XS/S/M/L/XL), Acceptance Criteria, Constraints |
| **TaskDialog** | Name, Description, Hours, Hours/day, Risk multiplier, Role, Custom rate, Acceptance Criteria, Constraints, Start/End dates, Cost preview |

---

## 3.13. Модальные окна (общие)

| Компонент | Описание |
|-----------|----------|
| **PresentationModal** | Полноэкранная презентация: слайды, навигация, сводка traditional vs vibecoding |
| **RegenerateModal** | Textarea + "Перегенерировать" для фидбека |
| **AddNormModal** | Создание норматива: Title, Category, Description, DoR, DoD, Recipe, BDD, часы |
| **NodeEditModal** | Редактирование узла диаграммы: label, Technology ID |
| **EdgeEditModal** | Редактирование связи: label |

---

## 3.14. Header и Footer

### Header

Расположен сверху на DashboardPage.

| Элемент | Действие |
|---------|----------|
| **Лого "AS"** | Переход на Landing |
| **"ARC SPACE"** | Декоративный заголовок |
| **Счётчик нормативов** | "N нормативов" |
| **Кнопка темы** | Dark/Light |
| **Кнопка "Защита (Слайды)"** | Открыть PresentationModal |

### Footer

| Элемент | Описание |
|---------|----------|
| **Engine status** | "Engine: connected" |
| **Norms applied** | Количество применённых нормативов |
| **Analysis summary** | Сниппет |
| **"ArcSpace Pro"** | Брендинг |
