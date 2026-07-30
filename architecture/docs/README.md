# Architecture Diagrams

C4-диаграммы ArcSpace, выполненные в PlantUML (C4-PlantUML).

## Diagram List

| File | Description |
|------|-------------|
| `images/c1_context` | C1 Context — System Context диаграмма (ArcSpace и внешние системы) |
| `images/c2_container` | C2 Container — Backend API, Frontend, Supabase, PlantUML CLI |
| `images/er_diagram` | ER-модель PostgreSQL (domains, normative_tasks, task_recipes, task_bdd_scenarios) |
| `images/deployment_onprem` | Deployment — On-premise Kubernetes с air-gapped контуром |
| `images/deployment_cloud` | Deployment — Облачная конфигурация с внешними AI-провайдерами |
| `images/sequence_unified` | Sequence — Полный flow анализа требований до CSV-экспорта |

## Formats

- `.svg` — векторный (для просмотра в браузере)
- `.png` — растровый (для вставки в документацию)
- `.puml` — исходный код на PlantUML (если доступен)

## Regenerating Diagrams

```bash
# Требуется: PlantUML (java -jar plantuml.jar)
plantuml images/c1_context.puml
```