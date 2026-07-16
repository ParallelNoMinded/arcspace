# Changelog

## [0.6.0] — 2026-07-16

### Fixed
- Нормативы не привязывались к C4-схеме: AI генерирует D2 с инлайн-блоками (`web: "X" { technology: "Y" }`), а парсер `customParseD2` их не распознавал. Добавлен парсинг инлайн-блоков.
- Фронтенд игнорировал `matchedTasks` из бэкенда: `updateFromAnalysis` не сохранял их, `useDerivedData` не использовал. Проведены matchedTasks от анализа до компонента NormativePanel.
- `ReAnalyzeHandler` не вызывал `enrichWithMatchedTasks` — при ре-анализе нормативы не привязывались.
- `useNorms.ts` обрезал все поля кроме `id`/`title`/`category`/`difficultyLevel`/`baseHours`. Сохранены все поля (DOD/DOR, vibecodingHours и др.).
- `NormativeTask` интерфейс в `api.ts` был неполным — добавлены недостающие поля.
- `NormativePanel.tsx`: дублирован DoD-секция (копипаста, lines 194-206).

### Added
- ADR-012: привязка нормативов к C4-схеме — исправление парсера и проводка matchedTasks.
- ADR-013: BDD-верификация — замена мока на реальный AI-эндпоинт.
- Backend `POST /api/bdd/evaluate` — принимает normId, bdd, normTitle; вызывает AI для оценки корректности BDD-сценария; возвращает pass/logs.
- Frontend `useBDDSimulator` — реальный вызов API вместо мока; логи отображаются из ответа бэкенда.
- `bddScenario` — проведён через AnalyzeState → updateFromAnalysis → safe → handleRunBdd (fallback для norm.bdd).

### Changed
- `NormativePanel.tsx`: убран `[MOCK SIMULATOR]` → `[AI EVALUATED]`.

### Fixed
- BDD-сценарий из AI-анализа не доходил до UI — `updateFromAnalysis` не сохранял `bddScenario`. Добавлен в state и safe.
- `useNorms.ts` обрезал все поля кроме базовых — сохранены `dor`, `dod`, `dodItems`, `dorItems`, `vibecodingHours` и др.
- `NormativePanel.tsx`: удалён дубликат DoD-секции (copy-paste, lines 194-206).

### Changed
- **Light theme contrast**: заменены hardcoded `text-cyan-300`/`text-cyan-400`/`bg-cyan-950` на CSS-переменные `.text-accent`/`.accent-bg`, адаптирующиеся под тему.
- Кнопки-градиенты (`from-cyan-600 to-blue-700`) заменены на `bg-accent` — единый accent-цвет без привязки к схеме.
- Кнопки C4-табов переведены на `text-accent`/`accent-bg` — контраст в светлой теме исправлен.

### Added
- C4-табы: под строкой вкладок отображается описание уровня (C1→System Context, C2→Container и т.д.).
- ADR-014: WBS-декомпозиция — дерево Эпики→Стори→Задачи.

### Infrastructure
- `.env.example` — создан по образу `.env` с заглушками, снят с `.gitignore`.
- `docker-compose.yml` — добавлены passthrough для NVIDIA, DeepSeek, Google, Anthropic провайдеров.
- GitHub Actions удалён; `.gitlab-ci.yml` создан в корне: lint (go vet + tsc + vitest) → test (go test) → docker build & push в `registry.gitlab.raftds.com/architects/arcspace` → deploy-k8s (manual gate).
- `deploy/` — полный набор K8s манифестов (namespace, configmap, secret, deployment, service, ingress, kustomization).
- Backend: Phase 3 в AnalyzeHandler — вызов `PTTasks` промпта после Stories, парсинг `[]TaskItem` в `AnalysisResponse.Tasks`.
- `TaskItem` расширен полями `StoryID`/`EpicID` для привязки к декомпозиции.
- Промпт `PTTasks` усилен: каждая задача обязана иметь минимум 3 DoR и 3 DoD.
- Frontend: `WBSTreeView` component — иерархическое дерево с раскрытием эпиков/стори, отображением DOR/DOD counters.
- `epics`, `stories`, `tasks` проведены через AnalyzeState → safe → NormsContext → DashboardPage.

## [0.5.0] — 2026-07-14

### Added
- Светлая тема (ThemeContext): `<ThemeProvider>`, `useTheme()`, тоггл через Header sun/moon
- CSS-переменные для полной темизации: `--bg-*`, `--text-*`, `--border-*`, `--svg-*`, `--accent-*`
- Theme utility классы: `bg-page`, `bg-panel`, `bg-elevated`, `bg-card`, `bg-input`, `text-primary`, `text-secondary`, `text-muted`, `text-heading`, `border-panel`, `border-subtle`
- SVG-canvas theme utility классы: `svg-node-fill`, `svg-node-stroke`, `svg-node-text`, `svg-container-fill`, `svg-container-stroke`, `svg-container-header`, `svg-edge-stroke`, `svg-edge-label-bg`
- `isProductView` привязан к теме: `theme === "light"` (т.е. светлая тема = продуктовый вид)

### Changed
- Все 20+ компонентов переведены с хардкодных Tailwind-цветов (`bg-slate-*`, `text-slate-*`, `border-slate-*`) на CSS-переменные
- `Header.tsx`: `onToggleProductView` → `toggleTheme` (sun/moon иконки)
- `DashboardPage.tsx`: `onSetIsProductView` → `onToggleTheme`, заменены цвета во всех секциях
- `SVGCanvas.tsx`: заменены фоны, fill/stroke в SVG-элементах, тулбар, хелп-панель
- `D2Editor.tsx`, `Landing.tsx`, `NormativePanel.tsx`, `RiskPanel.tsx` — заменены цвета
- `AgentPanel.tsx`, `AgentPage.tsx`, `PresentationModal.tsx`, `AddNormModal.tsx`, `RegenerateModal.tsx` — заменены цвета
- `FileTree.tsx`, `FilePreview.tsx`, `ErrorBoundary.tsx`, `AnalyzerOverlay.tsx`, `Footer.tsx` — заменены цвета
- `index.css`: переходы `transition: background-color 0.2s, color 0.2s` для плавного переключения

## [0.4.0] — 2026-07-14

### Changed
- Реструктуризация репозитория: корень расчищен, код разделён на `frontend/`, `backend/`, `architecture/`
- Все frontend-файлы (`src/`, `index.html`, `package.json`, `tsconfig.json`, `vite.config.ts`, `node_modules/`, `dist/`) перемещены в `frontend/`
- `vite.config.ts` — обновлён `@` alias с `'.'` на `'src'`
- `tsconfig.json` — обновлён `@/*` path mapping с `./*` на `./src/*`
- `start-dev.ps1` — обновлены пути до `frontend/`
- `.gitignore`, `.dockerignore` — обновлены пути
- README.md — обновлена инструкция по запуску и ссылки на документацию
- Создан корневой `go.work` для Go workspace (модуль `./backend`)

### Removed
- Удалены из корня тестовые скрипты (`_*.mjs`), артефакты запросов/ответов (`_*.json`, `reqbody.txt`, `response.json`, `test_req.json`)
- Удалены Go-тесты и бинарники (`dbcheck*.go`, `dbcheck*.linux`, `test_pgx.go`)
- Удалены корневые `go.mod`/`go.sum` (`module db_test`)
- Удалён `server.log`
- Удалён `d2-v0.7.1-linux-amd64.tar.gz` из корня (перемещён в `scripts/d2/`)

### Added
- SVG-фавикон `frontend/public/favicon.svg` в стиле логотипа AS
- Добавлен `<link rel="icon">` в `index.html`

### Fixed
- C3/Deploy/Sequence/ER/API-схемы не отображались при выборе таба — `currentD2Code` падал в общий `d2Code` вместо `diagrams[tab]`
- Layer-контейнеры рендерились как плоские блоки вместо рамок — промпт использовал `layer: "Layer" { ... }`, что в D2 является reserved keyword для композиции, а не для визуальных рамок
- Нормативы не подтягивались из БД — `NormItem.bdd` и `NormItem.recipe` были обязательными, но backend их не возвращает (таблицы удалены миграцией 003). Сделаны опциональными + null-safe рендеринг
- Экспорт SVG/PNG не работал при активной backend SVG — `exportSvg`/`exportPng` искали `#svg_canvas`, которого нет в backend-ветке
- PNG-экспорт заливал фон `#040817`, создавая тёмные полосы сквозь полупрозрачные элементы
- Экспортированный SVG не имел `width`/`height`, из-за чего PNG рендерился в 300×150
- Все рёбра на схемах были однотипными кривыми `->` — не было различий между однонаправленными, двунаправленными и прямыми связями
- Sequence-диаграммы не могли отображать обратные ответы (использовался текст `"<--"` вместо D2-синтаксиса `<-`)

### Added
- Поддержка 4 типов стрелок в D2-парсере: `->` (ltr), `<-` (rtl), `<->` (bidirectional), `--` (undirected/straight)
- `ParsedEdge.direction` — тип направления ребра
- `markerStart` + `markerEnd` в SVGCanvas для корректного отображения направления
- Прямые линии (`L` path) для неориентированных связей `--`
- ADR-011: архитектурное решение по типам связей

### Moved
- `metadata.json`, `Таблица трудозатрат.xlsx` → `assets/`
- `CHANGELOG.md` → `docs/`
- `d2-v0.7.1-linux-amd64.tar.gz` → `scripts/d2/`

## [0.3.0] — 2026-07-14

### Added
- Авто-рендер backend SVG через debounced `useEffect` (500ms) при любом изменении D2-кода
- Иерархический лейаут в клиентском фоллбэке (`layout.ts`): контейнеры позиционируются отдельно, дети — внутри контейнера
- Кнопка сворачивания панели D2-редактора (`isCodeCollapsed` с иконкой `PanelRightClose`/`PanelRightOpen`)
- `layoutNodesInArea()` — обобщённая функция позиционирования в заданной области (переиспользуется для корневых узлов и детей контейнера)

### Changed
- `src/App.tsx` — добавлен `useEffect` с `useRef(cancelRef)` для отмены устаревших вызовов `/api/render-d2` при быстром наборе
- `src/utils/layout.ts` — полная переработка: `getLayoutCoordList` рекурсивно раскладывает контейнеры и их детей
- `src/pages/DashboardPage.tsx` — сворачиваемая левая панель, тогглер-разделитель с иконкой
- `src/components/SVGCanvas.tsx` — контейнерная группа использует координаты из нового лейаута

### Fixed
- Схема больше не выглядит «хаотично разбросанной» — иерархия контейнеров отображается как в backend ELK, так и в клиентском фоллбэке
- При редактировании D2-кода в редакторе бэкенд автоматически перекомпилирует SVG (если доступен)
- Убрана иконка `Cpu` (неиспользуемый импорт), добавлены `PanelRightClose`, `PanelRightOpen`
