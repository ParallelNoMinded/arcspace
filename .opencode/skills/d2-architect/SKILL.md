---
name: d2-architect
description: >
  Универсальный мета-скилл для генерации качественных D2-диаграмм 7 типов (C1-C7).
  Извлекает best practices из drawio-skill (6 пресетов, grid-aligned, self-check),
  plantuml-skill (10+ UML-типов, workflow), clean-architecture (Dependency Rule,
  concentric layers), AWS-cloud-diagrams (deployment topologies), graphviz (subgraph
  clusters, edge routing). Применяет их к D2-генерации через backend промпты.
license: MIT
tags: [d2, c4, architecture, diagram, clean-architecture, drawio, plantuml, graphviz, aws]
metadata:
  author: arcspace
  version: "1.0.0"
  diagrams:
    c1: "System Context — hub-and-spoke, actors, external systems"
    c2: "Containers — tiered layout, 5 слоёв, deployment boundaries"
    c3: "Components — clean-architecture слои, Dependency Rule, ports/adapters"
    deploy: "Deployment — Region/AZ/VPC/K8s/VM топология"
    sequence: "Sequence — lifelines, request/response, async events"
    er: "Entity-Relationship — tables, keys, indexes, relationships"
    api: "API Map — resource tree, methods, class groups"
---

# D2 Architect Meta-Skill

Универсальные принципы построения качественных D2-диаграмм, извлечённые из drawio-skill, plantuml-skill, clean-architecture-skills, AWS-cloud-diagrams и graphviz.

## Universal Diagramming Principles

### 1. Shape Selection (из drawio presets + plantuml types)

| Тип элемента | drawio preset | plantuml | D2 shape | Когда использовать |
|-------------|--------------|----------|----------|-------------------|
| Actor / User | Actor | actor | `person` | Люди, роли, пользователи |
| External System | Cloud | component | `cloud` | Внешние системы, сервисы |
| API Gateway | Gateway | boundary | `oval` | Шлюзы, прокси, балансировщики |
| Service | Rectangle | component | `rectangle` | Микросервисы, модули, компоненты |
| Database | Cylinder | database | `cylinder` | Реляционные БД, хранилища |
| Cache | Cylinder (red) | node | `cylinder` | Redis, Memcached (пометить technology) |
| Queue / Stream | Queue | queue | `queue` | Kafka, RabbitMQ, SQS |
| Table | ERD Entity | entity (erd) | `sql_table` | Таблицы в ER-диаграммах |
| Class / Group | Container | package | `class` | Группы эндпоинтов, API-классы |
| Boundary | Container | rectangle | `container { ... }` | Deployment-рамки (k8s, vm, vpc) |

### 2. Layout Strategy (из drawio grid-aligned + graphviz clusters)

- **C1 (Context)**: hub-and-spoke — акторы и внешние системы вокруг центральной
- **C2 (Containers)**: строгая sequential tiering Client→Gateway→Engine→Data→Monitoring
- **C3 (Components)**: concentric layers — Presentation→Application→Domain→Infrastructure
- **Deploy**: hierarchical — Region→AZ/VPC→K8s/VM→Pod/Service
- **Sequence**: time-down, actor horizontal
- **ER**: entity clusters, relationships orthogonal
- **API**: resource tree, depth-first nesting

### 3. Boundary Patterns (из AWS-cloud + clean-architecture)

- `k8s: "K8s Cluster" { ... }` — kubernetes граница (синяя рамка)
- `observability: "Observability" { ... }` — мониторинг стек (зелёная рамка)
- `vm: "VM Name" { ... }` — виртуальная машина (оранжевая рамка)
- `vpc: "VPC Name" { ... }` — сетевой периметр
- `bounded_context: "Module Name" { ... }` — clean-architecture bounded context

### 4. Edge / Connection Rules (из graphviz + drawio)

- Всегда слева направо или сверху вниз (direction: right/down)
- Corridor routing: группировать однотипные соединения (metrics/logs/traces)
- Hub strategy: центральный узел для маршрутизации вместо N² связей

### 5. Self-Check & Refinement (из drawio self-check)

После генерации проверить:
- Нет ли циклов в графе
- Все ли узлы связаны
- Правильные ли shapes для типов элементов
- Соблюдена ли последовательность слоёв
- Все ли связи имеют label (протокол/порт)
- Нет ли запрещённых конструкций (subgraph, graph TD/LR, end)

## 7 Diagram Recipes

### C1 — System Context
- **Direction**: right
- **Shapes**: person для акторов, cloud для внешних систем, rectangle для системы
- **Структура**: hub-and-spoke (все связи только с центральной системой)
- **Boundaries**: не нужны (одна система)
- **Anti-pattern**: связи между акторами напрямую

### C2 — Containers
- **Direction**: right
- **Tiers**: Client → Gateway → Engine → Data → Monitoring
- **Shapes**: oval для gateway, rectangle для сервисов, cylinder для БД, queue для брокеров
- **Boundaries**: k8s для микросервисов, observability для мониторинга
- **Edges**: строго между tiers, с указанием протокола

### C3 — Components
- **Direction**: right
- **Tiers**: Presentation → Application → Domain → Infrastructure
- **Dependency Rule**: стрелки ТОЛЬКО внутрь (Application→Domain, НЕ наоборот)
- **Shapes**: rectangle для компонентов, hexagon для портов/адаптеров
- **Boundaries**: bounded_context для модулей

### Deploy — Deployment
- **Direction**: down
- **Tiers**: Region → Availability Zone → VPC → K8s/VM → Pod/Service
- **Shapes**: cylinder для БД, oval для балансировщиков, rectangle для сервисов
- **Boundaries**: nested (Region в VPC, VPC в Subnet)

### Sequence — Sequence Diagram
- **Direction**: right
- **Участники**: person для акторов, rectangle для систем
- **Связи**: actor -> system: "action", system -> system: "action"
- **Time flow**: сверху вниз (порядок сообщений)
- **Anti-pattern**: participant, activate/deactivate, note (не D2)

### ER — Entity Relationship
- **Direction**: right
- **Shapes**: sql_table для таблиц, поля внутри с типами
- **Маркеры**: PK, FK, INDEX в описании полей
- **Связи**: table1 -> table2: "1:N" / "M:N" / "1:1"

### API Map — API Endpoint Tree
- **Direction**: down
- **Shapes**: class для групп эндпоинтов
- **Структура**: Resource → { GET, POST, PUT, DELETE } /path
- **Naming**: HTTP метод + путь + краткое описание

## Workflow

### Phase 1: Plan
1. Определить тип диаграммы (C1..C7)
2. Выбрать shapes из таблицы выше
3. Выбрать layout strategy
4. Определить boundary-рамки
5. Наметить связи между узлами

### Phase 2: Generate
1. Написать D2-код с соблюдением правил синтаксиса
2. Использовать `references/examples/*.d2` как few-shot шаблоны
3. Все labels на русском, ID в snake_case

### Phase 3: Self-Check
1. Пройти чеклист из `references/quality.md` для данного типа
2. Проверить D2-синтаксис (нет PlantUML/Mermaid конструкций)
3. Убедиться что граф связный и без циклов

### Phase 4: Refine
1. Если self-check выявил проблемы — исправить
2. Учесть фидбек пользователя (через RegenerateModal)
3. Улучшить читаемость: spacing, alignment, группировка

## References

- `references/shapes.md` — полная таблица shapes с drawio/plantuml/D2 маппингом
- `references/layout.md` — детальные layout-правила для каждой схемы
- `references/quality.md` — чеклисты самопроверки
- `references/examples/` — few-shot примеры D2-кода для всех 7 типов
