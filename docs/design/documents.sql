-- v7 将操作目标扩展到文档。重建时保留原表名和操作 ID，
-- 让 trigger_events 的外键在所有操作写回后再检查。
PRAGMA defer_foreign_keys=ON;
CREATE TEMP TABLE old_operations AS SELECT * FROM operations;
DROP TABLE operations;
CREATE TABLE operations (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id),
    name TEXT NOT NULL,
    target TEXT NOT NULL CHECK (target IN ('project', 'task', 'document')),
    builtin_key TEXT,
    pinned INTEGER NOT NULL DEFAULT 0,
    params_json TEXT NOT NULL,
    UNIQUE(project_id, builtin_key)
);
INSERT INTO operations SELECT * FROM old_operations;
DROP TABLE old_operations;
CREATE INDEX operations_menu ON operations(project_id, target, pinned);
