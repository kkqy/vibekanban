-- v6 项目并发、任务内容版本与事件链。旧事件沿已有父执行关系补齐来源。
ALTER TABLE projects ADD COLUMN concurrency INTEGER NOT NULL DEFAULT 0;
ALTER TABLE cards ADD COLUMN content_version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE trigger_events ADD COLUMN root_id TEXT NOT NULL DEFAULT '';
ALTER TABLE trigger_events ADD COLUMN depth INTEGER NOT NULL DEFAULT 0;
WITH RECURSIVE ancestry(id,root,level) AS (
    SELECT id,id,0 FROM trigger_events WHERE parent_run_id IS NULL
    UNION ALL
    SELECT child.id,a.root,a.level+1 FROM ancestry a
    JOIN runs r ON r.event_id=a.id JOIN trigger_events child ON child.parent_run_id=r.id
)
UPDATE trigger_events SET root_id=a.root,depth=a.level FROM ancestry a WHERE trigger_events.id=a.id;
CREATE INDEX events_root ON trigger_events(root_id);
CREATE INDEX steps_finished ON steps(finished_at) WHERE finished_at IS NOT NULL;
