# ADR-024: Две роли вместо четырёх — developer + admin

**Status:** Accepted
**Date:** 2026-09-22
**Author:** ArcSpace Team

## Context

В системе было 4 роли (`viewer < architect < catalog_editor < admin`), при этом
`DefaultRole = architect`, поэтому каждый новый пользователь фактически становился
«архитектором», а разница между «гостем» (viewer) и «архитектором» никому не была
понятна. Продуктово нужны ровно 2 роли: `admin` (один человек, задаётся через
`ADMIN_EMAILS`) и `developer` (все остальные). Админ видит те же страницы, что и
разработчик, плюс доп. функционал на тех же страницах (карточки провайдеров,
admin-vault, share-тумблеры).

Смежная проблема: создание кастомного провайдера через `POST /api/fcc/providers`
писало ключ как **глобальный shared** (`owner=""` + `Share`) для любого вызывающего,
то есть ключ разработчика утекал всей команде. Проверка живости ключа с фронта
была невозможна — `GET /api/ai/status` отдаёт только статичные статусы роутера.

## Decision

1. **Роли.** Остаются `developer` (уровень 0) и `admin` (уровень 3);
   `viewer`/`architect`/`catalog_editor` удалены из `auth.go`, `routes.go`,
   `auth_test.go` и всех фронтенд-гейтов (`Header`, `DashboardPage`,
   `AgentPage`, `ProviderSelectPage`). `DefaultRole = developer`.
2. **Миграция `029_roles_two`** (инлайн в `pool.go`, трекается в `_migrations`):
   `UPDATE app_users SET role='developer' WHERE role IN
   ('viewer','architect','catalog_editor')`, затем сужение CHECK и DEFAULT до
   `('developer','admin')`. DDL для чистых установок (`appUsersSQL`) обновлён
   синхронно.
3. **Personal-only ключи разработчика.** `POST`/`PATCH /api/fcc/providers`:
   админ пишет ключ глобально + `Share`, разработчик — только в свой personal
   vault (`owner=email`), без `Share`.
4. **ProviderSelectPage для разработчика.** Встроенные карточки провайдеров —
   только `isAdmin`; разработчик видит «Добавить своего провайдера», «Мои ключи»
   (свои записи + удаление + click-to-select, включая кастомные провайдеры) и
   список общих моделей. `handleProceed` больше не шлёт пустой PATCH
   (`enabled:true`) — убран сайд-эффект глобального включения провайдера.
   Удалены 3 лишних текста (подзаголовок, абзац про личный ключ, футер `PRD:`).
5. **Живая проверка ключа.** Новый `POST /api/fcc/providers/{name}/test`
   (доступ developer+): минимальный completion-запрос (`MaxTokens=1`,
   таймаут 90с), ключ — сначала personal vault вызывающего
   (`HydrateUser` + `CloneWithUserKeys`), иначе глобальный; ответ всегда 200 +
   `{ok, model?, latencyMs?, error?}`. На карточке провайдера — кнопка
   «Проверить» с результатом.

## Consequences

- Все существующие не-админы становятся `developer` (расширение прав бывших
  viewer — осознанно, других ролей больше нет).
- `ParseRole` отвергает старые значения; `gate`/`gateRW` работают на двух уровнях.
- Сметные роли (`domain/roles.ts`, WBS, friction) и `architectName` (имя автора
  проекта) — другой домен, не затронуты.
- Ключ разработчика никогда не покидает его personal vault без явного Share
  админа.

## Files Affected

- `backend/internal/auth/auth.go`, `backend/internal/auth/auth_test.go`
- `backend/cmd/server/routes.go`
- `backend/internal/db/pool.go` (миграция `029_roles_two`, `appUsersSQL`)
- `backend/internal/api/handlers_fcc.go` (personal-only POST/PATCH, `ProviderTestHandler`)
- `backend/internal/api/handlers_vault.go` (комментарии)
- `frontend/src/services/api.ts` (`testProvider`, `ProviderTestResult`)
- `frontend/src/pages/ProviderSelectPage.tsx`
- `frontend/src/pages/DashboardPage.tsx`, `frontend/src/pages/AgentPage.tsx`,
  `frontend/src/components/Header.tsx`
