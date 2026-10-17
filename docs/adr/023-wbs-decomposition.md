# ADR-023: WBS-декомпозиция — добавление дерева Эпики→Стори→Задачи
> Номер в реестре: 023 (в тексте документа ранее значился как ADR-014).

**Status:** Accepted
**Date:** 2026-07-16
**Author:** ArcSpace Team

## Context

WBS-ведомость в ArcSpace отображала только нормативы (normative_tasks),
без декомпозиции. Промпт `PTTasks` существовал, но никогда не вызывался
в pipeline. Эпики и стори генерировались, но не отображались в UI.

## Decision

### 1. Backend: вызов PTTasks в pipeline

Добавлена Phase 3 в AnalyzeHandler после Phase 2 (Stories):
- Сериализует UserStories (или Epics как fallback) в JSON-контекст
- Вызывает `PTTasks` промпт с этим контекстом
- Парсит ответ в `[]TaskItem`
- Сохраняет в `AnalysisResponse.Tasks`

### 2. TaskItem — расширение полей

Добавлены `StoryID` и `EpicID` для связывания задач с элементами
декомпозиции. Промпт PTTasks усилен: каждая задача должна иметь
минимум 3 DOR и 3 DOD.

### 3. Frontend: WBSTreeView component

Новый компонент отображает иерархическое дерево:
- Эпики (с приоритетом, раскрывающиеся)
  → Стори (с ролью/целью, раскрывающиеся)
    → Задачи (с часами, difficulty, категорией, DOR/DOD counters)

Размещён в WBS-табе над NormativePanel.

## Consequences

- WBS-таб показывает полную декомпозицию: эпики → стори → задачи
- DOD/DOR отображаются для каждой задачи
- Нормативы из БД по-прежнему отображаются в NormativePanel ниже
