# ArcSpace Architecture Documentation

Проектная документация сервиса ArcSpace — инструмента системного архитектора для автоматической генерации D2-диаграмм и WBS-смет из текста требований.

## Версия
0.1.0 (MVP)

## Технологический стек
- **Backend:** Go 1.23 (net/http, pgx, go-openai, google-generative-ai-go)
- **Frontend:** React 19 + TypeScript 5.8 + Vite 6 + Tailwind v4
- **Database:** Supabase (PostgreSQL + pgvector)
- **AI:** Google Gemini / OpenAI-compatible / vLLM (multi-provider router)
- **Diagrams:** D2 language with ELK layout engine
- **Deployment:** On-premise Kubernetes (air-gapped, optional)

## Содержание документации
- `adr/` — Architectural Decision Records (8 ADR, [индекс](adr/))
- `api/openapi.yaml` — OpenAPI 3.0 спецификация
- `docs/` — [Диаграммы и схемы](docs/README.md) (C1, C2, ER, deployment, sequence)
- `report/report.md` — Полный архитектурный отчёт

## Быстрый старт
```bash
# Backend (Go)
cd backend && go run ./cmd/server

# Frontend (React)
npm run dev
# Frontend доступен на http://localhost:5173
# Go API на http://localhost:8080
```

## Architectural Decision Records

| ADR | Название | Статус |
|-----|----------|--------|
| 001 | [Стандартизация на Structured Output](adr/adr-001-structured-output.md) | Принято |
| 002 | [MVP Scope](adr/adr-002-mvp-scope.md) | Принято |
| 003 | [Go как единый язык бэкенда](adr/adr-003-go-backend.md) | Принято |
| 004 | [D2 + C4 Model для архитектурных диаграмм](adr/adr-004-d2-c4-model.md) | Принято |
| 005 | [Multi-Provider AI Router](adr/adr-005-multi-provider-ai-router.md) | Принято |
| 006 | [Air-Gapped LLM контур (vLLM)](adr/adr-006-air-gapped-llm.md) | Принято |
| 007 | [WBS-каталог в Supabase](adr/adr-007-wbs-catalog-supabase.md) | Принято |
| 008 | [Экспорт смет в CSV для системы Доля](adr/adr-008-csv-export-dolya.md) | Принято |