CREATE TABLE IF NOT EXISTS task_workspaces (
    task_id INTEGER PRIMARY KEY,
    project_id TEXT NOT NULL,
    directory TEXT NOT NULL UNIQUE,
    root TEXT NOT NULL,
    branch TEXT NOT NULL,
    target TEXT NOT NULL,
    base TEXT NOT NULL,
    review TEXT NOT NULL DEFAULT '',
    previous TEXT NOT NULL DEFAULT '',
    merged TEXT NOT NULL DEFAULT ''
);
