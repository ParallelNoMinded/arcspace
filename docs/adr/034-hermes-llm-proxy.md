# ADR-034: Модель Hermes через ArcSpace с глобальным ключом OpenRouter

**Статус:** Accepted · **Дата:** 2026-10-09 · **Связано:** ADR-030

## Context

Hermes вызывал модель напрямую в OpenRouter, и ключ задавался ему отдельно
(`HERMES_OPENROUTER_API_KEY`, затем запасной `OPENROUTER_API_KEY` из `.env`). На сервере
глобальный ключ OpenRouter, на котором генерируются схемы, хранится в хранилище ключей
ArcSpace (его задаёт админ), а не в `.env`: Hermes его не видел, ключ приходилось дублировать.

## Decision

1. **Прокси модели в ArcSpace**: `/hermes-llm/v1/*` (Bearer `ARCSPACE_MCP_TOKEN`, тот же токен,
   что у MCP-сервера) проксирует запрос в OpenRouter как есть (`httputil.ReverseProxy`, стриминг
   без буферизации), заменяя авторизацию на глобальный ключ ArcSpace.
2. **Ключ** берётся на каждый запрос: глобальная запись `openrouter` хранилища ключей →
   провайдер `openrouter` в настройках → `OPENROUTER_API_KEY`. Базовый URL: `OPENROUTER_BASE_URL`
   → провайдер → `https://openrouter.ai/api/v1`. Нет ключа — 503 с понятной ошибкой.
3. **Hermes**: `model.provider: custom`, `base_url: http://arcspace:8080/hermes-llm/v1`,
   `api_key: ${ARCSPACE_MCP_TOKEN}`. ArcSpace больше не передаёт `provider` в задаче
   (`HERMES_PROVIDER` по умолчанию пуст); ключ OpenRouter в контейнер Hermes не передаётся.
   `HERMES_API_URL` по умолчанию — `http://hermes:8642`.

## Consequences

- Один ключ на всё, в одном месте: смена или ротация ключа в ArcSpace сразу действует и для Hermes.
- Ключ OpenRouter не попадает в контейнер Hermes, его веб-панель и логи.
- Прокси снаружи закрыт так же, как `/mcp` (oauth2-proxy), и требует токен.
- Весь трафик модели Hermes идёт через ArcSpace: при недоступности ArcSpace Hermes работать
  не может, но без ArcSpace у него и нет задач.

## Files Affected

- `backend/internal/api/hermes_llm_proxy.go` (+ тест), `backend/cmd/server/{hermes_llm,routes}.go`, `internal/api/hermes.go`
- `deploy/hermes/config.yaml`, `deploy/hermes/README.md`, `docker-compose.yml`
