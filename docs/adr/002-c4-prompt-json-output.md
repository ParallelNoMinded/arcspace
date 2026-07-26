# ADR-002: C4 prompt JSON output instruction

**Status:** Accepted
**Date:** 2026-07-16
**Author:** ArcSpace Team

## Context

В рамках внедрения C4-стандартов в D2-генерацию был создан новый промпт-билдер `C4PromptForType()` в `prompts_c4.go`, который собирает:

- C4ArchitectSystemPrompt (SHAFT 1-3: pre-analysis, D2 syntax for C4, normative linking)
- Requirements (если есть)
- Context (если есть)
- Type-specific instructions (C1, C2, C3, Deploy, Sequence, ER, API)
- D2 best practices block + few-shot example

Все старые промпты (`buildC1Prompt`, `buildC2Prompt` и т.д.) завершались вызовом `baseJSONInstruction(...)`, который инструктировал AI вернуть JSON вида `{"d2Code": "...", "summary": "..."}`.

При переключении `BuildPrompt` на `C4PromptForType` (commit в 0.6.1) выяснилось, что `C4PromptForType` **не содержит JSON output instruction**. AI отвечает сырым D2-кодом (или в markdown-фenced block), валидатор `parseC4Response` / `ValidateAIResponse` не может распарсить ответ → возвращается `DefaultAnalysis()` (= статическая заглушка).

## Decision

Добавить `baseJSONInstruction` в конец возврата `C4PromptForType()`:

```go
return C4ArchitectSystemPrompt + reqBlock + ctxBlock + typeInstructions + "\n" +
    buildD2BestPracticesBlock(pt) + "\n" +
    baseJSONInstruction(
        `"d2Code": "D2 код диаграммы (только D2-код, без пояснений, без markdown-обрамления)"`,
        `"summary": "Краткое описание диаграммы на русском языке (1-2 предложения)"`,
    )
```

Инструкция явно указывает AI:
- Возвращать только JSON, без markdown fences и пояснений.
- Поле `d2Code` содержит чистый D2-код.
- Поле `summary` — краткое описание на русском.

## Consequences

- AI перестаёт отвечать сырым D2-кодом — все C4-запросы возвращают JSON, проходящий `parseC4Response`.
- `ValidateAIResponse` для типа `PTOther` также получает корректный JSON (этот тип не использует `C4PromptForType`, а использует старый `buildOtherPrompt` с `baseJSONInstruction` — он не был сломан).
- `PTEpics`, `PTStories`, `PTTasks` не используют `C4PromptForType` — их промпты не затронуты.
- Единая точка форматирования выхода для C4-диаграмм — при смене формата достаточно изменить `baseJSONInstruction` в одном месте.

## Files Affected

- `backend/internal/api/prompts_c4.go` — добавлен `baseJSONInstruction` в `C4PromptForType`
- `backend/internal/api/prompt_types.go` — `BuildPrompt` диспатчит C4 через `C4PromptForType`
