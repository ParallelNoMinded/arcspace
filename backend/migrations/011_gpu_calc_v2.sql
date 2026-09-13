-- GPU-калькулятор v2 (физическая модель TTFT/TPOT, ТЗ п.2). Идемпотентна.

-- 1. Колонки вычислительной мощности (TFLOPS Dense)
ALTER TABLE gpu_hardware
    ADD COLUMN IF NOT EXISTS tflops_fp16 NUMERIC(10, 2) NOT NULL DEFAULT 312.0,
    ADD COLUMN IF NOT EXISTS tflops_fp8  NUMERIC(10, 2) NOT NULL DEFAULT 0.0;

-- 2. Исправление существующих строк с NULL или ошибочным дефолтом 1000
-- (дефолт миграции 010 занижал A100 вдвое: 1000 вместо 2039 ГБ/с)
UPDATE gpu_hardware
SET bandwidth_gb_s = 2039.0,
    tflops_fp16 = 312.0,
    tflops_fp8 = 0.0
WHERE (name ILIKE '%A100%') AND (bandwidth_gb_s IS NULL OR bandwidth_gb_s <= 1000.0);

UPDATE gpu_hardware
SET bandwidth_gb_s = 3350.0,
    tflops_fp16 = 989.0,
    tflops_fp8 = 1978.0
WHERE (name ILIKE '%H100%') AND (bandwidth_gb_s IS NULL OR bandwidth_gb_s <= 1000.0);

UPDATE gpu_hardware
SET bandwidth_gb_s = 864.0,
    tflops_fp16 = 366.0,
    tflops_fp8 = 733.0
WHERE name ILIKE '%L40S%';

UPDATE gpu_hardware
SET bandwidth_gb_s = 1008.0,
    tflops_fp16 = 165.0,
    tflops_fp8 = 330.0
WHERE name ILIKE '%4090%';

-- 2b. Страховка: строки вне паттернов выше с NULL bandwidth (созданы до
-- миграции 010) — иначе SET NOT NULL упадёт.
UPDATE gpu_hardware SET bandwidth_gb_s = 1000.0 WHERE bandwidth_gb_s IS NULL;

-- 3. Фиксация констрейнтов
ALTER TABLE gpu_hardware ALTER COLUMN bandwidth_gb_s SET NOT NULL;
ALTER TABLE gpu_hardware ALTER COLUMN bandwidth_gb_s SET DEFAULT 2039.0;
