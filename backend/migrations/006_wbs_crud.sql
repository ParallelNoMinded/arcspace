-- WBS CRUD tables for epics, stories, tasks

CREATE TABLE IF NOT EXISTS wbs_epics (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL DEFAULT '',
  description TEXT DEFAULT '',
  acceptance_criteria JSONB DEFAULT '[]',
  priority TEXT DEFAULT 'medium',
  created_at TIMESTAMPTZ DEFAULT now(),
  updated_at TIMESTAMPTZ DEFAULT now()
);

CREATE TABLE IF NOT EXISTS wbs_stories (
  id TEXT PRIMARY KEY,
  epic_id TEXT NOT NULL REFERENCES wbs_epics(id) ON DELETE CASCADE,
  role TEXT DEFAULT '',
  goal TEXT DEFAULT '',
  benefit TEXT DEFAULT '',
  tech_mapping JSONB DEFAULT '[]',
  created_at TIMESTAMPTZ DEFAULT now(),
  updated_at TIMESTAMPTZ DEFAULT now()
);

CREATE TABLE IF NOT EXISTS wbs_tasks (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL DEFAULT '',
  category TEXT DEFAULT '',
  difficulty TEXT DEFAULT '',
  base_hours INTEGER DEFAULT 4,
  norm_id TEXT DEFAULT '',
  story_id TEXT REFERENCES wbs_stories(id) ON DELETE SET NULL,
  epic_id TEXT REFERENCES wbs_epics(id) ON DELETE CASCADE,
  is_new BOOLEAN DEFAULT false,
  dor JSONB DEFAULT '[]',
  dod JSONB DEFAULT '[]',
  created_at TIMESTAMPTZ DEFAULT now(),
  updated_at TIMESTAMPTZ DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_wbs_stories_epic_id ON wbs_stories(epic_id);
CREATE INDEX IF NOT EXISTS idx_wbs_tasks_epic_id ON wbs_tasks(epic_id);
CREATE INDEX IF NOT EXISTS idx_wbs_tasks_story_id ON wbs_tasks(story_id);
