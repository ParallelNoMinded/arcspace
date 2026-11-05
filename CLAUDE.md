# Правила проекта

## Язык
- Общение со мной: русский. Код, комментарии, коммиты, имена: английский.

## Рабочий процесс
- Задача нетривиальная (больше 3 файлов или неясные требования): сначала короткий план, для расплывчатых идей предложи `/grill-me`.
- Навигация по коду: сначала `/code-graph` (repo map, who-uses) или субагент Explore. Не читай файлы целиком ради поиска: Grep, затем Read с offset/limit.
- Минимальный диф. Не рефакторь соседний код без просьбы.
- Не придумывай API/флаги библиотек: проверь в коде/доках или спроси.

## Тесты (экономия)
- Не запускай полный набор тестов. Используй `.claude/scripts/test-changed.sh` (только затронутые тесты, вывод обрезан).
- Падения чини по одному: `-x` / `--bail`. Не перезапускай весь набор после каждой правки.
- Для типовых правок достаточно lint + typecheck. Тест нужен, когда он доказывает фикс.
- Полный прогон только перед деплоем или по моей просьбе: `CLAUDE_FULL_TESTS=1 <команда>`.
- Прогон тестов делегируй субагенту `test-runner`, если вывод будет длинным.

## Субагенты
- Поиск и разведка по коду: Explore. Веб и документация: researcher. Тесты: test-runner. Ревью диффа: reviewer.
- Не запускай субагента для задачи в 1-2 вызова инструментов.

## Деплой
- Только через `/deploy`. Сам не пушь в main/prod, не делай force push, не запускай прод-миграции без моего явного подтверждения.

## Команды
- install: `cd frontend && npm ci` · `cd backend && go mod download`
- build: `cd frontend && npm run build` (dist встраивается в бинарник), затем `cd backend && go build ./...`
- lint: `cd backend && go vet ./...` (как в CI; gofmt на Windows шумит из-за CRLF — сверяй без `\r`)
- typecheck: `cd frontend && npx tsc --noEmit`
- test точечно: `cd backend && go test -count=1 ./internal/<пакет>/...` · `cd frontend && npx vitest run <путь>` (`test-changed.sh` настроен под JS и Go-файлы не видит)
- test (полный, редко): `cd backend && go test -count=1 ./...` · `cd frontend && npx vitest run` (тесты с БД — при `TEST_DATABASE_URL`)
- deploy staging: нет стенда
- deploy production: только из `main` после merge MR — ручной job `docker-compose-deploy` в пайплайне GitLab (SSH + docker compose, миграции при старте). Локально не деплоим
- health check: `GET /api/health` (на проде — `<домен>/api/health`, в deploy/README пример `as.raftds.com`), компоненты — «Мониторинг → Обзор»
