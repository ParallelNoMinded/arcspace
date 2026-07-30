# ADR-002: C4 prompt JSON output instruction

**Status:** Accepted
**Date:** 2026-07-16
**Author:** ArcSpace Team

## Context

В рамках внедрения C4-стандартов был создан новый промпт-билдер `C4PromptForType()` в `prompts_c4.go`, который собирает:

- C4ArchitectSystemPrompt
- Requirements (если есть)
- Context (если есть)
- Type-specific instructions (C1, C2, C3, Deploy, Sequence, ER, API)
- Best practices block + few-shot example

Все старые промпты завершались вызовом `baseJSONInstruction(...)`, который инструктировал AI вернуть JSON вида `{"pumlCode": "...", "summary": "..."}`.

При переключении `BuildPrompt` на `C4PromptForType` выяснилось, что `C4PromptForType` **не содержит JSON output instruction**. AI отвечал сырым PlantUML-кодом, валидатор `parseC4Response` / `ValidateAIResponse` не мог распарсить ответ → возвращалась `DefaultAnalysis()` (= статическая заглушка).

## Decision

Добавить `baseJSONInstruction` в конец возврата `C4PromptForType()`:

```go
return C4ArchitectSystemPrompt + reqBlock + ctxBlock + typeInstructions + "\n" +
    buildBestPracticesBlock(pt) + "\n" +
    baseJSONInstruction(
        `"pumlCode": "PlantUML C4 код диаграммы (без пояснений, без markdown-обрамления)"`,
        `"summary": "Краткое описание диаграммы на русском языке (1-2 предложения)"`,
    )
```

Инструкция явно указывает AI:
- Возвращать только JSON, без markdown fences и пояснений.
- Поле `pumlCode` содержит чистый PlantUML-код.
- Поле `summary` — краткое описание на русском.

## Consequences

- AI перестаёт отвечать сырым PlantUML-кодом — все C4-запросы возвращают JSON, проходящий `parseC4Response`.
- Единая точка форматирования выхода для C4-диаграмм — при смене формата достаточно изменить `baseJSONInstruction` в одном месте.

## Files Affected

- `backend/internal/api/prompts_c4.go` — добавлен `baseJSONInstruction` в `C4PromptForType`
- `backend/internal/api/prompt_types.go` — `BuildPrompt` диспатчит C4 через `C4PromptForType`
