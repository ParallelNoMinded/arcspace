# ADR-007: Performance Optimisation for AI Generation Pipeline

**Status:** Accepted
**Date:** 2026-07-19
**Author:** ArcSpace Team

## Context

Генерация архитектурного анализа занимала >10 минут при 6 последовательных AI-вызовах:

| Phase | Вызовы | Описание |
|-------|--------|----------|
| 1 | C1, Epics, Other | 3 параллельных (через goroutine) |
| 2 | C2, Stories | 2 параллельных (через goroutine) |
| 3 | Tasks | 1 последовательный |

Каждый вызов имел retry-цикл (до 3 попыток с exponential backoff), что при ошибках
провайдера умножало время ожидания. Лимит `MaxRequirementsLength = 30000` обрезал
большие требования, заставляя пользователя вручную сокращать входные данные.

## Options Considered

1. **Параллелизация всех 6 вызовов** — риск rate limiting провайдера + конкурентная запись.
2. **Объединение Epics+Stories** — убирает 1 вызов, Stories получает эпики из того же ответа.
3. **Разные модели под разные фазы** — требует конфигурации и тестирования.
4. **Удаление retry** — ошибки провайдера редки, retry добавляет 1-2 минуты ожидания.
5. **Уменьшение DefaultMaxTokens** — риск обрезания ответа AI.

## Decision

### 1. Удаление retry (Вариант E)

Функция `callAIWithRetry` удалена. Вместо неё используется прямой `callAI` —
один вызов без повторных попыток. Мотивация:

- Ошибки AI-провайдера (timeout, 5xx) происходят в <5% случаев
- Retry с exponential backoff (1s, 2s) не спасает при длительных сбоях
- При ошибке анализа пользователь нажимает "Re-analyze" вручную
- Экономия: до 2×(1+2) = 6 секунд на каждый сбойный вызов

### 2. Увеличение MaxRequirementsLength

`MaxRequirementsLength = 30000` → `100000`. Мотивация:

- Типовой PRD (ГОСТ 34 или BRD) занимает 40-70 KB текста
- Обрезание входных данных приводило к потере контекста и низкому качеству анализа
- AI-провайдеры поддерживают до 128K-200K токенов контекста

### 3. Отказ от объединения Epics+Stories (Вариант C)

Вариант C (объединение Epics+Stories в один промпт) был реализован, но **отменён**:
модель `z-ai/glm-5.2` (nvidia) не генерировала stories в одном ответе с epics,
что приводило к пустому WBS.

**Текущая схема** (6 вызовов, прежняя архитектура):
- Phase 1: C1, Epics, Other — 3 параллельных
- Phase 2: C2, Stories — 2 параллельных
- Phase 3: Tasks — 1 последовательный

### 4. Исправление парсинга Other (риски, слайды)

Функция `ValidateAIResponse` ожидала C4-поля (`pumlCode`, `C1Context`, `C2Containers`),
но `PTOther` их не содержит. Из-за этого парсинг возвращал ошибку, и все артефакты
(риски, слайды, recipe, BDD) молча пропадали.

**Исправление**: `parseArrayResponse` для каждого поля отдельно + JSON unmarshal для
`bddScenario`.

### 5. Исправление хардкода 30000

В `handlers_analysis_analyze.go` валидация длины требований использовала
хардкод `30000` вместо `MaxRequirementsLength`. При смене константы лимит
фактически не менялся.

## Consequences

+ Большие требования не обрезаются до 30000 символов (теперь 100000)
+ Risks, slides, recipe, BDD — парсятся и отображаются
+ Надёжная генерация WBS (раздельные Epics и Stories)
+ Retry-задержки устранены

— Время генерации: 6 AI вызовов (не 5)
— Потеря автоматического retry — пользователь нажимает Re-analyze при ошибке
— Большой `MaxRequirementsLength` дольше передаётся по сети

## Files Affected

- `backend/internal/api/constants.go` — MaxRequirementsLength: 30000 → 100000
- `backend/internal/api/handlers_analysis_analyze.go` — исправлен хардкод 30000 → `MaxRequirementsLength`
- `backend/internal/api/analyze_ai.go` — удалён callAIWithRetry, оставлен callAI
- `backend/internal/api/analyze_orchestrator.go` — Phase 1: Epics (вместо EpicsStories); Phase 2: C2 + Stories параллельно; Other: parseArrayResponse вместо ValidateAIResponse
- `backend/internal/api/prompt_types.go` — удалён PTEpicsStories + buildEpicsStoriesPrompt
