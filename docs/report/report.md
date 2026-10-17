# Технический отчёт: Архитектура ArcSpace

> **Исторический документ (MVP, июнь 2026).** Описывает первую версию: Supabase, on-prem Kubernetes, роутер Gemini/OpenAI/vLLM. Актуальная архитектура — [`README.md`](../../README.md), [`docs/manual/02-architecture.md`](../manual/02-architecture.md) и [ADR](../adr/README.md).

**Версия:** 1.0  
**Дата:** 30 июня 2026 г.  
**Статус:** Утверждено (MVP)

## 1. Введение

ArcSpace — это инструмент системного архитектора, который автоматически генерирует архитектурные C4-диаграммы и WBS-сметы из текстовых требований на естественном языке. Система спроектирована для работы как в облачных средах (Gemini API), так и в закрытых (air-gapped) контурах (локальный vLLM).

## 2. System Context (C1)

Система состоит из четырёх ключевых элементов:
1. **Frontend UI** — React SPA для ввода требований и просмотра результатов
2. **Backend API** — Go-сервер на порту 8080
3. **PlantUML CLI** — локальный рендерер PlantUML
4. **Supabase DB** — PostgreSQL для хранения каталога нормативных задач

Внешние системы: Google Gemini / OpenAI API / vLLM (локальный), система «Доля» (импорт CSV).

## 3. Containers (C2)

Backend API (Go) состоит из:
- **AI Router** — роутер провайдеров (Google, OpenAI, Ollama, vLLM)
- **PlantUML Renderer** — обёртка PlantUML CLI
- **Normatives Handler** — загрузка нормативных задач из Supabase или in-memory фолбэка
- **CSV Generator** — генерация WBS-ведомости

## 4. ER-модель

Таблицы PostgreSQL:
- **domains** — категории (SEC-OP, RAG-OP)
- **normative_tasks** — задачи с оценками Traditional/Vibecoding часов
- **task_recipes** — пошаговые рецепты для ИИ
- **task_bdd_scenarios** — BDD-сценарии приёмки

## 5. Deployment

On-premise Kubernetes:
- Pool 0: Envoy/Nginx Ingress
- Pool 1: Backend API Go (2 реплики) + PlantUML CLI sidecar
- Pool 2: GPU-нода с vLLM (NVIDIA A100, 16+ GB VRAM)
- Data Layer: PostgreSQL HA (Patroni) + HashiCorp Vault
- Monitoring: OpenTelemetry → Prometheus → Grafana

## 6. Sequence Flow

1. Архитектор вводит требования в UI
2. Frontend отправляет POST /api/analyze на Go-бэкенд
3. Go-бэкенд вызывает LLM (Gemini/OpenAI/vLLM) с structured output
4. LLM возвращает JSON с pumlCode и анализом
5. Go-бэкенд рендерит PlantUML → SVG через PlantUML CLI
6. Frontend отображает SVG + WBS-панель
7. Пользователь экспортирует CSV для импорта в «Долю»

## 7. Architectural Decision Records (ADR)

| ADR | Название | Статус |
|-----|----------|--------|
| 001 | Structured Output Standard (Gemini JSON Mode) | Принято |
| 002 | MVP Scope | Принято |
| 003 | Go как единый язык бэкенда | Принято |
| 004 | C4 Model (PlantUML) | Принято |
| 005 | Multi-Provider AI Router | Принято |
| 006 | Air-Gapped LLM контур (vLLM) | Принято |
| 007 | WBS-каталог в Supabase | Принято |
| 008 | CSV-экспорт в Доля | Принято |