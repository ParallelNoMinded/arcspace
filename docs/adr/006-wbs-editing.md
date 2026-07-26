# ADR-006: WBS Editing — CRUD for Epics, Stories, Tasks

**Status:** Accepted
**Date:** 2026-07-17
**Author:** ArcSpace Team

## Context

WBS-декомпозиция в ArcSpace была read-only: эпики, стори и задачи генерировались
AI и отображались в WBSTreeView без возможности редактирования. Пользователи не могли:

- Исправить название или описание эпика
- Добавить пропущенную стори или задачу вручную
- Удалить лишнюю или ошибочную задачу
- Скорректировать часы или категорию задачи

Все изменения требовали полного ре-анализа (re-analyze), что дорого и медленно.

## Decision

Реализовать полное CRUD для WBS на фронтенде, без бэкенд-персистентности:

### 1. TaskItem.ID

Добавлено поле `id string` в структуру `TaskItem` (backend `types.go` + frontend `types.ts`).
EpicItem и StoryItem уже имеют `id`.

В `handlers_analysis_analyze.go`: после Phase 3 задачам без `id` присваиваются
`TASK-001`, `TASK-002`... При добавлении задачи на фронте — `TASK-{timestamp}`.

### 2. Мутации в useAnalyze

9 функций, работающих через `setState`:

| Функция | Описание |
|---------|----------|
| `updateEpic(id, partial)` | Замена полей эпика по id |
| `deleteEpic(id)` | Удаление эпика + всех его стори + задач |
| `addEpic()` | Добавление нового эпика с дефолтами |
| `updateStory(id, partial)` | Замена полей стори по id |
| `deleteStory(id)` | Удаление стори + всех её задач |
| `addStory(epicId)` | Добавление стори к эпику |
| `updateTask(id, partial)` | Замена полей задачи по id |
| `deleteTask(id)` | Удаление задачи |
| `addTask(storyId, epicId)` | Добавление задачи к стори |

### 3. Модальные формы

Три отдельных компонента:

- **ModalEditEpic** — поля: title, description, priority, acceptanceCriteria[]
- **ModalEditStory** — поля: role, goal, benefit, techMapping[]
- **ModalEditTask** — поля: title, category, difficulty, baseHours, normId, dor[], dod[]

### 4. Интерфейс WBSTreeView

- Каждый элемент (Epic/Story/Task) имеет кнопки ✏ Pencil (edit) и ✕ Trash2 (delete)
- Кнопки ✏ открывают соответствующую модалку
- Кнопки ✕ открывают confirm-диалог с каскадным предупреждением
- Внизу каждого списка: "Add story"/"Add task" с иконкой ➕ Plus
- Кнопка "Add epic" внизу всего дерева
- Кнопки edit/delete на задачах видны только при hover (opacity transition)

### 5. Каскадное удаление

При `deleteEpic(id)`:
```
stories.filter(s => s.epicId !== id)
tasks.filter(t => t.epicId !== id)
```

При `deleteStory(id)`:
```
tasks.filter(t => t.storyId !== id)
```

При `deleteTask(id)`:
```
tasks.filter(t => t.id !== id)
```

### 6. Персистентность

Все изменения живут в React-состоянии сессии (`AnalyzeState`). При повторном
анализе (re-analyze) полный набор заменяется ответом AI. Промежуточное сохранение
не предусмотрено — пользователь должен закончить редактирование до следующего
анализа.

## Consequences

+ Пользователь может свободно редактировать WBS без re-analyze
+ Каскадное удаление предотвращает orphans
+ Модальные формы дают полный контроль над всеми полями
+ Confirm-диалог защищает от случайного удаления
+ 0 изменений в бэкенд-API

— Изменения теряются при re-analyze (нужно сохранение в БД для persistence)
— Нет undo/redo (малый охват, можно добавить позже)
— Добавленные вручную задачи помечаются isNew = true (корректно)

## Files Affected

- `backend/internal/api/types.go` — TaskItem.ID
- `backend/internal/api/handlers_analysis_analyze.go` — assign TASK-NNN IDs
- `frontend/src/types.ts` — TaskItem.id
- `frontend/src/hooks/useAnalyze.ts` — 9 mutation functions
- `frontend/src/context/NormsContext.tsx` — 9 actions
- `frontend/src/App.tsx` — wire through
- `frontend/src/components/WBSTreeView.tsx` — full rewrite (interactive)
- `frontend/src/components/ModalEditEpic.tsx` — NEW
- `frontend/src/components/ModalEditStory.tsx` — NEW
- `frontend/src/components/ModalEditTask.tsx` — NEW
