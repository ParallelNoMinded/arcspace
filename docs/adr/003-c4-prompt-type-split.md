# ADR-003: Разделение C4-промптов — type-specific контент вынесен из общего system prompt

**Status:** Accepted  
**Date:** 2026-07-16  
**Author:** ArcSpace Team

## Context

`C4ArchitectSystemPrompt` (в `prompts_c4.go`) был единым блоком на ~120 строк,
содержащим инструкции для ВСЕХ типов C4-диаграмм (C1, C2, C3, Deploy, Sequence,
ER, API) в одном тексте:

- SHAFT 2d описывал element declarations для C1-акторов, C1-систем, C2-контейнеров,
  C3-компонентов, C2-БД — всё вместе.
- SHAFT 2e описывал boundaries, специфичные для C2.

При сборке финального промпта `C4PromptForType` этот блок вставлялся перед
type-specific инструкцией. В результате AI получал перемешанные указания:
промпт для C1 содержал примеры C2-контейнеров, промпт для C3 содержал примеры
C1-акторов и т.д. AI смешивал все уровни в один монолитный C2-подобный граф,
вместо 7 отдельных diagram types.

## Decision

Разделить общий system prompt на 3 блока, вставляемые в разной комбинации:

1. **`C4SharedSyntax`** — только то, что одинаково для ВСЕХ типов:
   - theme-id 303
   - title + scope comment
   - legend (generic, без привязки к уровням)
   - `|md ... |` формат (без примеров конкретных C4-уровней)
   - Relationship rules (intent + protocol, запрет bidirectional)
   - Naming conventions
   - Normative linking

2. **`C4NormativeLinking`** — SHAFT 3, одинаков для всех.

3. **Type-specific instructions** (`c1Instructions()`, `c2Instructions()` и т.д.) —
   каждый содержит ТОЛЬКО своё:
   - `CRITICAL: You MUST generate a {TYPE} diagram. NOT a {OTHER TYPES}.`
   - Element declaration ФОРМАТ, специфичный для этого типа
   - Правила компоновки, уникальные для этого типа
   - Чёткий список того, что ЗАПРЕЩЕНО включать (Forbidden list)

Порядок сборки:
```
header («Your task: generate a {TYPE} diagram. DIAGRAM TYPE: {TYPE}»)
requirements
context
typeInstructions
C4SharedSyntax
C4NormativeLinking
buildD2BestPracticesBlock(pt)  — few-shot example, свой для каждого типа
baseJSONInstruction
```

## Consequences

- Каждый промпт содержит ТОЛЬКО релевантные для своего типа инструкции.
- AI больше не видит C2-примеры в C1-промпте или C1-акторов в C3-промпте.
- Все 7 типов диаграмм должны производить разные, корректные схемы.
- Общие правила (синтаксис PlantUML, naming, relationships) не дублируются.
- При добавлении нового типа диаграммы достаточно написать одну `*Instructions()`
  функцию и добавить кейс в `C4PromptForType`.

## Files Affected

- `backend/internal/api/prompts_c4.go` — полная переработка: `C4ArchitectSystemPrompt`
  разделён на `C4SharedSyntax` + `C4NormativeLinking` + type-specific instruction
  функции.
