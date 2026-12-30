-- 模块启停不影响项目文档及历史版本，沿用 v7 的表结构。
CREATE TABLE IF NOT EXISTS document_folders (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id),
    parent_id TEXT REFERENCES document_folders(id) DEFERRABLE INITIALLY DEFERRED,
    name TEXT NOT NULL,
    position INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS document_tree ON document_folders(project_id, parent_id, position);

-- 标题和正文只写入版本表，目录、排序和收藏独立于内容版本。
CREATE TABLE IF NOT EXISTS documents (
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
CREATE INDEX IF NOT EXISTS documents_tree ON documents(project_id, deleted_at, folder_id, position);

-- 运行编号是来源信息，清理运行日志后仍保留。
CREATE TABLE IF NOT EXISTS document_versions (
    document_id TEXT NOT NULL REFERENCES documents(id),
    version INTEGER NOT NULL,
    title TEXT NOT NULL,
    content TEXT NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('user', 'blueprint')),
    run_id TEXT,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (document_id, version)
);
CREATE TABLE IF NOT EXISTS document_tasks (
    document_id TEXT NOT NULL REFERENCES documents(id),
    task_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
    PRIMARY KEY (document_id, task_id)
);
CREATE INDEX IF NOT EXISTS task_documents ON document_tasks(task_id, document_id);
