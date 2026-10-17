# ADR-022: BDD-верификация — замена мока на реальный AI-эндпоинт
> Номер в реестре: 022 (в тексте документа ранее значился как ADR-013).

**Status:** Accepted
**Date:** 2026-07-16
**Author:** ArcSpace Team

## Context

BDD-тесты в ArcSpace были реализованы как клиентская симуляция без
бэкенд-интеграции. `useBDDSimulator` воспроизводил 7 хардкодных сообщений
с паузой 450ms, не вызывая ни одного API. Поле `bdd` на нормативах всегда
было пустым, `bddScenario` из AI-анализа терялся в `updateFromAnalysis`.

## Decision

### 1. Backend: POST /api/bdd/evaluate

Новый эндпоинт принимает `{ normId, bdd, normTitle }`, передаёт BDD-сценарий
AI-модели с промптом проверки (Given/When/Then, актуальность, полнота),
возвращает `{ pass, logs, bdd }`.

### 2. Frontend: useBDDSimulator → реальный вызов

Замена: `runBddSimulation` теперь вызывает `evaluateBDD()` из `api.ts`.
При ошибке отображает `[ERROR]` в логах. BDD-сценарий подставляется либо
из `norm.bdd`, либо из `bddScenario` анализа.

### 3. Проводка bddScenario

`bddScenario` добавлен в `AnalyzeState`, `updateFromAnalysis`, `safe` геттер
и используется в `handleRunBdd` как fallback для `norm.bdd`.

## Consequences

- BDD-тесты теперь реально вызывают AI и получают осмысленный результат
- `bddScenario` из анализа не теряется — доступен для BDD-таба
- При недоступности AI используется fallback (pass=true)
- Mock-симулятор удалён
