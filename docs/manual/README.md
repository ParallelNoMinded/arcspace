# Руководство пользователя ArcSpace

**ArcSpace** — платформа для архитектурного проектирования: анализ PRD-требований, построение C4-диаграмм (PlantUML + интерактивный SVG), WBS-декомпозиции, оценки трудозатрат (в т.ч. с учётом Friction Matrix / I_corp), генерации презентационных материалов (слайды + PPTX/PDF) и экспорта архитектурной документации в GitLab.

---

## Содержание

| Раздел | Описание |
|--------|----------|
| [01 — Сущности](01-entities.md) | Все типы данных: фронтенд (TypeScript), бэкенд (Go), база данных (PostgreSQL) |
| [02 — Архитектура системы](02-architecture.md) | Модульная архитектура, request flow, аутентификация, ключевые паттерны |
| [03 — Фронтенд: страницы и компоненты](03-frontend-pages.md) | Страницы, навигация, WBS-редактор, слайды, состояние |
| [04 — Бэкенд: сервисы и API](04-backend-services.md) | Эндпоинты, RBAC, AI pipeline, MCP, Friction, GPU Calc, GitLab-экспорт |
| [05 — Сценарии пользователя](05-workflows.md) | End-to-end сценарии, включая **первый путь архитектора** |
| [06 — Туториал сдачи проекта](06-tutorial.md) | Пошаговая инструкция: от входа до презентации архитектуры |
| [07 — Конфигурация и запуск](07-configuration.md) | Все env-переменные, .env, Docker, GitLab OIDC, PlantUML |
| [08 — База данных](08-database.md) | Таблицы, миграции, связи, seed-данные |
| [09 — ML Delivery Pipeline](09-ml-delivery.md) | Документы DS, проверка согласованности, пробелы, WBS и метрики |

---

## Основные возможности

- **Анализ PRD** — загрузка требований, AI-извлечение эпиков и историй, генерация проекта
- **C4-диаграммы** — 7 уровней: C1 (System Context), C2 (Containers), C3 (Components), Deployment, Sequence, ER, API Map
- **PlantUML-рендеринг** — редактор кода слева, интерактивное SVG-полотно справа (backend-рендер, Java); авто-исправление @startuml/@enduml; зум, перетаскивание, экспорт
- **Swagger Editor** — на вкладке API вместо SVG рендерится OpenAPI-редактор
- **WBS-декомпозиция** — Состав: фазы → эпики → истории → задачи, drag-n-drop, калькуляция стоимости, применение фрикшион-множителя
- **Кнопка «В Долю»** — отправка WBS в внешний Estimator (project-estimator)
- **Кнопка «В GitLab»** — создание нового проекта GitLab с папкой `architecture/`: CI/CD, схемы (puml+png), отчёт, нулевой ADR, OpenAPI
- **Риски** — unrecognized-технологии, маппинг на норматив или client_risk, регенерация
- **Агентный режим** — AI-чат по Anthropic-совместимому API (`/api/fcc/v1/messages`), MCP-инструменты, навыки (SKILL.md), провайдеры
- **Нормативы** — каталог управляемых эталонных задач (DoR/DoD, часы, категории)
- **Friction-анализ** — Enterprise Friction Matrix, индекс корпоративной сложности I_corp
- **GPU-калькулятор** — sizing инференса LLM и импорт с тегифис
- **Слайды защиты** — презентация из диаграмм + метрик, экспорт PPTX / PDF
- **Роли (RBAC)** — viewer / architect / catalog_editor / admin, идентичность через GitLab OIDC

---

## Быстрая навигация

| Цель | Куда идти |
|------|-----------|
| Первый запуск и вход | `05-workflows.md` → «Путь архитектора 1», `07-configuration.md` |
| Начать анализ PRD | `06-tutorial.md` → Шаги 1–4 |
| Понять все кнопки на страницах | `03-frontend-pages.md` |
| Найти нужный API-эндпоинт | `04-backend-services.md` |
| Схема базы данных | `08-database.md` |
| Настройка окружения | `07-configuration.md` |
| Архитектура и request flow | `02-architecture.md` |
| End-to-end сценарии | `05-workflows.md` |

---

## Стек

| Компонент | Технология |
|-----------|------------|
| Фронтенд | React 19, TypeScript, Vite, Tailwind CSS, Lucide, dnd-kit, PPTX/PDF |
| Бэкенд | Go 1.25 (stdlib `net/http` + `http.ServeMux`, pgx/v5), godotenv |
| База данных | PostgreSQL (через Supabase / DATABASE_URL, драйвер pgxpool) |
| ИИ | OpenRouter / Groq / NVIDIA NIM / Ollama / GitHub Models / DeepSeek, streaming SSE |
| Модели FCC | `MODEL`, `MODEL_OPUS`, `MODEL_SONNET`, `MODEL_HAIKU` (по умолчанию `nvidia/z-ai/glm-5.2`) |
| Диаграммы | PlantUML (C4-шаблоны), Java-рендер (SVG/PNG) |
| Аутентификация | oauth2-proxy → GitLab OIDC (заголовок `X-Forwarded-Email`) + RBAC, или `X-Dev-Email` в dev |
| Экспорт в GitLab | GitLab REST API v4 (PRIVATE-TOKEN) |
