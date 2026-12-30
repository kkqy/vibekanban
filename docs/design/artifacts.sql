-- 运行和任务编号固定为发布时的来源，清理执行历史不影响产物。
CREATE TABLE artifacts (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id),
    run_id TEXT NOT NULL,
    task_ids_json TEXT NOT NULL,
    name TEXT NOT NULL,
    size INTEGER NOT NULL,
    sha256 TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX project_artifacts ON artifacts(project_id, created_at DESC, id DESC);
