# Deploy

## 1. Docker Compose (single server)

```bash
cp .env.example .env
# fill in your API keys
docker compose up -d
```

## 2. Harbor Container Registry

CI pushes to `harbor.raftds.com/arcspace/arcspace` on every push.
Tags: `latest` (main only), `$CI_COMMIT_SHORT_SHA`.

Login: `HARBOR_USER` / `HARBOR_PASSWORD` (CI variables).

## 3. Kubernetes (on-prem)

```bash
# 1. Fill secrets
kubectl edit secret -n arcspace arcspace-secrets

# 2. Apply
kubectl apply -k deploy/

# 3. Update ingress host
kubectl edit ingress -n arcspace arcspace
```

## 4. Наблюдаемость на проде (Grafana, Loki, Tempo, Prometheus, Phoenix)

Стек — `docker-compose.observability.yml` поверх основного `docker-compose.yml`.
Деплой (`docker-compose-deploy`) запускает `docker compose -f docker-compose.yml
-f docker-compose.observability.yml` (input `compose_files` в `.gitlab-ci.yml`) и
копирует `deploy/observability/`. Настройки стека — в CI-переменной `ENV_FILE`
проекта (Settings → CI/CD → Variables, тип File): при каждом деплое она
перезаписывает `.env` на сервере, правки `.env` прямо на сервере теряются.

**Быстрый путь — wizard.** Шаги 1–3 ниже он проводит интерактивно, создаёт роль
`grafana_ro` и пишет значения в локальный `.env`; в конце их нужно перенести в
CI-переменную `ENV_FILE`:

```bash
scp scripts/observability-wizard.sh <сервер>:<каталог деплоя>/
ssh <сервер>
cd <каталог деплоя> && ENV_FILE=<ENV_FILE деплоя> bash observability-wizard.sh
```

1. **Образы в Harbor.** В пайплайне `main` вручную запустить
   `mirror-observability-images` (повторять при смене версий образов).
2. **CI-переменная `ENV_FILE`** — дописать (домен — ваш, пример для as.raftds.com):

   ```env
   OBS_REGISTRY=harbor.raftds.com/arcspace

   # Grafana и Phoenix — под тем же доменом за oauth2-proxy → Envoy.
   GRAFANA_URL=https://as.raftds.com/grafana
   GRAFANA_ROOT_URL=https://as.raftds.com/grafana/
   GRAFANA_SUB_PATH=true
   GRAFANA_INTERNAL_URL=http://grafana:3000/grafana
   PHOENIX_URL=https://as.raftds.com/phoenix/
   PHOENIX_ROOT_PATH=/phoenix

   # Источник «ArcSpace DB» в Grafana — пользователь только на чтение.
   GRAFANA_PG_USER=grafana_ro
   GRAFANA_PG_PASSWORD=<пароль>
   ```

   Пользователь только на чтение (один раз, в базе ArcSpace):

   ```sql
   CREATE ROLE grafana_ro LOGIN PASSWORD '<пароль>';
   GRANT CONNECT ON DATABASE arcspace TO grafana_ro;
   GRANT USAGE ON SCHEMA public TO grafana_ro;
   GRANT SELECT ON llm_calls, alerts TO grafana_ro;
   GRANT SELECT ON finops_projects TO grafana_ro; -- названия проектов для дашборда FinOps
   ```

   Представление `finops_projects` (только id и название проекта) создаёт
   миграция 054; если роль уже есть, миграция выдаёт права сама.

3. **Проверка.** «Мониторинг → Обзор»: каждый компонент показывает «работает»,
   «не настроен» (какая переменная) или «не отвечает» (адрес и ошибка).

Роли в Grafana берутся из ArcSpace: Envoy (ext_authz) спрашивает у ArcSpace роль по
email из oauth2-proxy; админ ArcSpace — Admin в Grafana (с Explore), остальные — Viewer
(дашборды без Explore). Смена роли в ArcSpace доходит до Grafana за 1–2 минуты.

Порты стека публикуются только на 127.0.0.1 сервера: снаружи Grafana и Phoenix
доступны только через авторизацию oauth2-proxy. `OTEL_EXPORTER_OTLP_ENDPOINT`
для ArcSpace override задаёт сам (`otel-collector:4318`).
