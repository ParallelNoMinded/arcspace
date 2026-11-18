# ADR-061: ML Delivery Pipeline в проекте ArcSpace

## Status

Proposed (историческое решение P0; продолжение P1–P3 описано в ADR-062)

## Date

2026-11-09

## Author

ArcSpace team

## Context

DS-часть Opportunity оценивается без ML Delivery Pipeline: PRD из Сирин собран по
корпоративному шаблону, который не учитывает постановку DS-задач, поэтому DS-работы
получают оценку модели без опоры и нередко выпадают из итогов как работы без норматива.
Контекст DS есть в треде Opportunity в Rocket Chat. Проектирование и решения владельца
задачи: `docs/estimation-automation/` (документы 00–03).

## Decision

Модуль ML Delivery Pipeline внутри проекта ArcSpace, доступный всем developer. Документы
01–08 создаются по запросу пользователя из PRD и треда, подтверждаются DS (любой
пользователь, фиксируются email и время) и затем добавляют и обновляют DS-задачи по кнопке.
Кнопка «В Долю» не блокируется, вместо этого виден флаг «не проверено DS». Подтверждённые
документы публикуются в SalesWiki дочерними документами Opportunity.

Этап P0 (этот ADR фиксирует хранение, доступ и источники):
- состояние проекта — `saved_projects.result.mlDelivery` (флаг DS-части, ссылка и метаданные
  треда); ключ защищён от затирания PUT проекта (`serverOwnedResultKeys`);
- текст треда — таблица `ml_delivery_sources` (миграция `056`), не в `result`;
- Rocket Chat — только чтение серверным токеном (`ROCKETCHAT_BASE_URL`, `ROCKETCHAT_API_KEY`,
  `ROCKETCHAT_USER_ID`); тред: `chat.getMessage` и `chat.getThreadMessages` постранично;
- SalesWiki — клиент записи (`documents.create/update/delete`) расширяет существующий клиент Сирин;
- API: `GET/PUT /api/projects/{id}/ml-delivery`, `POST …/ml-delivery/thread/fetch`, доступ как у паспорта.

## Consequences

- Личный токен Rocket Chat на время тестирования; сервисный аккаунт позже.
- Эндпоинты, как и паспорт, не проверяют владельца проекта.
- Тред усекается на 5000 сообщений; разбиение длинных текстов для LLM реализовано в P1 (`internal/mldelivery/chunk.go`).
- Формат ответов Rocket Chat проверен по списку тредов и первой странице сообщений;
  `chat.getMessage` и пагинация длинного треда проверяются отдельно (docs/estimation-automation/03).

## Files Affected

- `backend/internal/api/rocketchat.go`, `outline_write.go`, `ml_delivery_flow.go` (+ тесты)
- `backend/internal/mldelivery/mldelivery.go`
- `backend/internal/api/project_router.go`, `project_handlers.go`, `backend/internal/db/pool.go`
- `frontend/src/features/mlDelivery/*`, `frontend/src/pages/DashboardPage.tsx`, `frontend/src/types.ts`
- `docs/manual/07-configuration.md`
