# ADR-005: WBS Enhancement — mandatory epics, min 5 tasks, norm cross-ref, friction matrix

**Status:** Accepted
**Date:** 2026-07-17
**Author:** ArcSpace Team

## Context

WBS-декомпозиция в ArcSpace генерировалась AI без твёрдых гарантий:

- Эпики могли не включать дизайн, инфраструктуру и тестирование — проектные команды
  забывали закладывать эти работы в смету.
- Количество задач на стори не фиксировано — AI мог выдать 1-2 задачи на сложную стори,
  что недостаточно для реалистичной оценки.
- Задачи ссылались на нормативный каталог через свободное поле `normative`, но
  валидация совпадения не производилась — нельзя было отличить задачу, подтверждённую
  нормативом, от новой, не имеющей прецедента.
- Оценка трудозатрат не учитывала корпоративные ограничения (сетевой контур,
  безопасность, SLA и т.д.) — все проекты оценивались одинаково, независимо от
  инфраструктурной сложности.

## Decision

### 1. Mandatory Epics

Три эпика всегда добавляются в начало списка:

| ID | Title | Описание |
|----|-------|---------|
| EPIC-DESIGN | Дизайн и архитектура | Продакт, архитектор, опционально дизайнер/DS/аналитик |
| EPIC-INFRA | Инфраструктура | DevOps: среда разработки, CI/CD, деплой, мониторинг |
| EPIC-QA | Тестирование | Unit, integration, E2E, performance, regress |

Реализация: `MandatoryEpics` — константа в `types.go`. AI генерирует только
project-specific epics (2-5), pipeline препендит обязательные.

### 2. Minimum 5 tasks per story

Промпт `buildTasksPrompt` содержит инструкцию:
- "each user story MUST have NO fewer than 5 tasks"
- "granularity: 2-8 person-hours per task"
- Категорийный баланс: Backend, Frontend (если применимо), DevOps, testing

### 3. Norm cross-reference

Новый этап пост-обработки `crossReferenceTasksWithNorms()`:

1. Собирает все `normId` из задач
2. Делает запрос `SELECT id FROM normative_tasks WHERE id = ANY($1)`
3. Найденные → задача подтверждена нормативом (`isNew = false`)
4. Ненайденные → `isNew = true`

На фронте задача с `isNew` отображается с бейджем `NEW`.

### 4. Enterprise Friction Matrix

Новый пакет `backend/internal/friction/`:

- **FrictionMatrix** — 6 доменов (A–F), 21 параметр, каждый с 3 вариантами
  реализации и коэффициентом трения (0.00–0.50).
- **Domain Relevance** — у каждого домена relevance (0.0–1.0) для каждой
  из 6 категорий задач (Backend, Frontend, DevOps, Data, Security, Integration).
- **I_corp(category)** = 1.0 + Σ(relevance[domain][category] × sum_F_domain)

Хранение: таблица `friction_config` с JSONB-полем `config_json` + `updated_at`.

API: `GET /api/friction-config` и `POST /api/friction-config/update`.

UI: отдельная страница (FrictionPage) с формой: 6 collapsible секций,
radio-кнопки на каждый параметр, relevance слайдеры, live preview I_corp.

Применение: после генерации задач, I_corp умножается на `baseHours` каждой задачи
в соответствии с её категорией.

### 5. Pipeline changes (`handlers_analysis_analyze.go`)

После Phase 3 (Tasks):
1. `crossReferenceTasksWithNorms()` — сверка с БД
2. `friction.LoadConfig()` / default — загрузка конфигурации
3. `applyIcorpToTasks()` — корректировка часов

## Consequences

- WBS всегда содержит дизайн, инфраструктуру и тестирование — оценка становится
  полной, проектные команды перестают забывать эти работы.
- Каждая стори декомпозирована минимум на 5 задач — достаточная детализация
  для планирования спринта.
- `isNew` даёт прозрачность: заказчик видит, какие задачи опираются на
  накопленные нормативы, а какие требуют экспертной оценки.
- I_corp позволяет адаптировать оценку под реальные условия enterprise:
  стартап (I_corp ≈ 1.0) vs банк (I_corp ≈ 6.6).
- FrictionPage даёт команде контроль над параметрами — не требуется правка кода
  для изменения конфигурации.
- Дополнительная сложность: 3 новых файла в backend, 1 в frontend, 1 миграция.

## Files Affected

- `backend/internal/api/types.go` — TaskItem.NormID, IsNew; MandatoryEpics
- `backend/internal/api/prompt_types.go` — buildEpicsPrompt (только проектные),
  buildTasksPrompt (≥5 задач, normId)
- `backend/internal/api/handlers_analysis_analyze.go` — препенд эпиков, enrich + icorp
- `backend/internal/api/handlers_wbs_enrich.go` — NEW: cross-reference + applyIcorp
- `backend/internal/api/handlers_friction.go` — NEW: API endpoints
- `backend/internal/friction/friction_matrix.go` — NEW: модель + расчет
- `backend/internal/friction/friction_config.go` — NEW: DB load/save
- `backend/migrations/004_friction_config.sql` — NEW: таблица
- `backend/cmd/server/routes.go` — добавлены роуты friction-config
- `frontend/src/types.ts` — TaskItem.isNew, FrictionConfig интерфейсы
- `frontend/src/services/api.ts` — fetchFrictionConfig, saveFrictionConfig
- `frontend/src/components/WBSTreeView.tsx` — бейдж NEW
- `frontend/src/pages/FrictionPage.tsx` — NEW: форма настройки
- `frontend/src/pages/DashboardPage.tsx` — кнопка Friction в табах
- `frontend/src/App.tsx` — роут /friction
- `frontend/src/context/DashboardContext.tsx` — onOpenFriction action
