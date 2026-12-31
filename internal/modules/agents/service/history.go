package service

import (
	"encoding/json/v2"
	"strings"
	"time"

	"github.com/kkqy/vibekanban/internal/modhost"
)

func stamp(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano) }

// 同一来源重新上报额度后，旧的中断原因仍在调用历史里，额度页只展示新的读数。
func (b *Agents) Quotas() ([]object, error) {
	return modhost.Collect(b.DB, `WITH reports AS (
 SELECT e.id,e.step_id,e.created_at,e.payload_json,
 json_extract(s.call_json,'$.requested.agent.provider') provider,
 coalesce(json_extract(s.call_json,'$.requested.supplier.name'),'原生配置') supplier,
 coalesce(json_extract(s.call_json,'$.requested.launch.name'),'默认方案') launch,
 json_extract(e.payload_json,'$.window') win
 FROM agent_call_events e JOIN steps s ON s.id=e.step_id WHERE e.kind IN ('quota','limit'))
 SELECT step_id,created_at,payload_json,provider,supplier,launch FROM reports
 WHERE id IN (SELECT max(id) FROM reports GROUP BY provider,supplier,launch,win)
 AND (win IS NOT NULL OR id IN (SELECT max(id) FROM reports GROUP BY provider,supplier,launch))
 ORDER BY id DESC`, func(row modhost.Scanner) (object, error) {
		var step, at int64
		var raw []byte
		var provider, supplier, launch string
		if err := row.Scan(&step, &at, &raw, &provider, &supplier, &launch); err != nil {
			return nil, err
		}
		var sample object
		if err := json.Unmarshal(raw, &sample); err != nil {
			return nil, err
		}
		sample["stepId"], sample["observedAt"], sample["provider"], sample["supplier"], sample["launch"] = step, stamp(at), provider, supplier, launch
		return sample, nil
	})
}

type AgentFilter struct {
	Project, Provider, Status, Session string
	Task, Before, Step                 int64
	Limit                              int
}

func (b *Agents) Calls(f AgentFilter, parked []int64) ([]object, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	// 历史和未启动的步骤尚无调用表记录，使用原图识别调用节点。
	return modhost.Collect(b.DB, `WITH calls AS (
 SELECT s.id,s.run_id,s.node_id,s.phase,s.created_at,s.started_at,s.finished_at,b.id blueprint,b.name flow,r.version,p.id project,p.name project_name,
 coalesce(json_extract(s.call_json,'$.requested.agent.provider'),'') provider,
 coalesce(json_extract(s.call_json,'$.requested.profileName'),'') profile,
 coalesce(json_extract(s.call_json,'$.requested.effectiveModel'),'') model,
 coalesce((SELECT id FROM sessions WHERE id=c.session_ref),json_extract(s.outputs_json,'$.session.id'),json_extract(s.call_json,'$.requested.session.id'),'') session, coalesce(c.round,0) round,
 coalesce(json_extract(s.error_json,'$.message'),'') reason,coalesce(i.id,'') request,
 CASE WHEN s.finished_at IS NOT NULL THEN s.phase WHEN i.id IS NOT NULL THEN 'waiting'
 WHEN s.phase='waiting' THEN 'delayed'
 WHEN s.phase='ready' OR s.id IN (SELECT value FROM json_each(?1)) THEN 'queued' ELSE 'running' END status,
 (SELECT max(e.id) FROM agent_call_events e WHERE e.step_id=s.id) last_id
 FROM steps s JOIN runs r ON r.id=s.run_id JOIN blueprints b ON b.id=r.blueprint_id JOIN projects p ON p.id=b.project_id
 LEFT JOIN agent_call_state c ON c.step_id=s.id LEFT JOIN interactions i ON i.step_id=s.id AND i.state='pending'
 WHERE (?2='' OR p.id=?2) AND (?3=0 OR s.id=?3) AND (?4=0 OR s.id<?4)
 AND (?5=0 OR EXISTS(SELECT 1 FROM run_tasks rt WHERE rt.run_id=r.id AND rt.task_id=?5))
 AND (?6='' OR coalesce(c.session_ref,json_extract(s.outputs_json,'$.session.id'),json_extract(s.call_json,'$.requested.session.id'))=?6)
 AND (c.step_id IS NOT NULL OR json_extract(s.call_json,'$.requested.agent.provider') IS NOT NULL OR EXISTS(
 SELECT 1 FROM blueprint_versions v,json_each(v.graph_json,'$.nodes') j WHERE v.blueprint_id=b.id AND v.version=r.version
 AND json_extract(j.value,'$.id')=s.node_id AND json_extract(j.value,'$.kind') IN ('agent.call','session.continue')))
 )
 SELECT a.id,a.run_id,a.node_id,a.phase,a.created_at,coalesce(a.started_at,0),coalesce(a.finished_at,0),a.blueprint,a.flow,a.version,a.project,a.project_name,a.provider,a.profile,a.model,a.session,a.round,a.reason,a.request,a.status,
 coalesce(e.kind,''),coalesce(e.created_at,a.started_at,a.created_at),coalesce(json_extract(e.payload_json,'$.tool'),''),
 (SELECT json_group_array(json_object('id',t.id,'title',t.title)) FROM run_tasks rt JOIN cards t ON t.id=rt.task_id WHERE rt.run_id=a.run_id)
 FROM calls a LEFT JOIN agent_call_events e ON e.id=a.last_id
 WHERE (?7='' OR a.provider=?7) AND (?8='' OR ?8=a.status OR (?8='active' AND a.finished_at IS NULL) OR (?8='history' AND a.finished_at IS NOT NULL))
 ORDER BY a.id DESC LIMIT ?9`, func(row modhost.Scanner) (object, error) {
		var id, created, start, end, updated int64
		var run, node, phase, blueprint, flow, pid, project, provider, profile, model, session, reason, request, status, last, tool string
		var version, round int
		var tasks []byte
		if err := row.Scan(&id, &run, &node, &phase, &created, &start, &end, &blueprint, &flow, &version, &pid, &project, &provider, &profile, &model, &session, &round, &reason, &request, &status, &last, &updated, &tool, &tasks); err != nil {
			return nil, err
		}
		var cards []object
		if err := json.Unmarshal(tasks, &cards); err != nil {
			return nil, err
		}
		val := object{
			"stepId": id, "runId": run, "nodeId": node, "phase": phase, "status": status,
			"blueprintId": blueprint, "blueprintName": flow, "version": version,
			"projectId": pid, "projectName": project, "tasks": cards,
			"provider": provider, "profile": profile, "model": model, "session": session,
			"round": round, "reason": reason, "requestId": request, "lastEvent": last, "lastTool": tool,
			"createdAt": stamp(created), "updatedAt": stamp(max(updated, end)),
		}
		if start > 0 {
			val["startedAt"] = stamp(start)
		}
		if end > 0 {
			val["finishedAt"] = stamp(end)
		}
		return val, nil
	}, modhost.Encode(parked), f.Project, f.Step, f.Before, f.Task, f.Session, f.Provider, f.Status, f.Limit)
}

func (b *Agents) Events(id, after int64, limit int) (object, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	items, err := modhost.Collect(b.DB, "SELECT id,round,kind,payload_json,created_at FROM agent_call_events WHERE step_id=? AND id>? ORDER BY id LIMIT ?", func(row modhost.Scanner) (object, error) {
		var key, ts int64
		var round int
		var kind string
		var raw []byte
		if err := row.Scan(&key, &round, &kind, &raw, &ts); err != nil {
			return nil, err
		}
		var payload object
		if err := json.Unmarshal(raw, &payload); err != nil {
			return nil, err
		}
		return object{"stepId": id, "id": key, "round": round, "kind": kind, "payload": payload, "createdAt": stamp(ts)}, nil
	}, id, after, limit+1)
	if err != nil {
		return nil, err
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	if len(items) > 0 {
		after = items[len(items)-1]["id"].(int64)
	}
	return object{"items": items, "nextAfter": after, "hasMore": more}, nil
}

// 交接只选取人能读到的消息，后续轮次的协议提示已包含在问答记录中。
func (b *Agents) HandoffMessages(id int64) (string, error) {
	// OpenCode 会把同一轮的同一条消息拆成多段，合并后才能识别最终结构化回复。
	rows, err := b.DB.Query(`SELECT kind,group_concat(json_extract(payload_json,'$.text'),'' ORDER BY id),
 (SELECT group_concat(json_extract(value,'$.label'),char(10)) FROM json_each(payload_json,'$.fields'))
 FROM agent_call_events WHERE step_id=? AND ((kind='round_started' AND round=1)
 OR kind IN ('question','answer','supplement','reply','message','limit','approval','decision'))
 GROUP BY round,kind,CASE WHEN kind='message' THEN coalesce(nullif(json_extract(payload_json,'$.id'),''),id) ELSE id END
 ORDER BY min(id)`, id)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	labels := map[string]string{
		"round_started": "初始任务", "question": "提问", "answer": "回答", "supplement": "补充",
		"approval": "原生请求", "decision": "用户决定", "limit": "中断原因", "message": "代理", "reply": "代理",
	}
	var text strings.Builder
	var previous string
	for rows.Next() {
		var kind, body string
		var fields *string
		if err := rows.Scan(&kind, &body, &fields); err != nil {
			return "", err
		}
		if fields != nil {
			body += "\n" + *fields
		}
		if kind == "message" || kind == "reply" {
			var reply replyEnvelope
			if json.Unmarshal([]byte(body), &reply, json.RejectUnknownMembers(true)) == nil && reply.Status != "" {
				body = reply.Summary
				if reply.Status != "needs_input" && reply.Reason != "" {
					body += "\n" + reply.Reason
				}
				if reply.Outputs.Kind() == '{' {
					body += "\n" + string(reply.Outputs)
				}
			}
		}
		body = strings.TrimSpace(body)
		line := labels[kind] + "：" + body
		if body != "" && line != previous {
			text.WriteString("\n" + line + "\n")
			previous = line
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if text.Len() == 0 {
		// 升级前的步骤只有初始输入和最终输出。
		var prompt, raw string
		err := b.DB.QueryRow(`SELECT coalesce(json_extract(call_json,'$.requested.prompt'),''),
 coalesce(json_extract(outputs_json,'$.raw'),'') FROM steps WHERE id=?`, id).Scan(&prompt, &raw)
		if err != nil {
			return "", err
		}
		if prompt != "" {
			text.WriteString("\n初始任务：" + prompt + "\n")
		}
		if raw != "" {
			text.WriteString("\n代理：" + raw + "\n")
		}
	}
	return text.String(), nil
}
