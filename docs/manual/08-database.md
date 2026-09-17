# 8. База данных ArcSpace

## 8.1. Общая схема (ER)

```mermaid
erDiagram
    normative_tasks ||--o{ task_dod_items : "has"
    normative_tasks ||--o{ task_dor_items : "has"
    normative_tasks ||--o{ task_scaling_coefficients : "has"
    normative_tasks }o--|| categories : "belongs to"
    normative_tasks }o--|| difficulty_levels : "has level"
    categories ||--o{ categories : "parent"

    agent_sessions ||--o{ agent_messages : "has"

    wbs_projects ||--o{ wbs_phases : "has"
    wbs_projects ||--o{ wbs_epics : "has"
    wbs_projects ||--o{ wbs_stories : "has"
    wbs_projects ||--o{ wbs_tasks : "has"
    wbs_phases ||--o{ wbs_epics : "has"
    wbs_epics ||--o{ wbs_stories : "has"
    wbs_stories ||--o{ wbs_tasks : "has"
    wbs_tasks }o--|| wbs_roles : "assigned to"
```

## 8.2. Таблицы

### 8.2.1. `normative_tasks`

Каталог нормативных задач (эталонные архитектурные блоки).

| Колонка | Тип | Ограничения | Описание |
|---------|-----|-------------|----------|
| id | TEXT | PK | SEC-OP-01, RAG-OP-03 и т.д. |
| title | TEXT | NOT NULL | Название норматива |
| category_id | UUID | NOT NULL → categories(id) | Категория |
| difficulty_level_id | UUID | NOT NULL → difficulty_levels(id) | Уровень сложности |
| base_hours | FLOAT | DEFAULT 0 | Часы (традиционные) |
| vibecoding_hours | FLOAT | DEFAULT 0 | Часы (vibecoding) |
| dor | TEXT | DEFAULT '' | Definition of Ready |
| dod | TEXT | DEFAULT '' | Definition of Done |
| risks_blockers | TEXT | DEFAULT '' | Риски и блокеры |
| scale_description | TEXT | DEFAULT '' | Масштабирование |
| support_hours_monthly | FLOAT | DEFAULT 0 | Поддержка в месяц |
| sheet_name | TEXT | DEFAULT '' | Источник |

### 8.2.2. `categories`

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | UUID PK | gen_random_uuid() |
| name | TEXT UNIQUE NOT NULL | DATA-OP, INFRA-OP, SEC-OP, RAG-OP, APP-OP |
| parent_id | UUID NULL → categories(id) | Родительская категория |

### 8.2.3. `difficulty_levels`

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | UUID PK | gen_random_uuid() |
| name | TEXT UNIQUE NOT NULL | Базовый, С опциями, Продвинутый |
| sort_order | INT NOT NULL | Порядок сортировки |

### 8.2.4. `task_dod_items`

Пункты Definition of Done для норматива.

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | UUID PK | gen_random_uuid() |
| task_id | TEXT NOT NULL → normative_tasks(id) ON DELETE CASCADE |
| item_number | INT NOT NULL | Порядковый номер |
| description | TEXT NOT NULL | Текст пункта DoD |

### 8.2.5. `task_dor_items`

Пункты Definition of Ready для норматива.

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | UUID PK | gen_random_uuid() |
| task_id | TEXT NOT NULL → normative_tasks(id) ON DELETE CASCADE |
| item_number | INT NOT NULL | Порядковый номер |
| description | TEXT NOT NULL | Текст пункта DoR |

### 8.2.6. `task_scaling_coefficients`

Коэффициенты масштабирования для норматива.

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | UUID PK | gen_random_uuid() |
| task_id | TEXT NOT NULL → normative_tasks(id) ON DELETE CASCADE |
| multiplier | FLOAT NOT NULL | Множитель |
| description | TEXT DEFAULT '' | Описание |
| sort_order | INT NOT NULL | Порядок |

### 8.2.7. `agent_sessions`

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | UUID PK | gen_random_uuid() |
| created_at | TIMESTAMPTZ | DEFAULT now() |
| updated_at | TIMESTAMPTZ | DEFAULT now() |

### 8.2.8. `agent_messages`

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | BIGSERIAL PK | Автоинкремент |
| session_id | UUID NOT NULL → agent_sessions(id) ON DELETE CASCADE |
| role | TEXT NOT NULL | CHECK IN ('user', 'assistant', 'tool') |
| content | TEXT DEFAULT '' | Текст сообщения |
| tool_calls | JSONB | Данные вызова инструмента |
| tool_result | TEXT | Результат вызова инструмента |
| model | TEXT DEFAULT '' | Модель AI |
| tokens_in | INT DEFAULT 0 | Входные токены |
| tokens_out | INT DEFAULT 0 | Выходные токены |
| created_at | TIMESTAMPTZ | DEFAULT now() |

### 8.2.9. `friction_config`

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | BIGSERIAL PK | Автоинкремент |
| config_json | JSONB NOT NULL | Полный конфиг Friction Matrix |
| updated_at | TIMESTAMPTZ | DEFAULT NOW() |

### 8.2.10. `gpu_models`

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | UUID PK | gen_random_uuid() |
| name | TEXT UNIQUE NOT NULL | Название модели |
| params | BIGINT NOT NULL | Количество параметров |
| layers | INTEGER NOT NULL | Количество слоёв |
| kv_heads | INTEGER NOT NULL | KV heads |
| head_dim | INTEGER NOT NULL | Размерность head |
| url | TEXT NOT NULL | HuggingFace URL |
| default_rps | REAL | DEFAULT 10 |
| default_latency | REAL | DEFAULT 0.5 |
| default_context_len | INTEGER | DEFAULT 8192 |
| created_at | TIMESTAMPTZ | DEFAULT NOW() |

### 8.2.11. `gpu_hardware`

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | UUID PK | gen_random_uuid() |
| name | TEXT UNIQUE NOT NULL | Название GPU |
| vram_gb | REAL NOT NULL | VRAM в GB |
| created_at | TIMESTAMPTZ | DEFAULT NOW() |

### 8.2.12. `saved_projects`

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | UUID PK | gen_random_uuid() |
| author | TEXT DEFAULT '' | Автор |
| requirements | TEXT DEFAULT '' | Текст PRD |
| result | JSONB DEFAULT '{}' | AnalysisResponse + WBS |
| created_at | TIMESTAMPTZ | DEFAULT now() |
| updated_at | TIMESTAMPTZ | DEFAULT now() |

### 8.2.13. WBS v2 таблицы

#### `wbs_roles`

| Колонка | Тип | Описание |
|---------|-----|----------|
| id | UUID PK | gen_random_uuid() |
| slug | TEXT | Уникальный идентификатор |
| name | TEXT | Название роли (англ.) |
| label_ru | TEXT | Название роли (рус.) |
| default_rate | FLOAT | Ставка по умолчанию |
| unit | TEXT | Единица измерения |
| is_active | BOOL | Активна |

Seed: PM, TL, Architect, Developer, Tester, DevOps, UI/UX, Analyst, Tech Writer, Data Scientist, SEO, QA.

#### `wbs_phases`

| Колонка | Тип |
|---------|-----|
| id | UUID PK |
| project_id | UUID FK → wbs_projects |
| name, description | TEXT |
| order_index | INT |
| start_date, end_date | DATE |
| is_mandatory | BOOL |

#### `wbs_epics`

| Колонка | Тип |
|---------|-----|
| id | UUID PK |
| phase_id | UUID FK → wbs_phases |
| project_id | UUID FK → wbs_projects |
| name, objective | TEXT |
| order_index, business_value | INT |
| assumptions | TEXT |
| acceptance_criteria | JSONB |
| priority | TEXT |

#### `wbs_stories`

| Колонка | Тип |
|---------|-----|
| id | UUID PK |
| epic_id | UUID FK → wbs_epics |
| project_id | UUID FK → wbs_projects |
| role, goal, benefit | TEXT |
| order_index | INT |
| acceptance_criteria | JSONB |
| complexity_label | TEXT |
| tech_mapping | JSONB |
| constraints | TEXT |

#### `wbs_tasks`

| Колонка | Тип |
|---------|-----|
| id | UUID PK |
| story_id | UUID FK → wbs_stories |
| epic_id | UUID FK → wbs_epics |
| project_id | UUID FK → wbs_projects |
| name, category, difficulty | TEXT |
| estimated_hours | FLOAT |
| role_id | UUID FK → wbs_roles |
| risk_multiplier, daily_hours, custom_rate | FLOAT |
| order_index | INT |
| norm_id | TEXT |
| is_new | BOOL |
| dor, dod | JSONB |

## 8.3. Миграции

| Файл | Назначение |
|------|-----------|
| `002_task_extras.sql` | task_dod_items, task_dor_items |
| `003_full_schema.sql` | Все таблицы нормативов + seed |
| `004_agent_sessions.sql` | agent_sessions, agent_messages |
| `004_friction_config.sql` | friction_config |
| `005_gpu_calc.sql` | gpu_models, gpu_hardware + seed |
| `006_wbs_crud.sql` | WBS v1 таблицы |
| `007_gpu_calc_defaults.sql` | ALTER: default_rps, latency, context_len |
| `008_wbs_restructure.sql` | WBS v2: roles, projects, phases, epics, stories, tasks |
| `009_analysis_jobs_trace_id.sql` | ALTER: analysis_jobs.trace_id |
| `010_gpu_bandwidth.sql` | ALTER: gpu_hardware.bandwidth_gb_s |
| `011_gpu_calc_v2.sql` | TFLOPS-колонки, исправление bandwidth (A100 2039 ГБ/с), NOT NULL |
| `012_gpu_calc_v4.sql` | ALTER: gpu_models + sliding_window, full_attn_layers, active_params, mla_kv_per_token (SWA/MoE/MLA-архитектуры) |
| `013_gpu_calc_v41.sql` | ALTER: gpu_models + num_experts, experts_per_tok, shared_params (MoE-модель decode-трафика) |

Миграции применяются автоматически при старте сервера (`RunMigrations()`), если таблица `_migrations` не содержит запись о данной миграции.
