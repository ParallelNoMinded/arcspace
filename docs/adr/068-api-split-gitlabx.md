# ADR-068: Разделение `internal/api` — предметные пакеты

**Статус:** Принят
**Дата:** 30.12.2026
**Решение:** Архитектурная группа (MAI Code)

## Контекст

`backend/internal/api` — самый большой пакет бэкенда: 184 файла, ~44 % покрытия
тестами. В нём смешаны HTTP-адаптеры, доменная логика (WBS, оценка, калибровка,
Hermes), интеграции с внешними системами (GitLab, SalesWiki/Сирин) и работа с БД.

GAP-анализ (раздел 4.1, Приложение К) фиксирует: пакет нужно разделить на
предметные пакеты, чтобы доменные функции тестировались напрямую, без `httptest`,
а HTTP-адаптеры оставались тонкими. План миграции — MR-0…MR-5, от самого
изолированного к связному.

Первый шаг плана (MR-1) — вынос интеграции с GitLab: это адаптер к внешнему API,
почти не зависящий от домена WBS/ML Delivery.

## Решение

### MR-1: `internal/gitlabx` — клиент GitLab REST API v4

Создан пакет `backend/internal/gitlabx` — клиент GitLab REST API v4:

- `Client` — HTTP-клиент с базовым URL и токеном;
- `Do` — запрос к `/api/v4{path}` с заголовком `PRIVATE-TOKEN`;
- `ResolveNamespace` — поиск неймспейса по имени (точное совпадение `full_path` или `path`);
- `CreateProject` — создание внутреннего проекта с веткой `main`;
- `CommitFiles` — коммит набора файлов в `main` (текст или base64 для бинарных);
- `HTTPError` — ошибка со статусом (создание разрешено только при точном 404);
- `NotFound` — проверка «это 404».

Пакет не импортирует `internal/api` и не знает о доменных типах: на вход —
строки и `File{Path, Content, Binary}`, на выход — `ProjectInfo{ID, WebURL}`.

`api/gitlab_export.go` остаётся HTTP-адаптером: разбирает запрос, читает проект
из БД, собирает файлы (README, ADR, отчёт, схемы) и вызывает `gitlabx`.

### MR-2: `internal/sirin` — интеграция с Сирин (SalesWiki/Outline)

Создан пакет `backend/internal/sirin`:

- `Config` + `ConfigFromEnv` — URL, токен, дата отсечки, фильтр названий;
- `Client` — Outline API: `Call`, `DocumentInfo`, `CreateChildDocument`,
  `UpdateDocument`, `MoveDocument`, `DeleteDocument`, `CollectionIDByName`,
  `RootDocByTitle`, `ChangedSince`, `LatestRevisionID`;
- `Sync`, `ListDocuments`, `UserSince`, `ParseSince`, `Select`, `Title`,
  `LockKey`, `MLWikiMarker`.

`api/sirin.go` стал тонким HTTP-адаптером; `api/outline_write.go` — алиасы типов.

### MR-3: `internal/hermes` — агент Hermes

Создан пакет `backend/internal/hermes`:

- `Config` + `ConfigFromEnv`, `WBSReadOnlyFromEnv`, `JobMaxDuration`;
- `Client` — Runs API: `StartRun`, `GetRun`, `StopRun`;
- `PromptCacheApplies`, `RequestModel`, `WithPromptCache`, `WithModel`, `KeyHint`;
- `WBSPrompt`, `WBSSkill`.

HTTP-прокси, рантайм пользователя и задачи очереди остались в `api` (зависят от БД).

### MR-4: `internal/wbsapi` — доменные типы и функции WBS

Создан пакет `backend/internal/wbsapi`:

- `types.go` — `Phase`, `Epic`, `Risk`, `Story`, `Task`, `EstimateItem`,
  `EstimateDetails` (в `api` — алиасы типов);
- `roles.go` — справочник ролей и эвристика (`CanonicalRoleNames`,
  `NormalizeTaskRole`, `GuessTaskRole`, `EnsureTaskRoles`, `TaskEstimatorRoleID`);
- `normalize.go` — снятие обёрток ответа модели и приведение типов полей
  (`CleanAIJSON`, `CoerceWBSJSON`, `FlexString`, `FlexTextJoin`, `FlexFloat`, `FlexInt`);
- `scope.go` — точечная перегенерация (`TaskScope`, `StoryIDs`, `ReplaceScopedTasks`);
- `tracks.go` — треки задач (`NormalizeTrack`, `TaskTrack`, `ReplaceTrackTasks`,
  `AppendGenerated`, `IsProtectedTask`, `DropRisksOfTasks`, `WithoutAITasksJSON`).

В `api` остались обёртки для совместимости вызовов; 65 файлов используют алиасы типов.

## Альтернативы

### Альтернатива 1: оставить всё в `internal/api`
**Плюсы:** ничего не меняется, нулевой риск.
**Минусы:** пакет растёт, доменную логику нельзя тестировать без HTTP.
**Причина отказа:** противоречит цели B1 и плану Приложения К.

### Альтернатива 2: вынести сразу весь `gitlab_export.go` (включая сборку файлов)
**Плюсы:** `api` уменьшается на 800 строк.
**Минусы:** сборка файлов зависит от `AnalysisResponse` (большой доменный тип с
30+ полями), `WBSTask`, `C4Diagram`, `plantuml`. Перенос потянул бы за собой
половину `api/types.go` и создал бы цикл импортов.
**Причина отказа:** на этом шаге выносим только то, что не зависит от домена.
Сборка файлов переедет позже, вместе с `wbsapi` (MR-4), когда доменные типы
будут в отдельных пакетах.

### Альтернатива 3: вынести GitLab-клиент в `internal/integrations/gitlab`
**Плюсы:** общая папка для всех внешних интеграций.
**Минусы:** в проекте уже есть плоские пакеты (`plantuml`, `vault`, `mcp`), а не
вложенные группы; плодить новую конвенцию ради одного пакета рано.
**Причина отказа:** плоское имя `gitlabx` соответствует плану Приложения К и
существующему стилю.

## Последствия

### Положительные
- GitLab-клиент тестируется без БД и без `httptest`-обвязки `api`.
- `api/gitlab_export.go` стал тоньше: клиентская часть ушла, осталась сборка файлов.
- Начало разделения `internal/api` по плану Приложения К.

### Отрицательные
- `api` пока уменьшился незначительно (клиентская часть — ~160 строк из 804).
- Часть функций (`gitlabDo` и др.) стала методами `gitlabx.Client` — вызовы в
  `gitlab_export.go` пришлось поправить.

### Нейтральные
- Покрытие `gitlabx` — новые тесты на клиент (без сети, через `httptest.Server`).
- Golden-тесты и smoke-тесты `api` не менялись и остались зелёными.

## Ссылки
- GAP-анализ: `docs/GAP-ANALYSIS.md`, раздел 4.1, Приложение К (MR-1)
- Бэклог: `docs/BACKLOG-DETAILED.md`, задача B1
- Реализация: `backend/internal/gitlabx/`, `backend/internal/api/gitlab_export.go`
