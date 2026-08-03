-- 008_wbs_restructure.sql
-- Complete WBS restructure: Project → Phase → Epic → Story → Task
-- with roles, cost calculations, ordering, and AI quality gates.
-- WARNING: Drops existing wbs_* tables. Data will be lost.
-- Run this in Supabase SQL editor.

BEGIN;

DROP TABLE IF EXISTS wbs_tasks CASCADE;
DROP TABLE IF EXISTS wbs_stories CASCADE;
DROP TABLE IF EXISTS wbs_epics CASCADE;
DROP TABLE IF EXISTS wbs_phases CASCADE;
DROP TABLE IF EXISTS wbs_projects CASCADE;
DROP TABLE IF EXISTS wbs_roles CASCADE;

-- =========================================================================
-- 1. Roles (reference table, seeded from normative task categories)
-- =========================================================================
CREATE TABLE wbs_roles (
    id TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    slug TEXT UNIQUE,
    name TEXT NOT NULL UNIQUE,
    label_ru TEXT,
    default_rate NUMERIC(10,2) NOT NULL DEFAULT 3000,
    unit TEXT DEFAULT 'hour',
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now()
);

-- =========================================================================
-- 2. Projects (WBS context grouping)
-- =========================================================================
CREATE TABLE wbs_projects (
    id TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    name TEXT NOT NULL,
    client_name TEXT DEFAULT '',
    description TEXT DEFAULT '',
    status TEXT DEFAULT 'draft',
    currency TEXT DEFAULT 'RUB',
    pm_percentage FLOAT DEFAULT 0,
    tl_percentage FLOAT DEFAULT 0,
    comm_percentage FLOAT DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now()
);

-- =========================================================================
-- 3. Phases (replaces hardcoded MandatoryEpics)
-- =========================================================================
CREATE TABLE wbs_phases (
    id TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    project_id TEXT NOT NULL REFERENCES wbs_projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT DEFAULT '',
    order_index INT DEFAULT 0,
    start_date TIMESTAMPTZ,
    end_date TIMESTAMPTZ,
    is_mandatory BOOLEAN DEFAULT false,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now()
);
CREATE INDEX idx_wbs_phases_project ON wbs_phases(project_id, order_index);

-- =========================================================================
-- 4. Epics
-- =========================================================================
CREATE TABLE wbs_epics (
    id TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    phase_id TEXT NOT NULL REFERENCES wbs_phases(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL REFERENCES wbs_projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL DEFAULT '',
    objective TEXT DEFAULT '',
    order_index INT DEFAULT 0,
    business_value INT DEFAULT 0,
    assumptions TEXT DEFAULT '',
    acceptance_criteria JSONB DEFAULT '[]',
    priority TEXT DEFAULT 'medium',
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now()
);
CREATE INDEX idx_wbs_epics_phase ON wbs_epics(phase_id, order_index);
CREATE INDEX idx_wbs_epics_project ON wbs_epics(project_id);

-- =========================================================================
-- 5. Stories (User Stories)
-- =========================================================================
CREATE TABLE wbs_stories (
    id TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    epic_id TEXT NOT NULL REFERENCES wbs_epics(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL REFERENCES wbs_projects(id) ON DELETE CASCADE,
    role TEXT DEFAULT '',
    goal TEXT DEFAULT '',
    benefit TEXT DEFAULT '',
    order_index INT DEFAULT 0,
    acceptance_criteria JSONB DEFAULT '[]',
    complexity_label TEXT,
    tech_mapping JSONB DEFAULT '[]',
    constraints TEXT DEFAULT '',
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now()
);
CREATE INDEX idx_wbs_stories_epic ON wbs_stories(epic_id, order_index);
CREATE INDEX idx_wbs_stories_project ON wbs_stories(project_id);

-- =========================================================================
-- 6. Tasks
-- =========================================================================
CREATE TABLE wbs_tasks (
    id TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    story_id TEXT REFERENCES wbs_stories(id) ON DELETE CASCADE,
    epic_id TEXT NOT NULL REFERENCES wbs_epics(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL REFERENCES wbs_projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL DEFAULT '',
    category TEXT DEFAULT '',
    difficulty TEXT DEFAULT '',
    estimated_hours FLOAT DEFAULT 4,
    role_id TEXT REFERENCES wbs_roles(id),
    risk_multiplier FLOAT DEFAULT 1.0,
    daily_hours FLOAT DEFAULT 8,
    custom_rate NUMERIC(10,2),
    order_index INT DEFAULT 0,
    norm_id TEXT DEFAULT '',
    is_new BOOLEAN DEFAULT false,
    dor JSONB DEFAULT '[]',
    dod JSONB DEFAULT '[]',
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now()
);
CREATE INDEX idx_wbs_tasks_story ON wbs_tasks(story_id, order_index);
CREATE INDEX idx_wbs_tasks_epic ON wbs_tasks(epic_id);
CREATE INDEX idx_wbs_tasks_project ON wbs_tasks(project_id);

-- =========================================================================
-- 7. Seed roles (from normative catalog categories + PM/TL/QA)
-- =========================================================================
INSERT INTO wbs_roles (slug, name, label_ru, default_rate) VALUES
    ('backend', 'Backend Developer', 'Бэкенд-разработчик', 3500),
    ('frontend', 'Frontend Developer', 'Фронтенд-разработчик', 3500),
    ('devops', 'DevOps Engineer', 'DevOps-инженер', 4000),
    ('data', 'Data Engineer', 'Data-инженер', 4500),
    ('security', 'Security Engineer', 'Security-инженер', 4500),
    ('integration', 'Integration Developer', 'Интеграционный разработчик', 3800),
    ('qa', 'QA Engineer', 'QA-инженер', 3000),
    ('pm', 'Product Manager', 'Продакт-менеджер', 5000),
    ('tl', 'Team Lead', 'Тимлид', 5500),
    ('designer', 'UI/UX Designer', 'UI/UX-дизайнер', 3500),
    ('analyst', 'System Analyst', 'Системный аналитик', 3500),
    ('architect', 'Software Architect', 'Архитектор ПО', 5500)
ON CONFLICT (name) DO NOTHING;

COMMIT;
