CREATE TABLE IF NOT EXISTS gpu_models (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT UNIQUE NOT NULL,
    params BIGINT NOT NULL,
    layers INTEGER NOT NULL,
    kv_heads INTEGER NOT NULL,
    head_dim INTEGER NOT NULL,
    url TEXT NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS gpu_hardware (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT UNIQUE NOT NULL,
    vram_gb REAL NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

INSERT INTO gpu_models (name, params, layers, kv_heads, head_dim, url) VALUES
    ('qwen2.5-32b', 32500000000, 64, 8, 128, 'Qwen/Qwen2.5-32B'),
    ('llama3-8b',    8000000000, 32, 8, 128, 'meta-llama/Llama-3-8B'),
    ('mistral-7b',   7200000000, 32, 8, 128, 'mistralai/Mistral-7B-v0.1')
ON CONFLICT (name) DO NOTHING;

INSERT INTO gpu_hardware (name, vram_gb) VALUES
    ('1x RTX 3090/4090 (24GB)', 24.0),
    ('1x A6000 / L40S (48GB)', 48.0),
    ('1x A100/H100 (80GB)',    80.0)
ON CONFLICT (name) DO NOTHING;
