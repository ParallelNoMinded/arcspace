# Architecture Diagrams

C4-диаграммы ArcSpace, выполненные в PlantUML (C4-PlantUML).

## Состав диаграмм

| Файл | Описание |
|------|----------|
| `diagrams/c1_context.puml` | C1 Context — System Context диаграмма (ArcSpace и внешние системы: AI-провайдеры, Supabase, PlantUML CLI, Kubernetes) |
| `diagrams/c2_container.puml` | C2 Container — Backend API (Go), Frontend (React), PostgreSQL, AI Router, PlantUML CLI |
| `diagrams/er_diagram.puml` | ER-модель PostgreSQL (normative_tasks, WBS-структура, agent sessions, GPU models) |
| `diagrams/deployment_onprem.puml` | Deployment — On-premise Kubernetes с air-gapped контуром (vLLM, Ollama, Vault) |
| `diagrams/deployment_cloud.puml` | Deployment — Облачная конфигурация с внешними AI-провайдерами |
| `diagrams/sequence_unified.puml` | Sequence — Полный flow анализа требований до CSV-экспорта |

## Форматы

- `.puml` — исходный код на PlantUML C4 (основной формат, версионируется в git)
- `.svg` — векторный рендер (генерируется CI/CD)
- `.png` — растровый рендер (для вставки в документацию)

## Регенерация диаграмм

### Локально (требуется Java + PlantUML)
```bash
# Установка PlantUML (однократно)
java -jar plantuml.jar diagrams/*.puml

# Рендер конкретной диаграммы
java -jar plantuml.jar diagrams/c1_context.puml
```

### В CI/CD
Рендер выполняется автоматически на этапе `render-diagrams` (см. `.gitlab-ci.yml`).
