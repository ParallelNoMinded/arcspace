-- Create supporting tables for recipe, bdd, dod, dor
-- Run this in Supabase SQL editor

CREATE TABLE IF NOT EXISTS task_dod_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL REFERENCES normative_tasks(id) ON DELETE CASCADE,
    item_number INT NOT NULL,
    description TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_task_dod_items_task_id ON task_dod_items(task_id);

CREATE TABLE IF NOT EXISTS task_dor_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL REFERENCES normative_tasks(id) ON DELETE CASCADE,
    item_number INT NOT NULL,
    description TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_task_dor_items_task_id ON task_dor_items(task_id);

-- Note: task_recipes and task_bdd_scenarios tables must already exist.
-- If not, create them:
-- CREATE TABLE IF NOT EXISTS task_recipes (
--     id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
--     task_id UUID NOT NULL REFERENCES normative_tasks(id) ON DELETE CASCADE,
--     step_number INT NOT NULL,
--     instruction TEXT NOT NULL
-- );
-- CREATE TABLE IF NOT EXISTS task_bdd_scenarios (
--     id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
--     task_id UUID NOT NULL REFERENCES normative_tasks(id) ON DELETE CASCADE,
--     scenario_title TEXT DEFAULT '',
--     given_clause TEXT DEFAULT '',
--     when_clause TEXT DEFAULT '',
--     then_clause TEXT DEFAULT ''
-- );
