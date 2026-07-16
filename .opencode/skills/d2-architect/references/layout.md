# Layout Reference

Правила расположения элементов для каждого типа диаграмм.
Основаны на drawio grid-aligned layout, graphviz cluster/subgraph стратегиях,
AWS VPC/AZ топологиях и clean-architecture concentric layer model.

## Direction Convention

| Тип | Direction | Обоснование |
|-----|-----------|-------------|
| C1 | `right` | Акторы слева, система в центре, внешние системы справа |
| C2 | `right` | Sequential tiering: Client → Gateway → Engine → Data → Monitoring |
| C3 | `right` | Concentric layers: Presentation → Application → Domain → Infrastructure |
| Deploy | `down` | Иерархия: Region → AZ → VPC → K8s/VM → Pod |
| Sequence | `right` | Участники слева направо, сообщения сверху вниз |
| ER | `right` | Таблицы слева направо по логическим группам |
| API | `down` | Дерево эндпоинтов сверху вниз |

## Tiering & Nesting Rules

### C1 — Hub-and-Spoke
```
direction: right

actor1: "Актор" { shape: person }
actor2: "Актор" { shape: person }
ext_sys: "Внешняя система" { shape: cloud }

system: "Моя Система" { shape: rectangle }

actor1 -> system: "HTTPS"
actor2 -> system: "HTTPS"
system -> ext_sys: "REST API"
```
- **Запрещено**: связи между акторами или внешними системами напрямую
- **Только** hub-and-spoke через центральную систему

### C2 — Sequential Tiers
```
direction: right

Client: "Client Layer" {
  web: "Web App" { shape: rectangle }
  mobile: "Mobile App" { shape: rectangle }
}

Gateway: "Gateway Layer" {
  gw: "API Gateway" { shape: oval }
}

Engine: "Engine Layer" {
  core: "Core Service" { shape: rectangle }
}

DataLayer: "Data Layer" {
  pg: "PostgreSQL" { shape: cylinder }
}

Monitoring: "Monitoring Layer" {
  prom: "Prometheus" { shape: rectangle }
}

web -> gw: "HTTPS"
gw -> core: "gRPC"
core -> pg: "SQL"
core -> prom: "metrics"
```
- Строгая последовательность: Client → Gateway → Engine → Data → Monitoring
- Каждый слой — D2 контейнер с вложенными узлами
- Связи ТОЛЬКО между слоями (соседними или через слой)

### C3 — Concentric Layers (Clean Architecture)
```
direction: right

Presentation: "Presentation Layer" {
  controller: "Controller" { shape: rectangle }
  dto: "DTO" { shape: hexagon }
}

Application: "Application Layer" {
  use_case: "Use Case" { shape: rectangle }
  port_in: "Inbound Port" { shape: hexagon }
}

Domain: "Domain Layer" {
  entity: "Entity" { shape: rectangle }
  repo_iface: "Repository Interface" { shape: hexagon }
}

Infrastructure: "Infrastructure Layer" {
  repo_impl: "Repository Impl" { shape: rectangle }
  port_out: "Outbound Adapter" { shape: hexagon }
}

controller -> use_case: "calls"
use_case -> entity: "orchestrates"
use_case -> repo_iface: "uses (interface)"
repo_iface <- repo_impl: "implements"
```
- **Dependency Rule**: зависимости ТОЛЬКО внутрь
- Presentation → Application → Domain (Domain НЕ знает об Infrastructure)
- Hexagon shapes для портов/адаптеров
- Стрелки указывают НА интерфейс, а НЕ на реализацию

### Deploy — Hierarchical Topology
```
direction: down

region: "Region (eu-west-1)" {
  az1: "AZ-1a" {
    vpc: "VPC (10.0.0.0/16)" {
      k8s: "K8s Cluster" {
        node: "Worker Node" {
          pod: "Service Pod" { shape: rectangle }
        }
      }
      pg: "PostgreSQL RDS" { shape: cylinder }
    }
  }
}
```
- Nested boundaries: Region → AZ → VPC → K8s/VM → Node
- cylinder для managed БД, oval для балансировщиков
- Подписи: CIDR для VPC, instance type для нод

### Sequence — Time-based Flow
```
direction: right

user: "Пользователь" { shape: person }
frontend: "Frontend" { shape: rectangle }
api: "API Service" { shape: rectangle }
db: "Database" { shape: cylinder }

user -> frontend: "Login Request"
frontend -> api: "POST /auth/login"
api -> db: "SELECT user"
db -> api: "user data"
api -> frontend: "JWT Token"
frontend -> user: "Dashboard"
```
- Участники слева направо, сообщения сверху вниз
- Время течёт вниз по списку сообщений
- Стрелки запросов →, ответов ← или -->

### ER — Entity Clusters
```
direction: right

user: "user" {
  shape: sql_table
  id: INTEGER PK
  email: VARCHAR(255) UNIQUE
  created_at: TIMESTAMP
}

order: "order" {
  shape: sql_table
  id: INTEGER PK
  user_id: INTEGER FK
  total: DECIMAL(10,2)
  status: VARCHAR(50)
}

user -> order: "1:N"
```
- Группировать связанные таблицы рядом
- PK/FK/INDEX/UQ маркеры в описании полей
- Связи с указанием кардинальности

### API Map — Resource Tree
```
direction: down

users: "Users" {
  shape: class
  list: "GET /api/users — список пользователей"
  create: "POST /api/users — создать пользователя"
  detail: "GET /api/users/:id — детали пользователя"
  update: "PUT /api/users/:id — обновить пользователя"
  delete: "DELETE /api/users/:id — удалить пользователя"
}

orders: "Orders" {
  shape: class
  list: "GET /api/orders — список заказов"
  create: "POST /api/orders — создать заказ"
}
```
- Resource groups как `class` shape
- Методы внутри с полным путём и описанием
- depth-first: подресурсы как отдельные class или вложенные

## Boundary Nesting Rules

### K8s Cluster
```
k8s: "Kubernetes Cluster" {
  shape: container
  style: { stroke: "#3b82f6", fill: "#1e3a5f" }
  
  Observability: "Observability Stack" {
    shape: container
    style: { stroke: "#22c55e", fill: "#14532d" }
    
    prom: "Prometheus" { shape: rectangle }
    grafana: "Grafana" { shape: rectangle }
  }
  
  core: "Core Service" { shape: rectangle }
  pg: "PostgreSQL" { shape: cylinder }
}
```
- k8s: синяя рамка (#3b82f6)
- observability: зелёная рамка (#22c55e)
- vm: оранжевая рамка (#f97316)
- vpc: фиолетовая рамка (#a855f7)

### Edge Routing
- **Corridor routing**: группировать однотипные соединения
- **Hub strategy**: при N > 3 связей добавить промежуточный узел
- **Labels**: всегда указывать протокол и опционально порт
