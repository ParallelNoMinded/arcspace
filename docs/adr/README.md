# Architecture Decision Records

All architectural decisions for ArcSpace are recorded as ADR files in this directory.

| # | Title | Status | Date |
|---|-------|--------|------|
| [001](001-d2-pipeline-refactoring.md) | Рефакторинг пайплайна генерации диаграмм | Superseded | 2026-07-14 |
| [002](002-c4-prompt-json-output.md) | C4 prompt JSON output instruction | Accepted | 2026-07-16 |
| [003](003-c4-prompt-type-split.md) | Разделение C4-промптов — type-specific контент | Accepted | 2026-07-16 |
| [004](004-opencode-persistent-rules.md) | OpenCode persistent rules for changelog and ADR | Accepted | 2026-07-17 |
| [005](005-wbs-enhancement.md) | WBS Enhancement — mandatory epics, min 5 tasks, norm cross-ref, friction matrix | Accepted | 2026-07-17 |
| [006](006-wbs-editing.md) | WBS Editing — CRUD for Epics, Stories, Tasks | Accepted | 2026-07-17 |
| [007](007-generation-performance.md) | Performance Optimisation for AI Generation Pipeline | Accepted | 2026-07-19 |
| [008](008-hf-import-raw-config.md) | HF Import — raw config.json для архитектурных параметров | Accepted | 2026-07-19 |
| [009](009-job-queue.md) | Серверная очередь AI-заданий (job-модель) | Accepted | 2026-08-03 |
| [010](010-structured-output.md) | Стандартизация на Structured Output (Gemini JSON Mode) | Accepted | 2026-06-30 |
| [011](011-mvp-scope.md) | MVP ArcSpace — C4-диаграммы, WBS-каталог, CSV-экспорт | Accepted | 2026-06-30 |
| [012](012-go-backend.md) | Go как единый язык бэкенда | Accepted | 2026-06-30 |
| [013](013-d2-c4-model.md) | C4 Model для архитектурных диаграмм (D2) | Accepted | 2026-06-30 |
| [014](014-multi-provider-ai-router.md) | Multi-Provider AI Router (Google / OpenAI / vLLM / Ollama) | Accepted | 2026-06-30 |
| [015](015-air-gapped-llm.md) | Air-Gapped LLM контур (vLLM) | Accepted | 2026-06-30 |
| [016](016-wbs-catalog-supabase.md) | WBS-каталог в Supabase с BDD-сценариями | Accepted | 2026-06-30 |
| [017](017-csv-export-dolya.md) | Экспорт ведомости в CSV формат Доля | Accepted | 2026-06-30 |
| [018](018-nvidia-glm-pipeline-agent-c4.md) | NVIDIA GLM Pipeline + FCC Agent + C4 Architecture Split | Accepted | 2026-07-12 |
| [019](019-repository-structure.md) | Реструктуризация репозитория | Accepted | 2026-07-14 |
| [020](020-arrow-directions.md) | Стрелки направлений в PlantUML C4 | Superseded | 2026-07-14 |
| [021](021-parser-matchedtasks.md) | Сопоставление типов задач на C4-схеме — хардкод норм по matchedTasks | Accepted | 2026-07-16 |
| [022](022-bdd-evaluation.md) | BDD-оценка — счётчик задач для вычисления AI-реалистичности | Accepted | 2026-07-16 |
| [023](023-wbs-decomposition.md) | WBS-декомпозиция — добавление дерева Эпики→Стори→Задачи | Accepted | 2026-07-16 |
| [024](024-two-roles.md) | Две роли вместо четырёх: developer + admin | Accepted | 2026-09-22 |
| [025](025-client-routing-project-links.md) | Клиентский роутинг и постоянные ссылки на проекты | Accepted | 2026-09-30 |
| [026](026-wbs-dolya-parity.md) | WBS-редактор идентичен Доле (project-estimator) | Accepted | 2026-10-01 |
| [027](027-norm-based-estimates.md) | Оценка задач по нормированию: две оценки, обоснование, риски без норматива | Accepted | 2026-10-07 |
| [028](028-diagram-repair-consistency.md) | Repair-режим диаграмм и метрика дрейфа артефактов | Accepted | 2026-10-07 |
| [029](029-wbs-task-tracks.md) | Отдельные наборы задач WBS для полной и AI-разработки | Accepted | 2026-10-08 |
| [030](030-hermes-wbs-generation.md) | Генерация WBS агентом Hermes, ArcSpace — просмотр | Accepted | 2026-10-09 |
| [031](031-hermes-calibration.md) | Калибровка Hermes по экспертным оценкам «Доли» | Accepted | 2026-10-09 |
| [032](032-estimation-guide-approval.md) | Руководство по оценке с одобрением правок калибровки | Accepted | 2026-10-09 |
| [033](033-hermes-consistency.md) | Оценка Hermes и проверка консистентности | Accepted | 2026-10-09 |
| [034](034-hermes-llm-proxy.md) | Модель Hermes через ArcSpace с глобальным ключом OpenRouter | Accepted | 2026-10-09 |
| [035](035-sirin-prd-sync.md) | PRD из Сирин (SalesWiki) на стартовом экране | Accepted | 2026-10-09 |
| [036](036-task-model-routing.md) | Ключи и модели по типам задач | Accepted | 2026-10-10 |
| [037](037-hermes-cost.md) | Стоимость генерации WBS в Hermes — кеш промпта и меньше ходов | Accepted | 2026-10-10 |
| [038](038-hermes-on-demand.md) | Hermes — экспериментальная генерация WBS по кнопке | Accepted | 2026-10-10 |
| [039](039-quality-drift-metrics.md) | Мера качества Q и метрика дрейфа D | Accepted | 2026-10-10 |
| [040](040-prompt-connectivity-determinism.md) | Реестр архитектуры в промптах и детерминированная генерация | Accepted | 2026-10-10 |
| [041](041-arch-model.md) | Единая модель архитектуры (ArchModel) и схемы из неё | Accepted | 2026-10-10 |
| [042](042-generation-cache-runs.md) | Кэш генерации, «с нуля» и история прогонов | Accepted | 2026-10-11 |
| [043](043-prd-patch.md) | Новая версия PRD — патч от базового проекта | Accepted | 2026-10-11 |
| [044](044-developer-tools-monitoring.md) | Рабочие инструменты разработчика, мониторинг и админка — только админу | Accepted | 2026-10-11 |
| [045](045-hermes-user-runtime.md) | Личный рантайм Hermes — своя подписка Claude или ChatGPT | Accepted | 2026-10-10 |
| [046](046-analysis-presets.md) | Плашки моделей для запуска анализа (RnD / MVP / Production) | Accepted | 2026-10-11 |
| [047](047-feedback.md) | Обратная связь по ArcSpace: форма и разбор у админа | Accepted | 2026-10-14 |
| [048](048-feedback-backlog.md) | Бэклог обращений: входящие, раздел, приоритет, исполнитель | Accepted | 2026-10-14 |
| [049](049-onboarding.md) | Обязательное обучение: первый вход и разделы | Accepted | 2026-10-16 |
| [050](050-quality-calibration.md) | Калибровка Q и D на эталонном проекте (ранее второй ADR-044) | Accepted | 2026-10-11 |
| [051](051-observability.md) | Observability — OpenTelemetry, Loki/Tempo/Phoenix/Prometheus/Grafana (ранее `adr-015-observability.md`) | Accepted | 2026-08-30 |
| [052](052-product-funnel-analytics.md) | Продуктовая аналитика воронки и North Star | Accepted | 2026-10-17 |
| [053](053-project-docs-gitlab-sync.md) | Публикуемая документация проекта в GitLab | Accepted | 2026-10-19 |
| [054](054-project-list-scopes.md) | Разделы списка проектов и административная навигация | Accepted | 2026-10-20 |
| [055](055-project-status-summary.md) | Серверная сводка готовности проекта | Accepted | 2026-10-20 |
| [056](056-plantuml-render-cache.md) | Кэширование рендеринга PlantUML в процессе API | Accepted | 2026-10-20 |
| [057](057-archmodel-module.md) | Модель архитектуры — отдельный модуль `internal/archmodel` | Accepted (expand) | 2026-10-21 |
| [058](058-project-context-assistant-dialog.md) | Помощник в контексте открытого проекта | Accepted | 2026-10-22 |
| [059](059-deploy-topology-facts.md) | Топология Deploy из явных фактов PRD | Accepted | 2026-10-23 |
| [060](060-deploy-topology-contract.md) | Единый контракт фактов Deploy | Accepted | 2026-10-23 |
| [061](061-ml-delivery-pipeline.md) | ML Delivery Pipeline в проекте ArcSpace | Proposed | 2026-11-09 |
| [062](062-ml-delivery-review-quality.md) | Проверка и метрики ML Delivery | Proposed | 2026-11-18 |
| [063](063-mai-ship-pilot.md) | Пилот MAI Ship в режиме observe | Proposed | 2026-12-02 |
| [064](064-diagram-service.md) | Генерация схем для внешних сервисов | Proposed | 2026-12-15 |
| [065](065-diagrams-https.md) | HTTPS-доступ к сервису диаграмм | Proposed | 2026-12-16 |
| [066](066-radar.md) | Оценка DS-задач через Radar | Proposed | 2026-12-23 |
| [067](067-gpu-calc-tariffs.md) | Тарифы, сметы и режимы обработки в GPU-калькуляторе | Accepted | 2026-08-08 |
| [068](068-api-split-gitlabx.md) | Разделение `internal/api` — предметные пакеты (gitlabx, sirin, hermes, wbsapi) | Accepted | 2026-12-30 |

## Нумерация

Номер ADR — номер файла, один номер — один документ. Новый ADR берёт следующий свободный номер после максимального.

- 2026-10-17: номер 044 был занят двумя ADR — «Калибровка Q и D» перенесена в 050 (ссылки на неё в коде и ADR-039 обновлены); ADR-044 — рабочие инструменты разработчика. `adr-015-observability.md` конфликтовал с 015 (air-gapped) — теперь 051.
- В файлах 010–023 заголовок исторически содержал другой номер (ADR-001…ADR-014) — заголовки приведены к номеру файла, прежний номер указан в начале документа. Ссылки «ADR-00N» внутри этих старых документов — их собственная прежняя нумерация.

## ADR Lifecycle

- **Proposed** — under discussion, not yet accepted
- **Accepted** — agreed and implemented
- **Deprecated** — superseded by a later ADR
- **Superseded** — replaced by a newer ADR
