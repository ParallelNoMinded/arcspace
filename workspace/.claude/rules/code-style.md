---
description: Правила оформления кода для всех языков в проекте
globs: "backend/**/*.go, frontend/src/**/*.{ts,tsx}"
---
# Code Style

- Go: follow standard `gofmt` conventions; errors must be handled, not ignored
- TypeScript/React: use functional components with hooks; no class components
- All text in UI must be in Russian (JSON keys in English)
- No commented-out code; no `fmt.Println` / `console.log` in production
- Imports: group stdlib, external, internal with blank line separators
