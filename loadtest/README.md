# Нагрузочный тест ArcSpace

Изолированный стенд (своя БД, без ключей LLM, `AUTH_MODE=dev`) и сценарий k6 на путь чтения: `/api/health`, `/api/me`, `/api/projects`, `/api/version`, SPA. Эндпоинты с вызовами LLM исключены намеренно: их потолок — лимит провайдера (8 слотов семафора, TPM), а не сервис.

**На прод не направлять.** Стенд слушает только `127.0.0.1:18080`.

## Запуск

```bash
cd loadtest
docker compose -f docker-compose.loadtest.yml up -d --build postgres arcspace

# наполнить БД: 200 проектов (иначе список проектов нереалистично лёгкий)
for i in $(seq 1 200); do
  curl -s -o /dev/null -X POST -H 'Content-Type: application/json' -H 'X-Dev-Email: loadtest@example.com' \
    http://127.0.0.1:18080/api/projects \
    -d "{\"title\":\"Load project $i\",\"requirements\":\"Требования тестового проекта $i\",\"result\":{}}"
done

PROFILE=smoke docker compose -f docker-compose.loadtest.yml --profile run run --rm k6
PROFILE=ramp TARGET_RPS=100 docker compose -f docker-compose.loadtest.yml --profile run run --rm k6

docker compose -f docker-compose.loadtest.yml down -v
```

Профили: `smoke` — 1 мин при 5 RPS; `ramp` — ступени 25% → 50% → 100% от `TARGET_RPS` (по 1–2 мин). Пороги: ошибок < 1%, p95 < 300 мс, p95 списка проектов < 500 мс. Лимит CPU стенда — `LOADTEST_CPUS` (по умолчанию 2).

## Результаты 05.11.2026

Стенд: контейнер ArcSpace 2 vCPU / 1 ГБ, PostgreSQL 18, 200 проектов (список ≈ 100 КБ), 4 воркера, `ramping-arrival-rate`.

| Цель | Удерживали | Запросов | Ошибок | p95 | p99 | p95 списка проектов |
|---|---|---|---|---|---|---|
| smoke | 5 RPS, 1 мин | 301 | 0% | 4,0 мс | 7,0 мс | 5,3 мс |
| 100 RPS | 100 RPS, 2 мин | 20 399 | 0% | 5,7 мс | 8,7 мс | 7,2 мс |
| 400 RPS | 400 RPS, 2 мин | 81 149 | 0% | 5,6 мс | 7,4 мс | 6,8 мс |

Выводы:

- Путь чтения держит 100 RPS с запасом: на 400 RPS при 2 vCPU задержки не выросли. Потолок этого пути на одном экземпляре выше 400 RPS и этим тестом не найден.
- Узкое место системы — путь генерации через LLM: 8 слотов семафора и TPM провайдера. Его масштабируют резервом провайдеров и очередью, а не числом экземпляров.
- Не покрыто: запись, генерация, SSE-стримы, работа за oauth2-proxy и Envoy.
