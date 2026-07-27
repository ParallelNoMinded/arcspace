# ADR-008: HF Import — raw config.json для архитектурных параметров

**Status:** Accepted
**Date:** 2026-07-19

## Context

HuggingFace Hub API (`/api/models/{id}`) возвращает поле `config`, которое является
трансформированной версией `config.json` — некоторые поля отсутствуют или переименованы.
В частности, для MoE-моделей (например, Qwen3) `config` на API-эндпоинте не содержит
`text_config` nesting, без которого невозможно получить `num_hidden_layers`, `hidden_size`
и `num_attention_heads`.

При этом `safetensors.total` (количество параметров) доступен **только** через API-эндпоинт.

## Options Considered

1. **Только API** (исходная реализация) — не хватает архитектурных полей для MoE-моделей.
2. **Только raw config.json** — `safetensors.total` недоступен, приходится парсить
   `num_parameters` или вычислять оценочно через `hidden_size^2 * layers * 12`.
3. **API + raw config.json** — два HTTP-запроса, каждый под свою задачу.

## Decision

Используем **Option 3**: раздельная загрузка двух источников.

- **API `/api/models/{id}`** — только для `safetensors.total` (точное число параметров)
  и проверки доступности (gated, not found, rate limit).
- **Raw `config.json`** (`/{id}/raw/main/config.json`) — для архитектурных полей
  (layers, hidden_size, attention_heads, kv_heads, head_dim).
- Если `safetensors.total` недоступен, fallback на `num_parameters` из config.json,
  затем оценочный расчёт.

### Обработка text_config

MoE-модели хранят архитектуру в `text_config` внутри config.json. Реализован
merge-style fallback: сначала читаем top-level поля, если не хватает обязательных —
дополняем из `text_config`. В отличие от предыдущей реализации (полная замена cfg),
этот подход работает для моделей, где часть полей на верхнем уровне, часть — в text_config.

## Consequences

- MoE-модели (Qwen3 и аналоги) корректно импортируются
- На один импорт — 2 HTTP-запроса (вместо 1), суммарно ~200ms при хорошем соединении
- `safetensors.total` остаётся приоритетным источником числа параметров
- Добавлена поддержка поля `head_dim` (некоторые конфиги указывают его напрямую)

## Files Affected

- `backend/internal/gpucalc/hfimport.go` — полная переработка: два HTTP-запроса,
  merge-style text_config, head_dim
