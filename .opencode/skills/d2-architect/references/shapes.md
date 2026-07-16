# Shape Mapping Reference

Маппинг shapes между drawio presets, plantuml element types и D2 shapes.
Основан на drawio-skill (6 presets) и plantuml-skill (10+ UML types).

## Универсальная таблица

| Элемент | drawio shape | plantuml | D2 shape | Комментарий |
|---------|-------------|----------|----------|-------------|
| User / Actor | `mxgraph.actor` | `actor` | `person` | Люди и роли |
| External System | `cloud` | `component` | `cloud` | Внешние системы |
| System Border | `rectangle` | `rectangle` | `rectangle` | В C2 — граница системы |
| Service | `rectangle` | `component` | `rectangle` | Основной сервис |
| API Gateway | `gateway` | `boundary` | `oval` | Шлюз, прокси |
| Load Balancer | `hexagon` | `node` | `hexagon` | Балансировщик |
| Database | `cylinder` | `database` | `cylinder` | SQL, NoSQL |
| Cache | `cylinder` (выделить) | `node` | `cylinder` | Redis, Memcached |
| Queue | `queue` | `queue` | `queue` | Kafka, RabbitMQ, SQS |
| Stream | `pipe` | `queue` | `queue` | Event stream, Kinesis |
| Document Store | `document` | `database` | `document` | MongoDB, Couchbase |
| Table (ER) | `table` | `entity (erd)` | `sql_table` | Реляционная таблица |
| Class/Group | `container` | `package` | `class` | Группировка эндпоинтов |
| Boundary | `container` | `rectangle` | `container { }` | Deployment-рамка |
| Person | `actor` | `actor` | `person` | Актёр системы |
| Bot | `robot` | `actor` | `person` | Автоматизированный актор |
| Mobile | `phone` | `node` | `rectangle` | Мобильное приложение |
| Web App | `browser` | `node` | `rectangle` | Веб-приложение |
| CLI | `terminal` | `node` | `rectangle` | Консольный клиент |

## Shape usage per diagram type

### C1 — System Context
- `person` — люди, роли пользователей
- `cloud` — внешние системы (SaaS, legacy, партнёры)
- `rectangle` — проектируемая система

### C2 — Containers
- `person` — акторы (если показаны)
- `cloud` — внешние интеграции
- `oval` — API Gateway, Auth Proxy
- `rectangle` — сервисы, приложения, worker'ы
- `cylinder` — БД, кэши, хранилища
- `queue` — брокеры сообщений
- `hexagon` — load balancer, reverse proxy

### C3 — Components
- `rectangle` — контроллеры, сервисы, репозитории, middleware
- `hexagon` — порты (inbound/outbound), адаптеры
- `class` — интерфейсы, абстракции

### Deploy — Deployment
- `rectangle` — сервисы, поды
- `cylinder` — БД, volumes
- `oval` — балансировщики
- `class` — группы подов, ASG

### Sequence — Sequence
- `person` — акторы
- `rectangle` — системы, сервисы
- `cloud` — внешние участники

### ER — Entity Relationship
- `sql_table` — все таблицы (с полями внутри)
- Поля: `id INTEGER PK`, `name TEXT`, `created_at TIMESTAMP` и т.д.
- Связи: `user -> order: "1:N"`

### API Map — API Endpoints
- `class` — группы эндпоинтов (Resources, Controllers)
- Методы внутри: `GET /users`, `POST /users/create`, `DELETE /users/:id`

## Запрещённые конструкции

| Конструкция | Источник | D2-альтернатива |
|------------|----------|----------------|
| `rectangle "X" as id` | PlantUML | `id: "X" { shape: rectangle }` |
| `person "X" as id` | PlantUML | `id: "X" { shape: person }` |
| `cloud "X" as id` | PlantUML | `id: "X" { shape: cloud }` |
| `subgraph ... end` | Mermaid | `name: "Label" { ... }` |
| `graph TD/LR/RL` | Mermaid | `direction: right/down` |
| `participant X` | PlantUML | Прямое указание: `actor -> system` |
| `activate/deactivate` | PlantUML | Использовать sequence diagram D2 |
| `note` | PlantUML | Комментарий в D2: `// текст` |
| `entity, table, relationship` | PlantUML ER | `sql_table shape` |
