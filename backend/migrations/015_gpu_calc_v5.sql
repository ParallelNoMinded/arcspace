-- GPU-калькулятор v5: рекуррентное состояние линейных слоёв внимания.
-- Гибридные архитектуры (Qwen3-Next/GatedDeltaNet, Jamba, Mamba-подобные)
-- держат на линейном слое константную матрицу состояния [d_k × d_v] на голову:
-- элементов = v_heads·d_v·d_k на слой на последовательность. Не растёт с
-- контекстом — в отличие от классического KV-кэша. 0 = не моделируется
-- (поведение v4.3: KV только по full-attention слоям + warning в ответе).
ALTER TABLE gpu_models
    ADD COLUMN IF NOT EXISTS linear_state_per_layer INTEGER NOT NULL DEFAULT 0;
