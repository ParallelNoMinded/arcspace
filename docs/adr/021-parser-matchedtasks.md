# ADR-021: Привязка нормативов к C4-схеме — исправление парсера и проводка matchedTasks
> Номер в реестре: 021 (в тексте документа ранее значился как ADR-012).

**Status:** Accepted
**Date:** 2026-07-16
**Author:** ArcSpace Team

## Context

Нормативы (normative_tasks) из БД не привязывались к элементам C4-схемы. 
Пользователь выбирает технологию на диаграмме (через `technology: "SEC-OP-05"`),
ожидая, что в панели WBS появятся соответствующие нормативы с полными DOD/DOR.

## Problem

Две корневые причины:

1. **Парсер PlantUML не обрабатывал однострочные inline-блоки с technology-тегами.**
   Регулярка требовала `{` в конце строки, а после `{` был контент.
   Строка не матчилась, технология не извлекалась, `recognizedNorms` пуст.

2. **Бэкенд возвращает `matchedTasks` с полными DOD/DOR, но фронтенд игнорирует.**
   `enrichWithMatchedTasks` корректно парсит tech-теги из строки диаграммы
   и запрашивает БД. Но `updateFromAnalysis` не сохраняет `matchedTasks` в стейт.

## Decision

### Решение 1: Парсер — поддержка инлайн-блоков

Добавить поддержку однострочных inline-блоков с technology-тегами
(например, `technology: "SEC-OP-05"`).

### Решение 2: Проводка matchedTasks

- `useAnalyze.ts` — добавить `matchedTasks` в тип стейта и `updateFromAnalysis`
- `useDerivedData.ts` — предпочитать `matchedTasks` из анализа (если есть)
  вместо пересчёта через парсер
- `ReAnalyzeHandler` — добавить вызов `enrichWithMatchedTasks`

## Consequences

- Парсер теперь обрабатывает оба формата: многострочные блоки и однострочные
- `matchedTasks` доходят до компонента NormativePanel
- При reanalyze нормативы тоже подтягиваются
- Падение на `allNorms.slice(0, 6)` больше не маскирует проблему
