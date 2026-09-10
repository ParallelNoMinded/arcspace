# Инфраструктура — правила

- **Сборка**: `frontend/dist` билдится в stage 1, `backend` — в stage 2 (Go, `CGO_ENABLED=0`), runtime — alpine 3.20 с `openjdk17-jre` (PlantUML), `graphviz`, `uv`/`uvx`, plantuml.jar. Single-бинарник `arcspace` кладётся в `/usr/local/bin`.
- **Runtime**: `WORKDIR /workspace`; `skills/` копируется в `/skills` и симлинком в `/workspace/skills`; экспонируется порт `8080`.
- **Рабочий деплой — docker-compose**: сервисы `postgres:18-alpine` (initdb из `scripts/initdb`, порт 55432), `arcspace` (build context = корень, env_file `.env`), `oauth2-proxy:7.6.0` (порт 4180, GitLab OIDC, upstream `http://arcspace:8080`).
- **CI (.gitlab-ci.yml)**: lint (go vet, tsc --noEmit) → test (go test) → build (vite + docker build, push в `harbor.raftds.com/arcspace/arcspace`). `deploy-k8s` — manual, не используется.
- **`deploy/` (K8s-манифесты) неактуален** — прод живёт на docker-compose; не использовать kustomization/ingress/deployment.
- **Не перемещать** `skills/`, `workspace/`, `scripts/` и Dockerfile: пути зашиты в `backend/Dockerfile` и Go-коде (`skillsDir`, `/workspace`, `scripts/initdb`).
- **Окружение**: ключи/провайдеры — только через env (`.env` → env_file); пустые ключи не активируют провайдера.
- **Миграции БД** — автоматически на старте сервера (`backend/migrations`); новые — только идемпотентные.
- **Прод-нюансы**: на VM `docker-compose.yml` отличается (expose вместо ports, `OAUTH2_PROXY_PROVIDER=oidc`) — при pull не перезаписывать локальными правками; `.env` на проде не редактировать.