# Деплой — правила

- **Поток**: ветка `no-jira-<краткое-описание>` → коммиты `[NO JIRA] ...` → `git push -u origin <branch>` → MR в main (GitLab API) → merge **только с явного разрешения**.
- **Перед коммитом**: `go build` + `go test ./...`, `tsc --noEmit` + `vite build`; CI в MR гоняет lint/test/docker build.
- **Перед деплоем на VM**: локально `git checkout main && git pull`; на VM `git pull` через разовый URL `https://oauth2:<token>@gitlab.raftds.com/architects/arcspace.git main` (origin без токена).
- **Сборка**: `docker compose up -d --build arcspace` на VM (образ собирает фронт внутри, backend/Dockerfile); postgres и oauth2-proxy не перезапускаются.
- **Локальные прод-правки `docker-compose.yml` сохранять**: на VM он отличается (expose вместо ports, `OAUTH2_PROXY_PROVIDER=oidc`) — pull не должен их перезаписывать.
- **`.env` на проде НЕ изменять никогда** — только по явному запросу владельца; провайдеры/ключи настраиваются только через согласованные изменения.
- **Проверка после деплоя**: `docker ps` (healthy), логи (`migrations complete`, `server starting`, `job queue started`), маркер фикса в бинарнике (`docker exec ... grep -c <ascii-marker> /usr/local/bin/arcspace`), healthcheck `{"status":"ok","mode":"prod","db":"ok"}` — изнутри контейнера (8080 не наружу).
- **Публичный доступ**: `as.raftds.com` должен отвечать 302 на `authentik.raftds.com` (oauth2-proxy); DNS/сеть с VM на свой публичный URL может не работать (hairpin) — проверять с локальной машины.
- **SSH**: ключ прода — из `.env` во временный файл `%TEMP%`; офисная сеть нестабильна — ретраи с `ConnectTimeout`.
- **Мониторинг после релиза**: логи `ai provider success/retry`, `job reclaim`, зависшие running-задачи в `analysis_jobs`; при «спиннер часами» — проверить дедлайн job (10 мин) и статус в БД.
- **Опасные операции на проде** (SQL-правки БД, отмена job) — только read-first: сначала SELECT, потом минимальное изменение с подтверждением.