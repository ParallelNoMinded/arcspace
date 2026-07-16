# Quality Self-Check Reference

Self-check чеклисты для каждого типа диаграмм.
Основаны на drawio-skill (self-check + auto-fix, до 5 раундов),
plantuml-skill (validation rules) и D2 syntax conventions.

## Общий чеклист (для всех типов)

- [ ] Нет PlantUML конструкций: `rectangle "X" as id`, `actor "X" as id`, `cloud "X" as id`
- [ ] Нет Mermaid конструкций: `subgraph`, `end`, `graph TD/LR/RL`, `participant`, `note`
- [ ] Все ID в snake_case (без пробелов, дефисов, спецсимволов)
- [ ] Все labels в двойных кавычках
- [ ] Все связи имеют label (протокол/порт/описание)
- [ ] Нет изолированных узлов (каждый узел имеет хотя бы одну связь)
- [ ] Нет циклов в графе (проверить визуально)
- [ ] direction соответствует типу диаграммы
- [ ] Вложенность не превышает 3 уровня

## C1 — System Context

- [ ] Ровно одна центральная система
- [ ] Акторы только с `person` shape
- [ ] Внешние системы только с `cloud` shape
- [ ] Центральная система с `rectangle` shape
- [ ] Все связи hub-and-spoke (акторы/системы → центральная система)
- [ ] НЕТ связей между акторами
- [ ] НЕТ связей между внешними системами
- [ ] НЕТ связей актор → внешняя система
- [ ] labels связей указывают протокол (HTTPS, gRPC, REST, WebSocket)
- [ ] Всего 2-10 узлов

## C2 — Containers

- [ ] Строгая последовательность: Client → Gateway → Engine → Data → Monitoring
- [ ] Каждый слой — D2 контейнер `name: "Label" { ... }`
- [ ] Client Layer: person/rectangle shapes
- [ ] Gateway Layer: oval для API Gateway
- [ ] Engine Layer: rectangle для сервисов
- [ ] Data Layer: cylinder для БД, queue для брокеров
- [ ] Monitoring Layer: rectangle для инструментов
- [ ] Есть связи между ВСЕМИ соседними слоями
- [ ] Есть связи Engine → Monitoring, Gateway → Monitoring (cross-layer)
- [ ] У каждого узла есть `technology: "XXX-XX-XX"` (норматив)
- [ ] Deployment-рамки не нарушают последовательность слоёв
- [ ] Все связи имеют протокол и опционально порт

## C3 — Components

- [ ] Строгая последовательность: Presentation → Application → Domain → Infrastructure
- [ ] Dependency Rule соблюдён: стрелки ТОЛЬКО внутрь
- [ ] Domain слой НЕ зависит от Infrastructure
- [ ] Infrastructure реализует порты из Domain
- [ ] Порты/адаптеры с `hexagon` shape
- [ ] Интерфейсы с `class` shape или `hexagon`
- [ ] Bounded context границы не пересекают слои
- [ ] Нет зависимостей от фреймворков в Domain слое

## Deploy — Deployment

- [ ] Иерархия Region → AZ → VPC/VPC → K8s/VM → Pod/Service
- [ ] Вложенность не более 5 уровней
- [ ] K8s cluster с синей рамкой
- [ ] VM с оранжевой рамкой
- [ ] Observability с зелёной рамкой
- [ ] Все узлы имеют адреса/CIDR (опционально)
- [ ] Связи показывают network flow
- [ ] direction: down

## Sequence — Sequence Diagram

- [ ] Акторы с `person` shape
- [ ] Сервисы с `rectangle` shape
- [ ] БД с `cylinder` shape
- [ ] Все сообщения идут сверху вниз (time flow)
- [ ] Каждое сообщение имеет label (действие)
- [ ] Ответы помечены как `response` или `<--`
- [ ] НЕТ participant, activate/deactivate, note (не D2)
- [ ] НЕТ вложенности (sequence плоский)

## ER — Entity Relationship

- [ ] Все таблицы с `sql_table` shape
- [ ] PK отмечен в каждой таблице
- [ ] FK отмечен с ссылкой на таблицу
- [ ] Указаны типы полей (INTEGER, VARCHAR, TIMESTAMP, DECIMAL)
- [ ] Связи с кардинальностью (1:N, M:N, 1:1)
- [ ] Нет таблиц без связей
- [ ] НЕ используется `entity`, `table`, `relationship` (PlantUML ER)
- [ ] НЕ используется `subgraph` для группировки

## API Map — API Endpoints

- [ ] Resource группы с `class` shape
- [ ] Методы: GET, POST, PUT, DELETE, PATCH
- [ ] Каждый метод имеет полный путь `/api/resource/{param}`
- [ ] Каждый метод имеет краткое описание
- [ ] direction: down
- [ ] Вложенность подресурсов (depth-first)
- [ ] НЕТ rectangle/oval/cylinder shapes (только class)

## Iterative Refinement (drawio-skill inspired)

### Round 1: Structural
1. Проверить чеклист для данного типа
2. Исправить все нарушения
3. Убедиться что граф связный

### Round 2: Visual
1. Проверить alignment узлов
2. Проверить читаемость labels
3. Добавить grouping если не хватает

### Round 3: Semantic (опционально)
1. Уточнить labels связей
2. Добавить technology/normative теги
3. Проверить соответствие требованиям

## Anti-Patterns

| Anti-pattern | Где встречается | Как исправить |
|-------------|----------------|---------------|
| Циклы в графе | C2, C3 | Убрать обратные связи или добавить hub |
| Все узлы одного цвета | Любая | Добавить classification по слоям/ролям |
| Слишком глубокое вложение | Deploy > 5 ур. | Вынести подсистемы в отдельные диаграммы |
| Стрелки наружу в C3 | C3 | Dependency Rule: Domain не зависит от Infrastructure |
| person shape для сервисов | C2 | Использовать rectangle для сервисов |
| cylinder для всего | C2 | oval для gateway, rectangle для сервисов |
| Нет labels на связях | Любая | Добавить протокол/порт/описание |
