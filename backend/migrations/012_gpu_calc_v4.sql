-- GPU-калькулятор v4: архитектурные параметры для корректного KV/TTFT.
-- Идемпотентна. 0 = dense с полным вниманием (обратная совместимость).

ALTER TABLE gpu_models
    ADD COLUMN IF NOT EXISTS sliding_window    INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS full_attn_layers  INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS active_params     BIGINT  NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS mla_kv_per_token  INTEGER NOT NULL DEFAULT 0;
