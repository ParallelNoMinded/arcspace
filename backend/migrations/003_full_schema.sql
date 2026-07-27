-- 003_full_schema.sql
-- Full schema redesign to match Excel "Таблица трудозатрат"
-- Run this in Supabase SQL editor.
-- WARNING: drops and recreates tables. Data in normative_tasks will be lost.

BEGIN;

DROP TABLE IF EXISTS task_scaling_coefficients CASCADE;
DROP TABLE IF EXISTS task_dod_items CASCADE;
DROP TABLE IF EXISTS task_dor_items CASCADE;
DROP TABLE IF EXISTS task_bdd_scenarios CASCADE;
DROP TABLE IF EXISTS task_recipes CASCADE;
DROP TABLE IF EXISTS task_guardrails CASCADE;
DROP TABLE IF EXISTS normative_tasks CASCADE;
DROP TABLE IF EXISTS difficulty_levels CASCADE;
DROP TABLE IF EXISTS categories CASCADE;
DROP TABLE IF EXISTS domains CASCADE;

-- =============================================
-- 1. Reference tables
-- =============================================

CREATE TABLE difficulty_levels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT UNIQUE NOT NULL,
    sort_order INT NOT NULL
);

INSERT INTO difficulty_levels (name, sort_order) VALUES
    ('Базовый', 1),
    ('С опциями', 2),
    ('Продвинутый', 3);

CREATE TABLE categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT UNIQUE NOT NULL,
    parent_id UUID REFERENCES categories(id) ON DELETE SET NULL
);

-- =============================================
-- 2. Main task table
-- =============================================

CREATE TABLE normative_tasks (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    category_id UUID NOT NULL REFERENCES categories(id),
    difficulty_level_id UUID NOT NULL REFERENCES difficulty_levels(id),
    base_hours FLOAT NOT NULL DEFAULT 0,
    dor TEXT NOT NULL DEFAULT '',
    dod TEXT NOT NULL DEFAULT '',
    risks_blockers TEXT NOT NULL DEFAULT '',
    scale_description TEXT NOT NULL DEFAULT '',
    support_hours_monthly FLOAT NOT NULL DEFAULT 0,
    sheet_name TEXT NOT NULL DEFAULT ''
);

-- =============================================
-- 3. Related data tables
-- =============================================

CREATE TABLE task_dod_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id TEXT NOT NULL REFERENCES normative_tasks(id) ON DELETE CASCADE,
    item_number INT NOT NULL,
    description TEXT NOT NULL
);

CREATE INDEX idx_task_dod_items_task_id ON task_dod_items(task_id);

CREATE TABLE task_dor_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id TEXT NOT NULL REFERENCES normative_tasks(id) ON DELETE CASCADE,
    item_number INT NOT NULL,
    description TEXT NOT NULL
);

CREATE INDEX idx_task_dor_items_task_id ON task_dor_items(task_id);

CREATE TABLE task_scaling_coefficients (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id TEXT NOT NULL REFERENCES normative_tasks(id) ON DELETE CASCADE,
    multiplier FLOAT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    sort_order INT NOT NULL
);

CREATE INDEX idx_task_scaling_coeffs_task_id ON task_scaling_coefficients(task_id);

COMMIT;
