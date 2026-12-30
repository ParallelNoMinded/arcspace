# 10. GPU Калькулятор

## Назначение

GPU-калькулятор рассчитывает требования к GPU для запуска LLM-моделей и стоимость в ₽/мес. Используется для планирования инфраструктуры и сравнения облачных провайдеров.

## Архитектура

### Физическая модель (v5)

Двухфазная модель LLM-инференса:

1. **Prefill (compute-bound):** обработка входного контекста
   - `TTFT = 2·Params_eff·Ctx / (TP·PP·TFLOPS·1e12·MFU·ηTP·ηPP)`
   - TTFT — время до первого токена
   - Params_eff — эффективное число параметров (для MoE — активные)
   - Ctx — длина контекста
   - TP — tensor parallel, PP — pipeline parallel
   - TFLOPS — пиковая производительность GPU
   - MFU — Model FLOPs Utilization (обычно 0.4–0.5)
   - ηTP, ηPP — эффективность параллелизма

2. **Decode (memory-bound):** генерация токенов
   - `TPOT(B) = (readStep(B)/(TP·PP)) / (BW·1e9·MBU·ηTP)`
   - TPOT — время на токен (Time Per Output Token)
   - B — размер батча
   - BW — пропускная способность памяти (GB/s)
   - MBU — Memory Bandwidth Utilization (обычно 0.7–0.8)

3. **Задержка и ёмкость:**
   - `Latency = TTFT + Out·TPOT`
   - `RPS_replica = B/Latency`
   - Out — число выходных токенов

### Солвер

Солвер перебирает сетку топологий:
- TP ∈ {1, 2, 4, 8}
- PP ∈ {1, 2, 4} (при мультиноде)
- Batch 1..32

Guardrails:
- Задержка профилей (TTFT ≤ 2 с, TPOT ≤ 50 мс)
- Knee-of-throughput (оптимальная точка по цене/производительности)
- Бюджет MaxGPUs

Итог честен: при `Feasible=false` возвращается `Remediation` (минимальная рабочая альтернатива) вместо «0 GPU / 0 ms».

## Тарифы и смета

### VmOffer

Тарифное предложение на виртуальную машину с GPU:

```go
type VmOffer struct {
    Provider     string  // Cloud.ru, Yandex Cloud, on-prem
    Platform     string  // CI2, CI4, CA2, Y1, Y2
    GPUModel     string  // A100, H100, L40S
    GPUCount     int
    GPUVRAMGB    int
    PricePerHour float64 // ₽/час
    Currency     string  // RUB
}
```

### EstimateSizing

Расчёт сметы:

```go
estimate := EstimateSizing(result, offer, reqsPerMonth)
// estimate.PricePerMonth — ₽/мес
// estimate.PricePer1000Reqs — ₽ за 1000 запросов
```

Формула: `PricePerMonth = PricePerHour × TotalGPUs × 730.5`

### DefaultOffers

Набор тарифов по умолчанию:
- Cloud.ru CI2: 2 × A100 80GB, 450 ₽/час
- Yandex Cloud Y1: 1 × A100 80GB, 250 ₽/час
- On-prem: свои ВМ без НДС облаков

В production тарифы загружаются из БД с датой действия.

## Режимы обработки

### A/B/C

Три режима обработки запросов:

- **A** — без батчинга (по одному запросу), эффективность 1.0×
- **B** — статический батч, эффективность 1.5×
- **C** — continuous batching (vLLM), эффективность 3.0×

### CompareModes

Сравнение режимов:

```go
comparison := CompareModes(baseResult, reqsPerMonth, offers)
// comparison.BestMode — лучший режим
// comparison.SavingsPercent — экономия %
// comparison.SavingsRub — экономия ₽/мес
```

## Резерв N+1 и чувствительность

### CalculateReserveN1

Резерв: одна лишняя реплика на случай отказа.

```go
reserve := CalculateReserveN1(baseReplicas, gpuPerReplica, pricePerGPUHour)
// reserve.TotalReplicas — общее количество реплик
// reserve.AdditionalCost — дополнительная стоимость ₽/мес
```

### CalculateSensitivity

Анализ чувствительности к изменению нагрузки (сценарии 0.75×, 1×, 1.25×):

```go
analysis := CalculateSensitivity(baseRPS, baseReplicas, pricePerMonth)
// analysis.Scenarios — сценарии
// analysis.MaxLoadRPS — максимальный RPS
// analysis.Bottleneck — узкое место
```

### CheckFeasibility

Проверка допустимости конфигурации:

```go
status := CheckFeasibility(result)
// StatusFeasible — годен
// StatusReduceBatch — снизить батч
// StatusNoMemory — нет памяти
// StatusDivisibility — делимость
// StatusTwoNodes — два узла
```

## Экспорт

### CSV

Экспорт расчётов в CSV:

```go
ExportEstimateToCSV(estimates, "estimate.csv")
ExportModeComparisonToCSV(comparison, "modes.csv")
ExportSensitivityToCSV(analysis, "sensitivity.csv")
```

CSV можно открыть в Excel.

## Архитектуры внимания

Поддерживаются стратегии внимания:
- **Standard/GQA** — стандартное и grouped-query attention
- **SlidingWindow** — скользящее окно (Gemma)
- **MLA** — multi-head latent attention (DeepSeek)
- **LinearHybrid** — линейный гибрид (константный рекуррентный стейт)

## MoE (Mixture of Experts)

Для MoE-моделей используется активное число параметров:
- `Params_eff = Params_active` (не общее число)
- TTFT рассчитывается по активным параметрам
- Decode traffic — по активным экспертам

## Пример расчёта

### Входные данные
- Модель: Llama 3 70B
- Контекст: 2048 токенов
- Выход: 128 токенов
- Target RPS: 10
- Квант: INT4

### Результат
- GPU: 2 × A100 80GB
- Реплики: 2
- TTFT: 1.2 с
- TPOT: 25 мс
- Latency: 4.4 с
- RPS: 10

### Смета (Cloud.ru CI2)
- Цена: 450 ₽/час × 4 GPU × 730.5 ч = 1 314 900 ₽/мес
- За 1000 запросов: 30.44 ₽

## Ссылки

- ADR-064: Тарифы, сметы и режимы обработки
- Gap-анализ: `docs/GAP-ANALYSIS.md`, раздел 9
- Эталон: `ДЗ7_Llama3_70B_Sizing_v2.xlsx`
- Реализация: `backend/internal/gpucalc/`