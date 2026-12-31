CREATE TABLE IF NOT EXISTS agent_call_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    step_id INTEGER NOT NULL REFERENCES steps(id) ON DELETE CASCADE,
    round INTEGER NOT NULL,
    kind TEXT NOT NULL,
    payload_json TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS agent_events_by_step ON agent_call_events(step_id,id);

CREATE TABLE IF NOT EXISTS agent_call_state (
    step_id INTEGER PRIMARY KEY REFERENCES steps(id) ON DELETE CASCADE,
    session_ref TEXT NOT NULL,
    round INTEGER NOT NULL,
    continuation_json TEXT
);
CREATE INDEX IF NOT EXISTS agent_session_calls ON agent_call_state(session_ref,step_id);

-- 模块启停不影响持久化数据。与早期看板 v1 至 v5 版本的表结构共用。
CREATE TABLE IF NOT EXISTS extensions (
    id TEXT PRIMARY KEY,
    body TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_profiles (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    value_json TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

-- 每个外部客户端独立选择启动方案。只保存配置引用。
CREATE TABLE IF NOT EXISTS agent_launches (
    provider TEXT PRIMARY KEY,
    settings_json TEXT NOT NULL
);

-- 供应商共用协议、接口和模型目录，按需保存客户端例外。未绑定时沿用客户端原生配置。
CREATE TABLE IF NOT EXISTS suppliers (
    id TEXT PRIMARY KEY,
    body TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_defaults (
    provider TEXT PRIMARY KEY,
    supplier_id TEXT NOT NULL REFERENCES suppliers(id)
);

-- v5 只保存续接所需的绑定。对话内容和压缩记录由外部客户端维护。
CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id),
    binding_json TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

-- 一个任务可按用途关联多段对话。移除关联不影响其他引用。
CREATE TABLE IF NOT EXISTS task_sessions (
    task_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    session_id TEXT NOT NULL REFERENCES sessions(id),
    PRIMARY KEY(task_id, name)
);
