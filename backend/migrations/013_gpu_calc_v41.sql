-- GPU-калькулятор v4.1: MoE-модель decode-трафика. Число экспертов и
-- top-k на токен задают долю затронутых весов на шаг decode
-- (1-(1-k/E)^B); shared_params — не-экспертная часть весов (attention,
-- embedding). 0 = dense/не задано. Идемпотентна.

ALTER TABLE gpu_models
    ADD COLUMN IF NOT EXISTS num_experts      INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS experts_per_tok  INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS shared_params    BIGINT  NOT NULL DEFAULT 0;