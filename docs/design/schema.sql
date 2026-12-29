-- VibeKanban 基础结构 v4，依次应用 sessions.sql（v5）、automation.sql（v6）、documents.sql（v7）和 runtime_indexes.sql（v8）。
-- 由迁移调用方在同一事务内执行建表、搬迁和 user_version 更新。
-- 连接打开时在事务外启用 foreign_keys 和 WAL。旧 tasks、events 仅供历史读取。
-- 时间为 UTC 毫秒。表外生成的不透明 ID 使用 TEXT，任务、步骤和日志使用递增整数。
CREATE TABLE IF NOT EXISTS extensions (
    id TEXT PRIMARY KEY,
    body TEXT NOT NULL
);

CREATE TABLE agent_profiles (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    value_json TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

-- 每个外部客户端独立选择启动方案。只保存配置引用。
CREATE TABLE agent_launches (
    provider TEXT PRIMARY KEY,
    settings_json TEXT NOT NULL
);

-- 供应商共用协议、接口和模型目录，按需保存客户端例外。未绑定时沿用客户端原生配置。
CREATE TABLE suppliers (
    id TEXT PRIMARY KEY,
    body TEXT NOT NULL
);

CREATE TABLE agent_defaults (
    provider TEXT PRIMARY KEY,
    supplier_id TEXT NOT NULL REFERENCES suppliers(id)
);

CREATE TABLE projects (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    path TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    default_profile_id TEXT REFERENCES agent_profiles(id),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    commands_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE cards (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT NOT NULL REFERENCES projects(id),
    title TEXT NOT NULL,
    content TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('todo', 'doing', 'done')),
    position INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    completed_at INTEGER,
    archived_at INTEGER,
    CHECK ((status = 'done') = (completed_at IS NOT NULL))
);
CREATE INDEX cards_board ON cards(project_id, status, position, id);

-- 定义内的字段、参数和枚举成员有稳定 ID。基础结构的操作目标为 project 或 task，v7 重建操作表加入 document。
CREATE TABLE type_defs (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id),
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('struct', 'enum')),
    definition_json TEXT NOT NULL
);
CREATE TABLE operations (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id),
    name TEXT NOT NULL,
    target TEXT NOT NULL CHECK (target IN ('project', 'task')),
    builtin_key TEXT,
    pinned INTEGER NOT NULL DEFAULT 0,
    params_json TEXT NOT NULL,
    UNIQUE(project_id, builtin_key)
);
CREATE INDEX operations_menu ON operations(project_id, target, pinned);

-- 同一事务先写蓝图、再写首版。延迟检查两个版本指针。
CREATE TABLE blueprints (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id),
    name TEXT NOT NULL,
    enabled INTEGER NOT NULL,
    active_version INTEGER NOT NULL,
    saved_version INTEGER NOT NULL,
    FOREIGN KEY (id, active_version) REFERENCES blueprint_versions(blueprint_id, version)
        DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (id, saved_version) REFERENCES blueprint_versions(blueprint_id, version)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX blueprints_project ON blueprints(project_id, enabled);
CREATE TABLE blueprint_versions (
    blueprint_id TEXT NOT NULL REFERENCES blueprints(id),
    version INTEGER NOT NULL,
    graph_json TEXT NOT NULL,
    catalog_json TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (blueprint_id, version)
);
CREATE TABLE variable_values (
    blueprint_id TEXT NOT NULL REFERENCES blueprints(id),
    variable_id TEXT NOT NULL,
    value_json TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (blueprint_id, variable_id)
);

-- 每次发生各一行，任务删除后保留当时的 ID 和完整值。操作触发也可无匹配入口。
CREATE TABLE trigger_events (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id),
    kind TEXT NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('user', 'blueprint')),
    operation_id TEXT REFERENCES operations(id),
    task_id INTEGER,
    parent_run_id TEXT REFERENCES runs(id),
    parent_step_id INTEGER REFERENCES steps(id),
    payload_json TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX events_project_time ON trigger_events(project_id, created_at DESC, id DESC);
CREATE INDEX events_parent ON trigger_events(parent_run_id, parent_step_id);

CREATE TABLE runs (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES trigger_events(id),
    blueprint_id TEXT NOT NULL,
    version INTEGER NOT NULL,
    entry_id TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'waiting', 'completed', 'failed', 'stopped')),
    checkpoint_json TEXT NOT NULL,
    retry_of TEXT REFERENCES runs(id),
    retry_mode TEXT CHECK (retry_mode IN ('restart', 'resume')),
    created_at INTEGER NOT NULL,
    finished_at INTEGER,
    FOREIGN KEY (blueprint_id, version) REFERENCES blueprint_versions(blueprint_id, version)
);
CREATE INDEX runs_live ON runs(blueprint_id, status);
CREATE INDEX runs_event ON runs(event_id);
CREATE INDEX runs_history ON runs(created_at DESC, id DESC);
-- 触发任务与本次创建、编辑等涉及的任务均可回查。删除任务不删除运行历史。
CREATE TABLE run_tasks (
    run_id TEXT NOT NULL REFERENCES runs(id),
    task_id INTEGER NOT NULL,
    PRIMARY KEY (run_id, task_id)
);
CREATE INDEX run_tasks_card ON run_tasks(task_id, run_id);

-- 一次节点到达有一个步骤。context_json 含进入时的上游引用和遍历帧。
CREATE TABLE steps (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id TEXT NOT NULL REFERENCES runs(id),
    branch_id TEXT NOT NULL,
    node_id TEXT NOT NULL,
    input_port TEXT NOT NULL,
    phase TEXT NOT NULL CHECK (phase IN (
        'ready', 'evaluating', 'calling', 'waiting', 'succeeded', 'failed', 'interrupted', 'stopped'
    )),
    context_json TEXT NOT NULL,
    wake_at INTEGER,
    inputs_json TEXT,
    outputs_json TEXT,
    call_json TEXT,
    error_json TEXT,
    exit_port TEXT,
    created_at INTEGER NOT NULL,
    started_at INTEGER,
    finished_at INTEGER
);
CREATE INDEX steps_run ON steps(run_id, id);
CREATE INDEX steps_ready ON steps(phase, id);
CREATE INDEX steps_wake ON steps(wake_at) WHERE phase='waiting' AND wake_at IS NOT NULL;
CREATE TABLE interactions (
    id TEXT PRIMARY KEY,
    step_id INTEGER NOT NULL UNIQUE REFERENCES steps(id),
    state TEXT NOT NULL CHECK (state IN ('pending', 'submitted', 'cancelled', 'stopped')),
    prompt_json TEXT NOT NULL,
    answer_json TEXT,
    created_at INTEGER NOT NULL,
    answered_at INTEGER
);
CREATE INDEX interactions_pending ON interactions(state, created_at, id);
CREATE TABLE run_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    step_id INTEGER NOT NULL REFERENCES steps(id),
    kind TEXT NOT NULL,
    message TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX run_logs_step ON run_logs(step_id, id);
