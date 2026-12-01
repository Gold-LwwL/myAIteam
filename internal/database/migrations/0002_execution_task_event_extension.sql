-- 0002_execution_task_event_extension.sql
-- Adds the fields needed to wire Task-Executor-Event into an execution
-- closed loop: task progress/assigned role, execution agent role, event actor
-- and dispatch-consumption fields, plus execution-by-task indexes.

-- Task: progress and assignment identity, plus acceptance criteria carried by tasks.
ALTER TABLE tasks ADD COLUMN progress INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN assigned_role TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN assigned_at TEXT;
ALTER TABLE tasks ADD COLUMN acceptance_criteria TEXT NOT NULL DEFAULT '';

-- Execution: record which agent role ran the process and whether the
-- dispatcher (automatic task execution) or a manual API call created it.
ALTER TABLE executions ADD COLUMN agent_role TEXT NOT NULL DEFAULT '';
ALTER TABLE executions ADD COLUMN origin TEXT NOT NULL DEFAULT 'manual';
CREATE INDEX IF NOT EXISTS idx_executions_task_status ON executions (task_id, status);

-- Event: full actor/dispatch fields so events can trace who/what/when/where,
-- and so the in-process Dispatcher can claim events for consumption.
ALTER TABLE events ADD COLUMN task_id TEXT;
ALTER TABLE events ADD COLUMN execution_id TEXT;
ALTER TABLE events ADD COLUMN agent_id TEXT;
ALTER TABLE events ADD COLUMN actor_type TEXT NOT NULL DEFAULT '';
ALTER TABLE events ADD COLUMN actor_id TEXT;
ALTER TABLE events ADD COLUMN dispatch_status TEXT NOT NULL DEFAULT 'pending';
ALTER TABLE events ADD COLUMN dispatch_attempts INTEGER NOT NULL DEFAULT 0;
ALTER TABLE events ADD COLUMN dispatch_started_at TEXT;
CREATE INDEX IF NOT EXISTS idx_events_type_dispatch ON events (event_type, dispatch_status);
CREATE INDEX IF NOT EXISTS idx_events_agent ON events (agent_id);
