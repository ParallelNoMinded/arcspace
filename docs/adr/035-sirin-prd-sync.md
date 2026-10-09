# ADR-035: PRD из Сирин (SalesWiki) на стартовом экране

**Статус:** Accepted · **Дата:** 2026-10-09

## Context

По процессу пресейла v2 PRD готовится в Сирин — SalesWiki (Outline,
https://saleswiki.raftds.com) — и это единственный источник правды по скоупу:
дальнейшие шаги ссылаются на конкретную версию PRD. В ArcSpace PRD загружался
только файлом или вставкой текста.

## Decision

1. **Кнопка «Из Сирин»** на стартовом экране рядом с «Выбрать .md файл» открывает
   список синхронизированных PRD: поиск по названию, дата изменения, ревизия, ссылка
   в SalesWiki. Выбор подставляет текст в поле PRD, а название проекта (без префикса
   «PRD:») — в название, если оно пустое. Анализ не запускается: дальше обычный путь.
2. **Синхронизация по кнопке «Обновить»** (`POST /api/sirin/sync`): `documents.list`
   Outline по убыванию `updatedAt` до даты отсечки `SIRIN_SYNC_SINCE` (по умолчанию
   **2026-09-06**; более старые документы не трогаются). Берутся PRD по названию
   (`SIRIN_TITLE_FILTER`, по умолчанию `\bPRD\b`), опубликованные, не в архиве, не шаблоны.
   Новые добавляются, изменённые обновляются до новой ревизии, остальные не меняются.
   Одна синхронизация за раз (advisory-блокировка).
3. **Хранение** — таблица `sirin_documents` (миграция 034): текст, заголовок, ссылка,
   номер и id ревизии, дата изменения в SalesWiki, время синхронизации.
4. **Фиксация версии**: выбранный PRD уходит в анализ с `prdSource`
   `{system: "sirin", documentId, title, url, revision, revisionId, docUpdatedAt}`, и
   проект хранит, по какой ревизии он сделан. На вкладке «PRD» — «Сирин · ревизия N»
   со ссылкой на документ.
5. **Настройки** (в `.env`): `SALESWIKI_API_TOKEN` (API-ключ Outline), `SALESWIKI_URL`
   (по умолчанию https://saleswiki.raftds.com), `SIRIN_SYNC_SINCE`, `SIRIN_TITLE_FILTER`.
   Без токена список показывает «Сирин не подключён».

## Consequences

- PRD выбирается из Сирин в один клик, версия PRD у проекта известна.
- Проект не обновляется сам при новой ревизии в Сирин: чтобы работать по новой
  версии, PRD выбирают заново и анализируют.
- Обновление вручную, по кнопке; вебхуков Outline нет.

## Files Affected

- `backend/internal/api/sirin.go` (+ тест), `types.go` (`PrdSource`), `handlers_jobs.go`,
  `job_processors.go`, `internal/db/pool.go`, `cmd/server/routes.go`
- `frontend/src/components/{SirinPicker,Landing,PrdView}.tsx` (+ тест `SirinPicker.test.tsx`),
  `services/{sirinApi,api}.ts`, `domain/prd.ts`, `pages/LandingPage.tsx`, `App.tsx`
