# ADR-026: WBS-редактор идентичен Доле (project-estimator)

**Status:** Accepted
**Date:** 2026-10-01
**Author:** ArcSpace Team

## Context

WBS в ArcSpace (`WBSTreeEditor`) был упрощённым деревом с модальными окнами.
Актуальная WBS в Доле (`raft-estimate/project-estimator`, `src/components/scope`)
развилась дальше: три вида (Outline с inline-редактированием и клавиатурой,
Дерево с DnD и итогами по уровням, Таблица на ag-grid), риски на каждом
уровне (множитель стоимости), поле эпика «Допущения», формулы стоимости
с агрегацией Task → Story → Epic → Phase → Project. Задача — чтобы WBS
в ArcSpace совпадала с Долей: те же виды, поля, поведение и расчёт.

Ограничение: в Доле каждая операция — отдельный REST-эндпоинт на Prisma-модели
(`/api/phases`, `/api/tasks/reorder`, `/api/risks`, ...), а в ArcSpace WBS
хранится одним JSON в `saved_projects.result` (`wbsPhases/wbsEpics/wbsStories/wbsTasks`)
и пишется целиком через `PUT /api/projects/{id}/wbs-flat`.

## Decision

1. **Компоненты Доли переносятся почти дословно** в `frontend/src/components/wbs/`:
   `WBSEditor`, `WBSTableView`, `PhaseRow/EpicRow/StoryRow/TaskRow`,
   диалоги, `RiskMultiplierBadge`, `CopyToProjectDialog`. Типы и формулы —
   в `frontend/src/domain/wbs/{types,calculations}.ts` (копия `src/domain` Доли).
2. **Клиентский адаптер вместо новых REST-эндпоинтов.** `wbs-store.ts` держит
   плоскую WBS проекта в памяти и воспроизводит семантику API Доли: вставка
   с `orderIndex` сдвигает соседей, без него — в конец; каскадное удаление
   (с рисками); reorder с переносом между родителями; «Копия — …» при
   клонировании; копирование фазы/эпика в другой проект; CRUD рисков.
   `wbs-api.ts` (`wbsFetch`) принимает те же URL/тела, что и Доля, поэтому
   код компонентов отличается от Доли только заменой `fetch` на `wbsFetch`.
3. **Автосохранение.** Каждая правка применяется оптимистично и ставит в очередь
   `PUT wbs-flat` (последовательно, частые правки схлопываются). Кнопка «В БД»
   убрана; статус «сохранение / сохранено / не сохранено» — в шапке.
4. **Модель данных расширена до Доли:** `WBSEpic.assumptions`, `WBSRisk`
   (`scopeLevel`, `type`, `impact`, `probability`, `multiplier`, ...) в
   `result.wbsRisks`; `WBSFlatPayload.risks`. Сервер удаляет риски узлов,
   которых больше нет (`pruneWBSRisks`, в т.ч. после перегенерации задач).
5. **Push в Долю** передаёт риски узлов и дополнительно поля, которые раньше терялись:
   даты фазы, допущения эпика, сложность истории, критерии/ограничения,
   своя ставка, множитель риска и даты задачи.
6. **Оформление — дизайн-система ArcSpace (обновлено).** Изначально классы
   Tailwind Доли (gray/blue/white) сохранялись, а для тёмной темы палитра
   `--color-*` переопределялась в блоке `.wbs-dolya`. Теперь WBS оформлена
   токенами ArcSpace (`--bg-panel/elevated/input`, `--text-*`, `--border-*`,
   `--accent*`, `--success/warning/danger/info`, `.badge-*`) и одинаково
   корректна в тёмной и светлой темах; блок `.wbs-dolya` удалён. Идиомы ArcSpace:
   моно-капс подписи, компактные отступы, акцент-полоса и подложка у фазы,
   бейджи сложности/рисков/множителя, модалки как `ui/Modal`. Цвета с hover/focus
   задаются arbitrary-утилитами `[var(--…)]` (неслоевые `.text-primary` и т.п.
   перебивают утилиты Tailwind). Таблица — ag-grid Theming API
   (`themeQuartz.withParams`, параметры — CSS-переменные темы, легаси-CSS alpine
   не подключается); цвета уровней строк — `.wbs-table .wbs-row-*` в `index.css`.
   `.wbs-ui` задаёт `color-scheme` нативным контролам. Примитивы (Button, Dialog,
   Select, Input, Label, Textarea) с API shadcn — локально в `components/wbs/ui/`
   без Radix, новых зависимостей нет.
7. **Что осталось от ArcSpace:** перегенерация задач AI, экспорт CSV/Excel/TXT/PDF,
   «В Долю», «В GitLab» (`WBSArcspaceActions`) — на месте AI-ревью и Jira Доли.
8. **Два вида: Дерево (по умолчанию) и Таблица.** Вид Outline Доли
   (`components/wbs/outline/*`) удалён; сохранённое в `localStorage`
   (`wbs-view-mode`) значение `outline` мигрирует в `tree`.

9. **Генерация WBS из PRD — как в Доле.** Двухшаговое «извлечь, иначе синтезировать»
   с плоской схемой (`phases`/`epics`/`stories` со ссылками по id) и подсказкой
   «фазы: обычно просто «Прессейл»» заменено одним вызовом по промпту Доли
   (`prd-analysis.service.ts` → `analyzePrd`), перенесённому побайтово
   (`backend/internal/api/wbs_prd_dolya.go`, `dolyaPrdSystemPrompt`). Как в Доле:
   модель сама определяет, есть ли в PRD структура (`mode: extracted|generated`),
   переносит фазы/эпики/истории с исходными названиями и все критерии приёмки
   дословно; PRD — до 60 000 символов **без предварительного сжатия**,
   temperature 0.3, `response_format: json_object` (при отказе провайдера —
   повтор без него). Ответ — вложенная схема `phases → epics → stories` без id;
   id и связи проставляет код, поэтому эпик не может оказаться не в своей фазе.
   Тот же вызов используется, когда при генерации задач в проекте нет структуры.

## Consequences

- WBS в ArcSpace и Доле считаются одинаково, но выглядят по-разному: WBS
  оформлена в стиле ArcSpace, вида Outline нет. Перенос будущих изменений Доли —
  копирование логики компонента, замена `fetch` → `wbsFetch` и классов Доли на
  токены ArcSpace.
- Роли — каталог ArcSpace (`DEFAULT_ROLES`): 10 базовых ролей со ставками
  ArcSpace плюс роли Доли со ставками из её seed (старшие архитектор/бэкенд/
  фронтенд, Head of PMs и управленческие роли со ставкой 0). Каталог
  дублируется в `wbs_roles.go` (канонические имена, синонимы), `gitlab_export.go`
  (ставки) и промпте генерации задач (только исполнительские роли). Задачи
  без роли считаются по ставке 3000 ₽/ч, как раньше.
- Push в Долю сопоставляет роли и по `name`, и по `labelRu` (в Доле `name`
  английский), а в `roleId` задачи передаёт `internalId`: у PM и Team Lead
  поле `id` в `/api/roles` Доли — slug, а не FK.
- Нет функций Доли, которым нужна её серверная инфраструктура: presence
  (кто редактирует), оптимистичная блокировка по `updatedAt` (409),
  внутренние (бюджетные) проекты, AI-ревью, экспорт в Jira.
- Ручная привязка норматива к задаче (диалог старого редактора) убрана вместе
  со старым UI; `normId` у сгенерированных задач сохраняется и попадает в экспорт.
- Риски узлов передаются в Долю при push (`POST /api/risks`) после задач, с привязкой
  к id узлов в Доле; значения приводятся к ограничениям схемы Доли. id созданных
  рисков сохраняются в `estimatorMapping.risks`.
- Сохранение всегда пишет WBS целиком: одновременное редактирование одного
  проекта в двух вкладках — «последняя запись выигрывает».

## Files Affected

- `frontend/src/components/wbs/**` (новый редактор, адаптер, примитивы, тесты)
- `frontend/src/domain/wbs/{types,calculations}.ts`
- `frontend/src/index.css` (блок WBS: `.wbs-ui`, уровни строк таблицы)
- `frontend/src/types.ts`, `frontend/src/index.css`, `frontend/src/pages/DashboardPage.tsx`
- удалены: `frontend/src/components/wbs/WBSTreeEditor.tsx`, `frontend/src/domain/{calculations,tree-builder}.ts`
- `backend/internal/api/{types,wbs_flat}.go`
- `backend/internal/api/wbs_prd_dolya.go` (промпт и разбор PRD как в Доле), `analyze_orchestrator.go`, `prompt_types.go`
