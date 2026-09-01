-- 009_analysis_jobs_trace_id.sql — идемпотентная аддитивная миграция.
-- Добавляет в analysis_jobs колонку trace_id: OTel trace последней попытки
-- выполнения job (переход «job → трейс» из UI мониторинга).
ALTER TABLE analysis_jobs ADD COLUMN IF NOT EXISTS trace_id TEXT NOT NULL DEFAULT '';
