-- 0001_init.sql
-- Initial schema for Project Center (SQLite).
-- Tables: projects, agents, project_agents, requirements, tasks,
-- task_dependencies, messages, bugs, reviews, test_plans, test_reports,
-- artifacts, api_tokens, events, executions.
-- The schema_migrations table itself is created by the migration runner.

CREATE TABLE IF NOT EXISTS projects (
    id                 TEXT PRIMARY KEY,
    name               TEXT NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT 'created',
    repository_url     TEXT NOT NULL DEFAULT '',
    repository_path    TEXT NOT NULL DEFAULT '',
    working_directory  TEXT NOT NULL DEFAULT '',
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_projects_status ON projects (status);
CREATE INDEX IF NOT EXISTS idx_projects_name ON projects (name);

CREATE TABLE IF NOT EXISTS agents (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    role          TEXT NOT NULL,
    description   TEXT NOT NULL DEFAULT '',
    runtime_type  TEXT NOT NULL DEFAULT '',
    endpoint      TEXT NOT NULL DEFAULT '',
    capabilities  TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'offline',
    last_seen_at  TEXT,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_agents_status ON agents (status);
CREATE INDEX IF NOT EXISTS idx_agents_role ON agents (role);

CREATE TABLE IF NOT EXISTS project_agents (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    agent_id   TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (project_id, agent_id)
);
CREATE INDEX IF NOT EXISTS idx_project_agents_agent ON project_agents (agent_id);

CREATE TABLE IF NOT EXISTS requirements (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL,
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'draft',
    priority    TEXT NOT NULL DEFAULT 'normal',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_requirements_project ON requirements (project_id, status);

CREATE TABLE IF NOT EXISTS tasks (
    id                TEXT PRIMARY KEY,
    project_id        TEXT NOT NULL,
    parent_task_id    TEXT,
    title             TEXT NOT NULL,
    description       TEXT NOT NULL DEFAULT '',
    task_type         TEXT NOT NULL,
    priority          TEXT NOT NULL,
    status            TEXT NOT NULL,
    assigned_agent_id TEXT,
    created_by        TEXT,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL,
    started_at        TEXT,
    completed_at      TEXT,
    deadline          TEXT,
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_tasks_project ON tasks (project_id, status);
CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks (status);
CREATE INDEX IF NOT EXISTS idx_tasks_assigned ON tasks (assigned_agent_id);

CREATE TABLE IF NOT EXISTS task_dependencies (
    id                  TEXT PRIMARY KEY,
    task_id             TEXT NOT NULL,
    depends_on_task_id  TEXT NOT NULL,
    created_at          TEXT NOT NULL,
    FOREIGN KEY (task_id) REFERENCES tasks (id) ON DELETE CASCADE,
    FOREIGN KEY (depends_on_task_id) REFERENCES tasks (id) ON DELETE CASCADE,
    UNIQUE (task_id, depends_on_task_id)
);
CREATE INDEX IF NOT EXISTS idx_task_dependencies_task ON task_dependencies (task_id);

CREATE TABLE IF NOT EXISTS messages (
    id               TEXT PRIMARY KEY,
    project_id       TEXT NOT NULL,
    sender_agent_id  TEXT NOT NULL,
    receiver_agent_id TEXT NOT NULL,
    task_id          TEXT,
    message_type     TEXT NOT NULL,
    content          TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    read_at          TEXT,
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_messages_project ON messages (project_id, created_at);
CREATE INDEX IF NOT EXISTS idx_messages_receiver ON messages (receiver_agent_id);
CREATE INDEX IF NOT EXISTS idx_messages_task ON messages (task_id);

CREATE TABLE IF NOT EXISTS bugs (
    id                    TEXT PRIMARY KEY,
    project_id            TEXT NOT NULL,
    task_id               TEXT,
    title                 TEXT NOT NULL,
    description           TEXT NOT NULL DEFAULT '',
    severity              TEXT NOT NULL,
    priority              TEXT NOT NULL,
    status                TEXT NOT NULL,
    reporter_agent_id     TEXT,
    assigned_agent_id     TEXT,
    reproduction_steps    TEXT NOT NULL DEFAULT '',
    expected_result       TEXT NOT NULL DEFAULT '',
    actual_result         TEXT NOT NULL DEFAULT '',
    environment           TEXT NOT NULL DEFAULT '',
    created_at            TEXT NOT NULL,
    updated_at            TEXT NOT NULL,
    resolved_at           TEXT,
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
    FOREIGN KEY (task_id) REFERENCES tasks (id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_bugs_project ON bugs (project_id, status);

CREATE TABLE IF NOT EXISTS reviews (
    id               TEXT PRIMARY KEY,
    project_id       TEXT NOT NULL,
    task_id          TEXT,
    reviewer_agent_id TEXT,
    status           TEXT NOT NULL,
    commit_hash      TEXT NOT NULL DEFAULT '',
    summary          TEXT NOT NULL DEFAULT '',
    findings         TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
    FOREIGN KEY (task_id) REFERENCES tasks (id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_reviews_project ON reviews (project_id, status);

CREATE TABLE IF NOT EXISTS test_plans (
    id           TEXT PRIMARY KEY,
    project_id   TEXT NOT NULL,
    task_id      TEXT,
    tester_agent_id TEXT,
    test_type    TEXT NOT NULL,
    title        TEXT NOT NULL DEFAULT '',
    description  TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'pending',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_test_plans_project ON test_plans (project_id, status);

CREATE TABLE IF NOT EXISTS test_reports (
    id              TEXT PRIMARY KEY,
    project_id      TEXT NOT NULL,
    task_id         TEXT,
    tester_agent_id TEXT,
    test_type       TEXT NOT NULL,
    status          TEXT NOT NULL,
    summary         TEXT NOT NULL DEFAULT '',
    environment     TEXT NOT NULL DEFAULT '',
    started_at      TEXT,
    finished_at     TEXT,
    created_at      TEXT NOT NULL,
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_test_reports_project ON test_reports (project_id, status);

CREATE TABLE IF NOT EXISTS artifacts (
    id             TEXT PRIMARY KEY,
    project_id     TEXT,
    test_report_id TEXT,
    bug_id         TEXT,
    task_id        TEXT,
    artifact_type  TEXT NOT NULL DEFAULT 'OTHER',
    filename       TEXT NOT NULL,
    stored_path    TEXT NOT NULL,
    size_bytes     INTEGER NOT NULL DEFAULT 0,
    content_type   TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_artifacts_report ON artifacts (test_report_id);
CREATE INDEX IF NOT EXISTS idx_artifacts_bug ON artifacts (bug_id);
CREATE INDEX IF NOT EXISTS idx_artifacts_project ON artifacts (project_id);

CREATE TABLE IF NOT EXISTS api_tokens (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL,
    token_prefix TEXT NOT NULL DEFAULT '',
    permissions TEXT NOT NULL DEFAULT 'PROJECT_READ',
    agent_id     TEXT,
    project_id   TEXT,
    enabled      INTEGER NOT NULL DEFAULT 1,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    FOREIGN KEY (agent_id) REFERENCES agents (id) ON DELETE CASCADE,
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_api_tokens_enabled ON api_tokens (enabled);

CREATE TABLE IF NOT EXISTS events (
    id             TEXT PRIMARY KEY,
    project_id     TEXT,
    event_type     TEXT NOT NULL,
    aggregate_type TEXT NOT NULL DEFAULT 'TASK',
    aggregate_id   TEXT,
    payload        TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    processed_at   TEXT,
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_events_project ON events (project_id, created_at);
CREATE INDEX IF NOT EXISTS idx_events_type ON events (event_type);
CREATE INDEX IF NOT EXISTS idx_events_processed ON events (processed_at);

CREATE TABLE IF NOT EXISTS executions (
    id                 TEXT PRIMARY KEY,
    project_id         TEXT,
    task_id            TEXT,
    agent_id           TEXT,
    executor_type      TEXT NOT NULL,
    command            TEXT NOT NULL DEFAULT '',
    working_directory  TEXT NOT NULL DEFAULT '',
    env                TEXT NOT NULL DEFAULT '[]',
    status             TEXT NOT NULL,
    started_at         TEXT,
    finished_at        TEXT,
    exit_code          INTEGER,
    stdout_path        TEXT,
    stderr_path        TEXT,
    error_message      TEXT NOT NULL DEFAULT '',
    created_at         TEXT NOT NULL,
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_executions_status ON executions (status);
CREATE INDEX IF NOT EXISTS idx_executions_task ON executions (task_id);
