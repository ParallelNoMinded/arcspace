-- 004_friction_config.sql
-- Enterprise Friction Matrix configuration storage.
-- Run this in Supabase SQL editor.

CREATE TABLE IF NOT EXISTS friction_config (
    id BIGSERIAL PRIMARY KEY,
    config_json JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Insert default config (all zeros / standard options)
INSERT INTO friction_config (config_json, updated_at)
VALUES ('{}'::jsonb, NOW());
