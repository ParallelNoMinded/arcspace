# ADR-028: Repair-режим диаграмм и метрика дрейфа артефактов

**Status:** Accepted
**Date:** 2026-10-07
**Author:** ArcSpace Team

## Context

Перегенерация диаграммы при ошибке рендера игнорировала контекст: фронт всегда
подсовывал код C1/C2, а промпт запрещал его использовать («summary only, do NOT
copy code»). Модель генерировала что-то новое вместо починки, неудачный
результат безвозвратно затирал вкладку. Отдельно: расхождения между схемами,
WBS и ТЗ (уровни C4, enum ERD/OpenAPI, фантомные задачи сметы) обнаруживались
только глазами архитектора.

Решения по продукту (согласованы):
- repair чинит и OpenAPI-спеки тоже (ошибки YAML-валидатора);
- починка запускается автоматически при ошибке рендера (1 авто-попытка);
- история — одна предыдущая версия + кнопка «Откатить»;
- гейты проверок блокирующие; вес метрики: structure 30 / api 25 / data 20 / stack 15 / estimate 10, порог 85 без блокеров; история дрейфа хранится в БД.

## Decision

1. **Repair-контракт.** Payload job'а `diagram` и `DiagramReq`: `mode: "generate"|"repair"`,
   `currentCode`, `renderError`, `currentSpec`, `validationErrors`. Без полей —
   старое поведение.
2. **Промпты починки** (`buildRepairPrompt`, `buildRepairSpecPrompt`): текущий код —
   единственный источник правды; `Error line N` ±10 строк отдельным блоком;
   запреты: не переименовывать сущности, не менять технологии, вернуть полный код.
3. **Фронт** (`App.tsx`): per-tab ошибки рендера вместо глобальной; авто-repair
   при ошибке; `prevDiagrams` + кнопка «Откатить» (перезапись только при успехе);
   сброс истории при смене проекта.
4. **Серверный гейт**: отремонтированный puml обязан рендериться движком
   (до 2 кругов уточнения), спека — быть валидным YAML; потеря >30% имён
   сущностей отклоняется как «переписал заново». Иначе — ошибка вместо битого
   результата (фронт оставляет старую версию).
5. **Детерминированные проверки консистентности** (`consistency.go`): UI→БД
   (blocker), запрещённые облака (blocker), C3⊆C2, C2⊆Deploy, экстерналы C1,
   endpoints Sequence⊆OpenAPI, enum spec⊆ERD, FK в существующие таблицы
   (blocker), дубли/пустые/нулевые задачи WBS, мусор точности float.
6. **Метрика дрейфа**: штрафы blocker 25 / major 5 / minor 1 с капом веса
   категории; вердикт pass = скор ≥85 без блокеров.
7. **Batch-гейт**: `diagramAllProcessor` после генерации — один круг точечных
   починок по находкам + финальный отчёт в историю.
8. **История**: таблица `consistency_reports` (миграция 030), эндпоинты
   `POST /api/consistency/check`, `GET /api/consistency/history`.
9. **Вкладка «Консистентность»** в Мониторинге: скор, фильтр по тяжести,
   история, кнопки «Перепроверить» и «Перегенерировать» по диаграммным находкам.
   Пункт меню добавлен (заодно починено: «Дашборды»/«AI Jobs» вели в одно место).

## Consequences

- Неудачная починка больше не уничтожает данные: старая версия всегда под рукой.
- Лишний LLM-трафик ограничен: 1 авто-попытка repair + максимум 1 круг
  consistency-autofix на вкладку в batch.
- Порог 85 и веса — в коде (`ScoreReport`), меняются одной правкой.
- Файлы: `prompts_c4.go`, `job_processors.go`, `handlers_analysis_diagram.go`,
  `consistency.go`, `pool.go` (030), `routes.go`, `App.tsx`, `api.ts`,
  `SVGCanvas.tsx`, `DiagramContext.tsx`, `DashboardPage.tsx`, `MonitoringPage.tsx`.

## Files Affected

- `backend/internal/api/prompts_c4.go`
- `backend/internal/api/job_processors.go`
- `backend/internal/api/handlers_analysis_diagram.go`
- `backend/internal/api/consistency.go` (new)
- `backend/internal/api/consistency_test.go` (new)
- `backend/internal/db/pool.go`
- `backend/cmd/server/routes.go`
- `frontend/src/App.tsx`
- `frontend/src/services/api.ts`
- `frontend/src/components/SVGCanvas.tsx`
- `frontend/src/context/DiagramContext.tsx`
- `frontend/src/pages/DashboardPage.tsx`
- `frontend/src/pages/MonitoringPage.tsx`
