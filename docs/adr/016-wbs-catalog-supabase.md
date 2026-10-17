# ADR-016: WBS-каталог в Supabase с BDD-сценариями
> Номер в реестре: 016 (в тексте документа ранее значился как ADR-007).

**Статус:** Принято
**Дата:** 30 июня 2026 г.
**Автор:** Команда ArcSpace

## 1. Контекст

Для оценки трудоёмкости архитектурных решений требуется каталог нормативных задач (WBS) с разбивкой на традиционные часы и часы вайбкодинга. Каждая задача должна содержать пошаговый рецепт для ИИ и BDD-сценарий приёмки.

## 2. Решение

Таблицы в Supabase (PostgreSQL):

1. **domains** — категории (SEC-OP / RAG-OP).
2. **normative_tasks** — задачи с id, title, domain_id, definition_of_ready, base_hours_traditional, base_hours_vibecoding.
3. **task_recipes** — step_number, instruction (1:N к normative_tasks).
4. **task_bdd_scenarios** — scenario_title, given/when/then clauses (1:N к normative_tasks).

**Фолбэк:** 29 задач (18 SEC-OP + 11 RAG-OP) встроены в Go-бинарник (internal/db/norms_fallback.go).

## 3. Последствия

### Положительные:
- Каталог живёт в БД и может обновляться без пересборки.
- BDD-сценарии привязаны к каждой задаче.
- Фолбэк гарантирует работу без Supabase.

### Отрицательные:
- Две точки истины (БД + код) при обновлении каталога.