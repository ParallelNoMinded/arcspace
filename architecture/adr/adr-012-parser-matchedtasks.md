# ADR-012: Привязка нормативов к C4-схеме — исправление парсера и проводка matchedTasks

**Status:** Accepted
**Date:** 2026-07-16
**Author:** ArcSpace Team

## Context

Нормативы (normative_tasks) из БД не привязывались к элементам C4-схемы. 
Пользователь выбирает технологию на диаграмме (через `technology: "SEC-OP-05"`),
ожидая, что в панели WBS появятся соответствующие нормативы с полными DOD/DOR.

## Problem

Две корневые причины:

1. **Фронтенд-парсер D2 (`d2Parser.ts`) не обрабатывает однострочные блоки.**
   AI-промпты генерируют D2 в формате:
   ```
   web: "Web App" { shape: rectangle; technology: "SEC-OP-05" }
   ```
   Регулярка `blockDefRe` требует `{` в конце строки, а после `{` есть контент.
   Строка не матчится, технология не извлекается, `recognizedNorms` пуст.

2. **Бэкенд возвращает `matchedTasks` с полными DOD/DOR, но фронтенд игнорирует.**
   `enrichWithMatchedTasks` в `handlers_analysis_enrich.go` корректно парсит
   tech-теги из D2-строки и запрашивает БД. Но `updateFromAnalysis` в
   `useAnalyze.ts` не сохраняет `matchedTasks` в стейт.

## Decision

### Решение 1: Парсер — поддержка инлайн-блоков

Добавить шаг в `customParseD2`: если строка содержит `{` и после него есть
контент (не только `{` в конце), парсить содержимое внутри скобок как
inline-props (`technology`, `shape`).

### Решение 2: Проводка matchedTasks

- `useAnalyze.ts` — добавить `matchedTasks` в тип стейта и `updateFromAnalysis`
- `useDerivedData.ts` — предпочитать `matchedTasks` из анализа (если есть)
  вместо пересчёта через `customParseD2`
- `ReAnalyzeHandler` — добавить вызов `enrichWithMatchedTasks`

## Consequences

- Парсер теперь обрабатывает оба формата: многострочные блоки и однострочные
- `matchedTasks` доходят до компонента NormativePanel
- При reanalyze нормативы тоже подтягиваются
- Падение на `allNorms.slice(0, 6)` больше не маскирует проблему
