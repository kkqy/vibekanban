package board

import (
	"errors"
	"time"
)

const monitorPageSize = 50

type MonitoredStep struct {
	State         string `json:"state"`
	ProjectID     string `json:"projectId"`
	ProjectName   string `json:"projectName"`
	BlueprintID   string `json:"blueprintId"`
	BlueprintName string `json:"blueprintName"`
	Version       int    `json:"version"`
	RunID         string `json:"runId"`
	StepID        int64  `json:"stepId"`
	NodeID        string `json:"nodeId"`
	Label         string `json:"label"`
	Kind          string `json:"kind"`
	TaskID        int64  `json:"taskId,omitempty"`
	TaskTitle     string `json:"taskTitle,omitempty"`
	Reason        string `json:"reason,omitempty"`
	At            string `json:"at"`
}

type ClientUsage struct {
	Provider    string `json:"provider"`
	Calls       int64  `json:"calls"`
	DurationMS  int64  `json:"durationMs"`
	UsageCalls  int64  `json:"usageCalls"`
	TotalTokens *int64 `json:"totalTokens,omitempty"`
}

type Monitor struct {
	Counts map[string]int  `json:"counts"`
	Steps  []MonitoredStep `json:"steps"`
	Usage  []ClientUsage   `json:"usage"`
	Total  int             `json:"total"`
	Offset int             `json:"offset"`
	Limit  int             `json:"limit"`
}

// 同一会话被占用时，节点已开始取参，但已让出代理名额，仍算排队。
// 统计失败步骤而非最终失败的执行，保留被失败分支处理掉的受阻原因。
const monitorActivity = `WITH activity AS (
 SELECT s.id, CASE
 WHEN s.phase='ready' OR (s.phase='evaluating' AND s.id IN (SELECT value FROM json_each(?3))) THEN 'queued'
 WHEN s.phase='waiting' OR (s.phase='calling' AND EXISTS (SELECT 1 FROM interactions i WHERE i.step_id=s.id AND i.state='pending')) THEN 'waiting'
 WHEN s.phase IN ('evaluating','calling') THEN 'running'
 WHEN json_extract(s.error_json,'$.code')='agent_blocked' THEN 'blocked'
 ELSE 'failed' END AS state
 FROM steps s JOIN runs r ON r.id=s.run_id JOIN blueprints b ON b.id=r.blueprint_id
 WHERE (?1='' OR b.project_id=?1) AND (s.phase IN ('ready','evaluating','calling','waiting')
 OR (s.finished_at>=?2 AND s.phase IN ('failed','interrupted')))
) `

func (b *Board) Monitor(pid, state string, offset int) (Monitor, error) {
	m := Monitor{Counts: map[string]int{"running": 0, "queued": 0, "waiting": 0, "blocked": 0, "failed": 0},
		Offset: offset, Limit: monitorPageSize}
	if _, ok := m.Counts[state]; state != "" && !ok || offset < 0 {
		return m, errors.New("无效的监控状态或分页位置")
	}
	var parked []int64
	b.mu.Lock()
	for id, call := range b.active {
		if call.wait != nil {
			parked = append(parked, id)
		}
	}
	b.mu.Unlock()
	tx, err := b.db.Begin()
	if err != nil {
		return m, err
	}
	defer tx.Rollback()
	since := time.Now().Add(-24 * time.Hour).UnixMilli()
	waiting := encode(parked)
	rows, err := tx.Query(monitorActivity+"SELECT state,count(*) FROM activity GROUP BY state", pid, since, waiting)
	if err != nil {
		return m, err
	}
	for rows.Next() {
		var key string
		var n int
		if err := rows.Scan(&key, &n); err != nil {
			rows.Close()
			return m, err
		}
		m.Counts[key] = n
		if state == "" || key == state {
			m.Total += n
		}
	}
	if err := rows.Err(); err != nil {
		return m, err
	}
	m.Steps, err = collect(tx, monitorActivity+`
	 SELECT a.state,b.project_id,p.name,b.id,b.name,r.version,r.id,s.id,s.node_id,
	        coalesce(e.task_id,0),coalesce(c.title,''),coalesce(json_extract(s.error_json,'$.message'),''),
	        coalesce(s.finished_at,s.started_at,s.created_at)
	 FROM activity a JOIN steps s ON s.id=a.id JOIN runs r ON r.id=s.run_id
	 JOIN blueprints b ON b.id=r.blueprint_id JOIN projects p ON p.id=b.project_id
	 JOIN trigger_events e ON e.id=r.event_id LEFT JOIN cards c ON c.id=e.task_id
	 WHERE (?4='' OR a.state=?4)
	 ORDER BY s.finished_at IS NOT NULL, s.id DESC LIMIT ?5 OFFSET ?6`, func(row scanner) (MonitoredStep, error) {
		var step MonitoredStep
		var at int64
		err := row.Scan(&step.State, &step.ProjectID, &step.ProjectName, &step.BlueprintID, &step.BlueprintName, &step.Version,
			&step.RunID, &step.StepID, &step.NodeID, &step.TaskID, &step.TaskTitle, &step.Reason, &at)
		step.At = stamp(at)
		return step, err
	}, pid, since, waiting, state, m.Limit, offset)
	if err != nil {
		return m, err
	}
	for i := range m.Steps {
		s := &m.Steps[i]
		plan, err := b.plan(tx, s.BlueprintID, s.Version)
		if err != nil {
			return m, err
		}
		s.Label, s.Kind = plan.Label(s.NodeID), plan.Nodes[s.NodeID].Kind
	}
	// 一次步骤可包含多次自动修正。仅按已结束步骤的实际调用报告累计，不把缺失用量当成零。
	m.Usage, err = collect(tx, `SELECT json_extract(s.call_json,'$.requested.agent.provider'),
	 sum(json_extract(s.call_json,'$.reported.calls')),sum(json_extract(s.call_json,'$.reported.durationMs')),
	 coalesce(sum(json_extract(s.call_json,'$.reported.usageCalls')),0),
	 sum(json_extract(s.call_json,'$.reported.usage.totalTokens'))
	 FROM steps s JOIN runs r ON r.id=s.run_id JOIN blueprints b ON b.id=r.blueprint_id
	 WHERE s.finished_at>=? AND s.call_json IS NOT NULL AND (?='' OR b.project_id=?)
	 AND json_extract(s.call_json,'$.reported.calls') IS NOT NULL GROUP BY 1 ORDER BY 2 DESC,1`, func(row scanner) (ClientUsage, error) {
		var c ClientUsage
		err := row.Scan(&c.Provider, &c.Calls, &c.DurationMS, &c.UsageCalls, &c.TotalTokens)
		return c, err
	}, since, pid, pid)
	return m, err
}
