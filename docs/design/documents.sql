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

CREATE TABLE document_folders (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id),
    parent_id TEXT REFERENCES document_folders(id) DEFERRABLE INITIALLY DEFERRED,
    name TEXT NOT NULL,
    position INTEGER NOT NULL
);
CREATE INDEX document_tree ON document_folders(project_id, parent_id, position);

-- 标题和正文只写入版本表，目录、排序和收藏独立于内容版本。
CREATE TABLE documents (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id),
    folder_id TEXT REFERENCES document_folders(id) ON DELETE SET NULL,
    version INTEGER NOT NULL,
    position INTEGER NOT NULL,
    favorite INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER,
    FOREIGN KEY (id, version) REFERENCES document_versions(document_id, version)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX documents_tree ON documents(project_id, deleted_at, folder_id, position);

-- 运行编号是来源信息，清理运行日志后仍保留。
CREATE TABLE document_versions (
    document_id TEXT NOT NULL REFERENCES documents(id),
    version INTEGER NOT NULL,
    title TEXT NOT NULL,
    content TEXT NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('user', 'blueprint')),
    run_id TEXT,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (document_id, version)
);
CREATE TABLE document_tasks (
    document_id TEXT NOT NULL REFERENCES documents(id),
    task_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
    PRIMARY KEY (document_id, task_id)
);
CREATE INDEX task_documents ON document_tasks(task_id, document_id);
