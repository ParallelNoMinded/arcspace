# ADR-001: Рефакторинг пайплайна генерации диаграмм

**Status:** Superseded (migrated from D2 to PlantUML)  
**Date:** 2026-07-14  
**Author:** ArcSpace Team

## Context

D2-схемы, генерируемые AI, содержали синтаксические ошибки и не всегда
проходили валидную компиляцию через `d2 --layout=elk`.

## Decision

Было решено внедрить трёхзвенную архитектуру обработки D2-кода. В текущей
реализации D2 полностью заменён на PlantUML C4, и данное решение утратило
актуальность. См. текущую архитектуру в `backend/internal/plantuml/` и
`backend/internal/api/handlers_render.go`.

## Consequences

- D2-пайплайн заменён на PlantUML C4 (c4-plantuml).
- Все D2-файлы, парсеры и трансформеры удалены из кодовой базы.
- Рендеринг SVG выполняется через PlantUML CLI внутри Docker-контейнера.
