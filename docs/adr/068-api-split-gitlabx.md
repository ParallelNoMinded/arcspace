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

### MR-5: `internal/rocketchat` — клиент Rocket Chat

Создан пакет `backend/internal/rocketchat`:

- `Config` + `ConfigFromEnv` — `ROCKETCHAT_BASE_URL`, `ROCKETCHAT_API_KEY`, `ROCKETCHAT_USER_ID`;
- `Client` + `NewClient` — HTTP-клиент с таймаутом 30 с;
- `ParseThreadRef` — id треда из ссылки на сообщение (`?msg=<id>`) или самого id;
- `Thread` — загрузка треда целиком: голова (`chat.getMessage`) и ответы (`chat.getThreadMessages`, постранично до 5000, сортировка по времени);
- `Thread.Text()` — тред одним текстом с `[id]` для ссылок на цитаты.

В `api` — алиасы `RocketChatConfig`, `rcThread` и обёртки; тестовые хелперы `fakeRocketChat` и `rcTestTmid` остались в `api` (их используют тесты ML Delivery).

### MR-6: `internal/prompts` — промпты C4

Создан пакет `backend/internal/prompts`:

- `PromptType` и 10 констант (`PTC1Context`…`PTOther`) — перенесены из `prompt_types.go`;
- `C4PlantUMLGuide` — справочник PlantUML C4-синтаксиса;
- `C4PromptForType`, `C4BestPractices`, `C4FewShot`, `BuildBestPracticesBlock`, `C4GeneralRules`;
- `C1Instructions`…`ApiInstructions`, `C1Example`…`ApiMapExample`;
- `ParsePlantUMLErrorLine`, `ErrorContextLines`, `TruncateCode`, `BuildRepairPrompt`, `BuildRepairSpecPrompt`, `PumlEntityNames`, `EntityLossRatio`;
- `RegistryHeader`, `BaseJSONInstruction` — перенесены из `arch_context.go` и `prompt_types.go`.

### MR-7: `internal/estguide` — руководство по оценке

Создан пакет `backend/internal/estguide`:

- `GuideRule`, `EstimationGuide`, `GuideVersion`, `GuideProposalArg`, `CalibrationProposal`;
- `SeedGuide`, `NewID`, `Rule`, `NormConfidence`, `ValidSection`, `ValidateProposals`, `ApplyProposal`, `PluralProjects`, `RenderGuideMarkdown`, `ErrRuleGone`.

В `api` осталась только работа с БД (хранение версий, транзакции, HTTP-хендлеры). Поле `GuideVersion.guide` стало экспортированным `Guide`.

### MR-8: `internal/dolya` — генерация WBS по образцу Доли

Создан пакет `backend/internal/dolya`:

- `SystemPrompt` (SYSTEM_PROMPT из Доли дословно), `MaxChars` (60 000), `UserPrompt`;
- `FlexText`, `Story`, `Epic`, `Phase`, `Scope`;
- `ParseScope` (без массива `phases` — ошибка, `mode != extracted` → `generated`);
- `FlattenScope` — раскладка вложенной структуры в плоскую WBS (`PHASE-001`, `EPIC-001`, `US-001`, `orderIndex` по индексу внутри родителя).

### MR-9: `internal/tokens` — подсчёт токенов

Создан пакет `backend/internal/tokens`: константы `MaxContextTokens`, `MaxResponseTokens`, `MinResponseTokens`, `MaxAPIMapTokens`; `CountTokens` (tiktoken `cl100k_base`, fallback `len(strings.Fields) + len/4`); `TokenPlan`, `PlanTokens` (чанкинг 2–4 части, если промпт съел контекст).

### MR-10: `internal/pumlprep` — подготовка PlantUML к рендеру

Создан пакет `backend/internal/pumlprep`: `Prepare(code)` — обёртка в `@startuml`/`@enduml`, `skinparam linetype ortho`, снятие `LAYOUT_TOP_DOWN()` для sequence, hidden-связи и нормализация направлений `Rel` для Deploy, сокращение подписей (`port 6379` → `:6379`).

### MR-11: `internal/monitoring` — проверка компонентов наблюдаемости

Создан пакет `backend/internal/monitoring`: `ComponentStatus`, `StateOK`/`StateNotConfigured`/`StateUnreachable`, `URLComponent` (с поддержкой `_INTERNAL_URL`), `CheckObservability` (Grafana, Tempo, Phoenix, OTLP-коллектор, встроенный мониторинг), `probeHTTP`, `probeTCP`.

### MR-12: `internal/aijson` — устойчивый разбор JSON моделей

Создан пакет `backend/internal/aijson`: `ParseArrayResponse[T]`, `ParseArrayRaw[T]`, `LooseParseArray[T]`, `TryBareArray[T]`, `ExtractRawArray`, `GetKeys`, `Truncate`.

### MR-13: `internal/pumltext` — чистка и разбор текста PlantUML

Создан пакет `backend/internal/pumltext`: `LooksLikeOpenAPIYAML`, `CleanPumlCode`, `StripPumlWrapping`, `EnsurePumlWrapping`, `C4Fields`, `ParseC4Lenient`, `ExtractJSONStringLenient`.

### MR-14: `archmodel/consensus.go` — консенсус прогонов модели

В `internal/archmodel` добавлен `ConsensusModel(models []*Model) (*Model, []string)` — модель большинства из K прогонов LLM (кворум `len/2+1`), нестабильные элементы в `unstable`; `clusterize`, `labelOfCluster`. В `api` осталась настройка числа прогонов (`WithModelConsensus`, `modelConsensusRuns`).

### MR-15: `internal/aijson/flex.go` — адаптеры полей ответа модели

В `internal/aijson` добавлены `Text`, `Number`, `StringList`, `EstimateItem`, `NormalizeConfidence` — модель присылает строку, число или массив вместо ожидаемого типа. В `api` — алиасы `aiText`, `aiNumber`, `aiStringList`, `aiEstimateItem` и обёртка `normalizeConfidence`.

### MR-16: `internal/wbsapi/estimates.go` — расчёт оценок по нормативам

В `internal/wbsapi` добавлены:

- `NormIndex` + `NewNormIndex`, `Titles` — каталог нормативов по id;
- `RoundHours`, `SnapNormScale` — округление часов и подбор коэффициента (ближайший из коэффициентов норматива, иначе диапазон [0.25, 4] с шагом 0.05);
- `ApplyNormEstimates` — две оценки задачи (полная и AI-разработка), статус риска, обоснование; идемпотентна;
- `FormatScale`, `CountableTask`, `FitBreakdown` — форматирование коэффициента, учёт задачи в итогах, приведение декомпозиции к итоговым часам;
- константы `NormRiskPending`, `NormRiskConfirmed`, `VibecodingCoefficient` (0.125).

В `api` — алиасы `normIndex` и обёртки; `fitBreakdown` переехал из `wbs_estimate_details.go` в `wbs_estimates.go` как обёртка.

### MR-17: `internal/c4puml/facts.go` — разобранные артефакты и чистые функции над элементами

В `internal/c4puml` добавлены:

- `Facts` — разобранные артефакты проекта (C1, C2, C3, Deploy, Sequence, ERD, OpenAPI) и `PresentCount`;
- `ElemsOfKind` — элементы указанных видов;
- `ElemMatch` — один и тот же элемент по каноническому id или label;
- `ElemName` — имя элемента для сообщений («id «label»»);
- `CoverElems` — покрытие элементов src в dst с отсортированными пропусками;
- `SortedKeys` — отсортированные ключи множества.

В `api` — алиас `archFacts` и обёртки; `extractArchFacts` остался в `api` (зависит от `CheckInput`). Удалены неиспользуемые алиасы `seqDiagram`, `erDiagram`, `apiSpec` и обёртка `elemMatch`.

### MR-18: `internal/textsim` — сопоставление названий по основам слов

Создан пакет `backend/internal/textsim`:

- `Stems` — основы слов (4 буквы, нижний регистр, без стоп-слов, «ё» → «е»);
- `Similarity` — коэффициент Жаккара основ слов;
- `Containment` — доля основ a, найденных в b (0..1).

В `api` — обёртки `calibStems`, `similarity` (в `calibration_compare.go`) и `containment` (в `quality_metric.go`). Пакет используется метрикой качества, дрейфом, калибровкой и подбором нормативов.

### MR-19: `internal/c4puml/registry.go` — реестр архитектуры для промптов

В `internal/c4puml` добавлены:

- `DiagramOrder` — порядок генерации схем (c1 → c2 → c3 → deploy → er → api → sequence);
- `OrderDiagramTypes` — сортировка типов в этом порядке (неизвестные — в конце);
- `RegistryLine`, `RegistrySection` — строка и раздел реестра («- id «label» [tech]»);
- `UniqElems` — уникальные элементы по каноническому id;
- `C3TargetContainer` — контейнер C2 для C3: сервис (не БД и не очередь) с наибольшим числом связей, при равенстве — первый по id;
- `Neighbours` — соседи элемента по связям Rel (без boundary).

В `api` — обёртки `orderDiagramTypes`, `registryLine`, `registrySection`, `c3TargetContainer`, `neighbours` (в `arch_context.go`) и `uniqElems` (в `drift.go`).

### MR-20: `internal/textsim/match.go` — жадное сопоставление элементов

В `internal/textsim` добавлены:

- `Item` — сопоставляемый элемент (ключ, название, родитель, id);
- `MatchItems` — детерминированное жадное сопоставление a↔b: по точному ключу, по каноническому названию, иначе по сходству основ слов; бонус за совпавшего родителя; `exactOnly` — только по ключу;
- `ItemName` — имя элемента для сообщений (label, иначе key);
- константы `ParentBonus` (0.1), `SimExactKey` (2.0), `SimExactLabel` (1.5).

В `api` — алиас `driftItem` и обёртки `matchItems`, `itemName` (в `drift.go`).

### MR-21: `internal/graphstat` — связность графа архитектуры

Создан пакет `backend/internal/graphstat`:

- `UnionFind` + `Find`, `Add`, `Union`, `Keys` — система непересекающихся множеств с детерминированным корнем (лексикографически меньший);
- `Node` — узел графа (id, label);
- `Stats` — доля наибольшей компоненты связности, доля узлов без связей, число узлов и отсортированный список сирот; узлы одного элемента разных схем склеиваются по каноническому id/label.

В `api` — обёртка `graphStats` (в `quality_metric.go`); неиспользуемый алиас `unionFind` удалён по замечанию линтера.

### MR-22: `internal/consistency` — скоринг и разбор WBS-элементов

Создан пакет `backend/internal/consistency`:

- `Severity` + `SevBlocker`, `SevMajor`, `SevMinor`; `Finding`, `Report`;
- `Weights` — веса категорий (structure 30, api 25, data 20, stack 15, estimate 10);
- `Bucket` — security схлопывается в structure;
- `ScoreReport` — скор 0..100 и вердикт pass/fail (порог 85 без блокеров; штраф категории ограничен её весом);
- `SeverityRank`, `SortFindings` — стабильный порядок находок;
- `WBSItem`, `GetStr`, `GetFloat`, `ParseWBSItems` — разбор WBS-элементов из JSON (часы −1, если поля нет).

В `api` — алиасы типов и обёртки `ScoreReport`, `parseWBSItems`, `sortFindings`; `ConsistencyReport` остался в `api` (с полем `Quality`). Удалены 5 неиспользуемых обёрток по замечанию линтера.

### MR-23: `internal/prdreq` — разбор требований PRD

Создан пакет `backend/internal/prdreq`:

- `Stems` — основы слов требования без служебных слов;
- `ExtractRequirements` — атомарные требования PRD: пункты списков и предложения с модальными глаголами; пропуск разделов «Контекст», «Вне рамок», NFR и др.; дедупликация; без LLM;
- `KeyTerms` — ключевые термины PRD: латинские названия (без заголовков, шапок таблиц и id) и термины в кавычках; оба списка отсортированы.

В `api` — обёртки `reqStems`, `extractRequirements`, `prdKeyTerms` (в `quality_metric.go`).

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
- `api` уменьшился меньше, чем ожидалось: после MR-1…MR-23 файлов стало 114 (было 110), строк — 24 948 (было 28 607, −12.8 %). Файлов стало больше, потому что каждый вынос добавлял файл-обёртку с алиасами. Цель B1 «< 60 файлов» не достигнута.
- Часть функций (`gitlabDo` и др.) стала методами `gitlabx.Client` — вызовы в
  `gitlab_export.go` пришлось поправить.
- Неиспользуемые обёртки удаляются по замечанию линтера (`unused`): за сессию удалено 20 обёрток в `prompts_c4.go`, 5 в `handlers_analysis_helpers.go`, `urlComponent`, `compNameKey`, `extractJSONStringLenient`.

### Нейтральные
- Покрытие `gitlabx` — новые тесты на клиент (без сети, через `httptest.Server`).
- Golden-тесты и smoke-тесты `api` не менялись и остались зелёными.
- Общее покрытие бэкенда — 52.9 % (цель ≥ 50 % из A2 достигнута).
- Новые пакеты: `rocketchat` 93.3 %, `prompts` 95.9 %, `estguide` 95.4 %, `dolya` 97.8 %, `tokens` 84.2 %, `pumlprep` 98.7 %, `monitoring` 91.3 %, `aijson` 92.0 %, `pumltext` 95.1 %, `archmodel` 80.4 %, `wbsapi` 97.6 %, `c4puml` 88.2 %, `textsim` 95.9 %, `graphstat` 97.2 %, `consistency` 96.8 %, `prdreq` 98.2 %.

## Ссылки
- GAP-анализ: `docs/GAP-ANALYSIS.md`, раздел 4.1, Приложение К (MR-1)
- Бэклог: `docs/BACKLOG-DETAILED.md`, задача B1
- Реализация: `backend/internal/gitlabx/`, `backend/internal/api/gitlab_export.go`
- Пакеты MR-5…MR-23: `backend/internal/rocketchat/`, `prompts/`, `estguide/`, `dolya/`, `tokens/`, `pumlprep/`, `monitoring/`, `aijson/`, `pumltext/`, `archmodel/consensus.go`, `wbsapi/estimates.go`, `c4puml/facts.go`, `c4puml/registry.go`, `textsim/`, `graphstat/`, `consistency/`, `prdreq/`
