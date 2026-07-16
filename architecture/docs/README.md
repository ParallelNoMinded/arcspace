# Architecture Diagrams

C4-диаграммы ArcSpace, выполненные в D2 с макетом ELK.

## Diagram List

| File | Description |
|------|-------------|
| `images/c1_context` | C1 Context — System Context диаграмма (ArcSpace и внешние системы) |
| `images/c2_container` | C2 Container — Backend API, Frontend, Supabase, D2 CLI |
| `images/er_diagram` | ER-модель PostgreSQL (domains, normative_tasks, task_recipes, task_bdd_scenarios) |
| `images/deployment_onprem` | Deployment — On-premise Kubernetes с air-gapped контуром |
| `images/deployment_cloud` | Deployment — Облачная конфигурация с внешними AI-провайдерами |
| `images/sequence_unified` | Sequence — Полный flow анализа требований до CSV-экспорта |

## Formats

- `.svg` — векторный (для просмотра в браузере)
- `.png` — растровый (для вставки в документацию)
- `.d2` — исходный код на языке D2 (если доступен)

## Regenerating Diagrams

```bash
# Требуется: d2 CLI (https://d2lang.com)
d2 --layout=elk images/c1_context.d2 images/c1_context.svg
```