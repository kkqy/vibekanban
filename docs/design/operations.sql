ALTER TABLE operations ADD COLUMN outputs_json TEXT NOT NULL DEFAULT '[]';

CREATE TABLE external_apps (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    enabled INTEGER NOT NULL,
    token_hash BLOB NOT NULL UNIQUE,
    created_at INTEGER NOT NULL
);

-- 操作复制和项目导入只携带参数与结果定义，不复制授权。
CREATE TABLE operation_access (
    operation_id TEXT PRIMARY KEY REFERENCES operations(id),
    api_key TEXT UNIQUE,
    enabled INTEGER NOT NULL,
    blueprint_id TEXT NOT NULL,
    entry_id TEXT NOT NULL
);
CREATE TABLE operation_grants (
    operation_id TEXT NOT NULL REFERENCES operation_access(operation_id),
    app_id TEXT NOT NULL REFERENCES external_apps(id),
    PRIMARY KEY (operation_id, app_id)
);
CREATE INDEX grants_by_app ON operation_grants(app_id, operation_id);

-- 复用事件编号作为调用编号。执行历史清理后，调用结果和产物仍可查询。
CREATE TABLE operation_calls (
    event_id TEXT PRIMARY KEY,
    run_id TEXT NOT NULL UNIQUE,
    project_id TEXT NOT NULL REFERENCES projects(id),
    operation_id TEXT NOT NULL REFERENCES operations(id),
    operation_name TEXT NOT NULL,
    blueprint_id TEXT NOT NULL,
    version INTEGER NOT NULL,
    source TEXT NOT NULL,
    app_id TEXT REFERENCES external_apps(id),
    app_name TEXT NOT NULL,
    external_id TEXT NOT NULL,
    idempotency_key TEXT,
    request_hash BLOB,
    progress_json TEXT,
    result_json TEXT,
    files_json TEXT,
    error_json TEXT,
    finished_status TEXT,
    task_ids_json TEXT,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    UNIQUE (app_id, operation_id, idempotency_key)
);
CREATE INDEX calls_by_project ON operation_calls(project_id, created_at DESC, event_id DESC);
