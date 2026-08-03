-- 005_agent_thread_config.sql
-- Per-user agent threads with connection config (provider/model/MCP/skills/claude.md/projects).
-- Run this in Supabase SQL editor.

BEGIN;

ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS title TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS user_id TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS provider TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS model TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS skill_names JSONB NOT NULL DEFAULT '[]';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS mcp_names JSONB NOT NULL DEFAULT '[]';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS claude_md_paths JSONB NOT NULL DEFAULT '[]';
ALTER TABLE agent_sessions ADD COLUMN IF NOT EXISTS project_ids JSONB NOT NULL DEFAULT '[]';

CREATE INDEX IF NOT EXISTS idx_agent_sessions_user_id ON agent_sessions(user_id);

COMMIT;
