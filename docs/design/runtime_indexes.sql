-- v8 运行状态只统计未结束的步骤。清理历史时，按外键查找子事件和重试记录。
CREATE INDEX steps_live ON steps(run_id) WHERE finished_at IS NULL;
CREATE INDEX events_parent_step ON trigger_events(parent_step_id) WHERE parent_step_id IS NOT NULL;
CREATE INDEX runs_retry ON runs(retry_of) WHERE retry_of IS NOT NULL;
