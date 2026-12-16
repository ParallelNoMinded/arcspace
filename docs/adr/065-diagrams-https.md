# ADR-065: HTTPS-доступ к сервису диаграмм

## Status

Proposed

## Date

2026-12-16

## Author

ArcSpace team

## Context

Внешний бэкенд вызывает API из ADR-064 без браузерной сессии GitLab. В текущем стеке весь трафик на порт 4180 получает OAuth2 Proxy. Общий ключ OpenRouter может быть доступен только в настройках ArcSpace.

## Decision

В конфигурации с наблюдаемостью порт 4180 принимает второй слушатель Envoy. TLS по-прежнему завершается на внешнем балансировщике. Envoy передаёт в сервис диаграмм только POST /v1/diagrams и GET /v1/diagrams/{uuid}. Сервис проверяет DIAGRAMS_TOKEN. Остальной трафик проходит через OAuth2 Proxy и внутренний слушатель Envoy на порту 8080.

Для вызова модели основной сервер принимает POST /diagrams-llm/v1/chat/completions с отдельным DIAGRAMS_LLM_TOKEN. Он использует назначение OpenRouter для группы схем (ADR-036), иначе общий ключ по правилам ADR-034 и при его отсутствии последнюю запись OpenRouter с разрешённым общим доступом. У микросервиса нет доступа к MCP, ключу провайдера и личным ключам пользователей.

## Consequences

При недоступности основного сервера или отсутствии общего ключа генерация в этом варианте развёртывания не работает. Локальный запуск без дополнительного файла Compose сохраняет прямой доступ к провайдеру. Перенос порта может кратковременно прервать активные соединения. При откате нужно вернуть предыдущие файлы Compose и Envoy вместе и убрать diagrams из COMPOSE_PROFILES, сохранив остальные профили.

## Files Affected

- docker-compose.observability.yml, deploy/observability/envoy.yaml
- backend/cmd/server/routes.go, backend/cmd/server/hermes_llm.go, backend/internal/api/hermes_llm_proxy.go
- [HTTP API](../diagram-service.md)
