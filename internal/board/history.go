package board

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
)

type Card struct {
	Task       Task     `json:"task"`
	ActiveRuns []Run    `json:"activeRuns"`
	Requests   []string `json:"requestIds"`
}

const pendingTaskRequests = ` FROM interactions i JOIN steps s ON s.id=i.step_id AND i.state='pending'
 JOIN run_tasks t ON t.run_id=s.run_id`

func (b *Board) Board(pid string, archived bool) (object, error) {
	p, err := b.Project(pid)
	if err != nil {
		return nil, err
	}
	tasks, err := cards(b.db, pid, archived)
	if err != nil {
		return nil, err
	}
	list := make([]Card, len(tasks))
	indexes := map[int64]int{}
	for i, t := range tasks {
		list[i] = Card{Task: t, ActiveRuns: []Run{}, Requests: []string{}}
		indexes[t.ID] = i
	}
	runs, err := collect(b.db, runListSQL+" WHERE b.project_id=? AND "+liveRuns+" ORDER BY r.created_at", scanRun, pid)
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		for _, tid := range r.TaskIDs {
			if idx, ok := indexes[tid]; ok {
				list[idx].ActiveRuns = append(list[idx].ActiveRuns, r)
			}
		}
	}
	rows, err := b.db.Query("SELECT t.task_id,i.id"+pendingTaskRequests+" JOIN cards c ON c.id=t.task_id WHERE c.project_id=? ORDER BY i.created_at", pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var tid int64
		var request string
		if err = rows.Scan(&tid, &request); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := indexes[tid]; ok {
			list[i].Requests = append(list[i].Requests, request)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return object{"project": p, "cards": list, "activeAgents": b.ActiveAgents(), "concurrency": b.Concurrency()}, nil
}

func (b *Board) TaskDetail(id int64, summary bool) (object, error) {
	task, err := b.Task(id)
	if err != nil {
		return nil, err
	}
	card := Card{Task: task, ActiveRuns: []Run{}}
	runs, err := b.taskRuns(id)
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		if r.FinishedAt == "" {
			card.ActiveRuns = append(card.ActiveRuns, r)
		}
	}
	card.Requests, err = collect(b.db, "SELECT i.id"+pendingTaskRequests+" WHERE t.task_id=? ORDER BY i.created_at,i.id", scanString, id)
	if err != nil {
		return nil, err
	}
	out := object{"card": card, "runs": runs}
	var workspace bool
	if err = b.db.QueryRow("SELECT EXISTS(SELECT 1 FROM task_workspaces WHERE task_id=?)", id).Scan(&workspace); err != nil {
		return nil, err
	}
	if workspace {
		out["workspace"] = true
	}
	if summary {
		var count int
		err = b.db.QueryRow("SELECT count(*)"+taskResultsFrom, id).Scan(&count)
		out["resultCount"] = count
	} else {
		out["results"], err = b.taskResults(id)
	}
	if err != nil {
		return nil, err
	}
	sessions, err := service.TaskSessions(b.db, id)
	if err != nil {
		return nil, err
	}
	related, err := b.Documents(task.ProjectID, DocumentFilter{TaskID: id})
	if err != nil {
		return nil, err
	}
	out["sessions"], out["documents"] = sessions, related
	legacy, err := b.legacyDetail(id)
	if err != nil {
		return nil, err
	}
	if legacy != nil {
		out["legacy"] = legacy
	}
	return out, nil
}

func (b *Board) taskRuns(id int64) ([]Run, error) {
	return collect(b.db, runListSQL+" WHERE r.id IN (SELECT run_id FROM run_tasks WHERE task_id=?) ORDER BY r.created_at DESC,r.id DESC", scanRun, id)
}

func (b *Board) taskRunValues(id int64) ([]any, error) {
	runs, err := b.taskRuns(id)
	if err != nil {
		return nil, err
	}
	values := make([]any, len(runs))
	for i, r := range runs {
		values[i] = object{"id": r.ID, "blueprintId": r.BlueprintID, "version": float64(r.Version), "status": r.Status, "eventId": r.EventID, "createdAt": r.CreatedAt, "finishedAt": r.FinishedAt}
	}
	return values, nil
}

// 一次执行可以关联多张卡片，单独追加的记录只归入指定任务。
const taskResultsFrom = ` FROM steps s
 JOIN run_tasks t ON t.run_id=s.run_id WHERE t.task_id=? AND s.outputs_json IS NOT NULL AND s.finished_at IS NOT NULL
 AND (s.call_json IS NOT NULL OR EXISTS(SELECT 1 FROM run_logs l WHERE l.step_id=s.id AND l.kind='display')
 OR json_extract(s.outputs_json,'$.noteTaskId')=t.task_id)`

func (b *Board) taskResults(id int64) ([]object, error) {
	return collect(b.db, "SELECT s.run_id,s.id,s.node_id,s.outputs_json,s.finished_at"+taskResultsFrom+
		" ORDER BY s.finished_at DESC,s.id DESC", func(s scanner) (object, error) {
		var run, node string
		var stepID, ts int64
		var raw []byte
		if err := s.Scan(&run, &stepID, &node, &raw, &ts); err != nil {
			return nil, err
		}
		return object{"runId": run, "stepId": stepID, "nodeId": node, "outputs": json.RawMessage(raw), "finishedAt": stamp(ts)}, nil
	}, id)
}

// 任务详情保留原始输出，蓝图的任务成果引脚则使用文本、文件路径和 JSON 字符串。
func (b *Board) taskResultValues(id int64) ([]any, error) {
	results, err := b.taskResults(id)
	if err != nil {
		return nil, err
	}
	values := make([]any, len(results))
	for i, record := range results {
		var out object
		if err := json.Unmarshal(record["outputs"].(json.RawMessage), &out); err != nil {
			return nil, err
		}
		files, _ := out["files"].([]any)
		paths := []any{}
		for _, file := range files {
			if path, ok := file.(string); ok {
				paths = append(paths, path)
			}
		}
		rendered := bp.Render(out)
		record["stepId"] = float64(record["stepId"].(int64))
		record["text"] = resultText(out, rendered)
		record["files"] = paths
		record["outputs"] = rendered
		values[i] = record
	}
	return values, nil
}

func resultText(out object, fallback string) string {
	for _, key := range []string{"text", "raw", "diff", "path", "error"} {
		if v, ok := out[key].(string); ok {
			return v
		}
	}
	if _, ok := out["stdout"]; ok {
		return strings.TrimSpace(bp.Text(out["stdout"]) + "\n" + bp.Text(out["stderr"]))
	}
	return fallback
}

type Filter struct {
	Project, Blueprint, Event, Operation, Status, Cursor string
	Task                                                 int64
	From, To                                             time.Time
	Limit                                                int
}

func (b *Board) History(f Filter, events bool) (object, error) {
	if f.Limit <= 0 {
		f.Limit = 50
	}
	where := " WHERE 1"
	args := []any{}
	add := func(expr string, val any) { where += " AND " + expr; args = append(args, val) }
	if events {
		if f.Project != "" {
			add("project_id=?", f.Project)
		}
		if f.Operation != "" {
			add("operation_id=?", f.Operation)
		}
	} else {
		if f.Project != "" {
			add("b.project_id=?", f.Project)
		}
		if f.Blueprint != "" {
			add("r.blueprint_id=?", f.Blueprint)
		}
		if f.Event != "" {
			add("r.event_id=?", f.Event)
		}
		if f.Status != "" {
			add("r.status=?", f.Status)
		}
		if f.Task != 0 {
			add("r.id IN (SELECT run_id FROM run_tasks WHERE task_id=?)", f.Task)
		}
		if !f.From.IsZero() {
			add("r.created_at>=?", f.From.UnixMilli())
		}
		if !f.To.IsZero() {
			add("r.created_at<?", f.To.UnixMilli())
		}
	}
	alias := "r."
	if events {
		alias = ""
	}
	if f.Cursor != "" {
		ts, id, ok := strings.Cut(f.Cursor, "/")
		t, err := time.Parse(time.RFC3339Nano, ts)
		if !ok || err != nil {
			return nil, fmt.Errorf("分页位置无效")
		}
		where += " AND (" + alias + "created_at," + alias + "id)<(?,?)"
		args = append(args, t.UnixMilli(), id)
	}
	where += " ORDER BY " + alias + "created_at DESC," + alias + "id DESC LIMIT ?"
	args = append(args, f.Limit+1)
	out := object{}
	if events {
		list, err := collect(b.db, eventSQL+where, scanEvent, args...)
		if err != nil {
			return nil, err
		}
		if len(list) > f.Limit {
			list = list[:f.Limit]
			last := list[f.Limit-1]
			out["nextCursor"] = bp.Text(last["createdAt"]) + "/" + bp.Text(last["id"])
		}
		groups, err := b.eventGroups(list)
		if err != nil {
			return nil, err
		}
		out["items"] = groups
	} else {
		list, err := collect(b.db, runListSQL+where, scanRun, args...)
		if err != nil {
			return nil, err
		}
		if len(list) > f.Limit {
			list = list[:f.Limit]
			last := list[f.Limit-1]
			out["nextCursor"] = last.CreatedAt + "/" + last.ID
		}
		out["items"] = list
	}
	return out, nil
}

func (b *Board) Event(id string) (object, error) {
	e, err := scanEvent(b.db.QueryRow(eventSQL+" WHERE id=?", id))
	if err != nil {
		return nil, err
	}
	runs, err := collect(b.db, runListSQL+" WHERE r.event_id=? ORDER BY r.rowid", scanRun, id)
	return object{"event": e, "runs": runs}, err
}

func (b *Board) eventGroups(events []object) ([]object, error) {
	groups := make([]object, len(events))
	if len(events) == 0 {
		return groups, nil
	}
	ids := make([]string, len(events))
	byEvent := make(map[string][]Run, len(events))
	for i, e := range events {
		ids[i] = bp.Text(e["id"])
		byEvent[ids[i]] = []Run{}
	}
	rows, err := b.db.Query(runListSQL+" WHERE r.event_id IN (SELECT value FROM json_each(?)) ORDER BY r.event_id,r.rowid", encode(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		byEvent[run.EventID] = append(byEvent[run.EventID], run)
	}
	for i, e := range events {
		groups[i] = object{"event": e, "runs": byEvent[ids[i]]}
	}
	return groups, rows.Err()
}

func scanString(s scanner) (string, error) { var id string; err := s.Scan(&id); return id, err }

type ActiveStep struct {
	ID        int64  `json:"id"`
	RunID     string `json:"runId"`
	NodeID    string `json:"nodeId"`
	Phase     string `json:"phase"`
	RequestID string `json:"requestId,omitempty"`
	WakeAt    int64  `json:"wakeAt,omitzero"`
}

// 编辑器只需要当前版本的活动步骤，不经过分页的历史记录或加载执行快照。
func (b *Board) ActiveSteps(blueprintID string, version int) ([]ActiveStep, error) {
	return collect(b.db, "SELECT s.id,s.run_id,s.node_id,s.phase"+stepFrom+`
 JOIN runs r ON r.id=s.run_id WHERE r.blueprint_id=? AND r.version=? AND `+liveRuns+`
 AND s.finished_at IS NULL ORDER BY s.id`, func(row scanner) (ActiveStep, error) {
		var s ActiveStep
		err := row.Scan(&s.ID, &s.RunID, &s.NodeID, &s.Phase, &s.RequestID, &s.WakeAt)
		return s, err
	}, blueprintID, version)
}

func (b *Board) RunDetail(id string) (object, error) {
	return b.runDetail(id, false)
}

func (b *Board) RunSummary(id string) (object, error) {
	return b.runDetail(id, true)
}

// 同一事件可以启动多个执行，只有负责答复的执行绑定了调用。
func runCallID(q queryer, runID string) (string, error) {
	return scanString(q.QueryRow("SELECT coalesce((SELECT event_id FROM operation_calls WHERE run_id=?),'')", runID))
}

// 同一动作可能先后在不同上游节点取值失败，随后又成功。画布要分别保留动作和来源的最近错误。
const canvasStepIDs = `WITH failures AS MATERIALIZED (
 SELECT id,node_id,json_extract(error_json,'$.nodeId') AS source FROM steps WHERE run_id=?1 AND error_json IS NOT NULL
), canvas(id) AS (
 SELECT max(id) FROM steps WHERE run_id=?1 GROUP BY node_id
 UNION SELECT max(id) FROM failures GROUP BY node_id
 UNION SELECT max(id) FROM failures GROUP BY source
 UNION SELECT id FROM steps WHERE run_id=?1 AND finished_at IS NULL
)
SELECT count(*),(SELECT count(*) FROM failures),(SELECT json_group_array(id) FROM canvas) FROM steps WHERE run_id=?1`

const selectedStepsSQL = stepListSQL + " WHERE s.id IN (SELECT value FROM json_each(?)) ORDER BY s.id"

func (b *Board) runDetail(id string, summary bool) (object, error) {
	tx, err := b.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	r, err := runByID(tx, id)
	if err != nil {
		return nil, err
	}
	e, err := scanEvent(tx.QueryRow(eventSQL+" WHERE id=?", r.EventID))
	if err != nil {
		return nil, err
	}
	out := object{"run": r, "event": e}
	if e["kind"] == "operation" {
		callID, err := runCallID(tx, id)
		if err != nil {
			return nil, err
		}
		if callID != "" {
			out["callId"] = callID
		}
	}
	var steps []Step
	if summary {
		var total, failures int
		var ids string
		if err = tx.QueryRow(canvasStepIDs, id).Scan(&total, &failures, &ids); err != nil {
			return nil, err
		}
		steps, err = collect(tx, selectedStepsSQL, scanStep, ids)
		out["canvasSteps"], out["stepCount"], out["errorCount"] = steps, total, failures
	} else {
		steps, err = collect(tx, stepListSQL+" WHERE s.run_id=? ORDER BY s.id", scanStep, id)
		out["steps"] = steps
	}
	if err != nil {
		return nil, err
	}
	plan, err := b.plan(tx, r.BlueprintID, r.Version)
	if err != nil {
		return nil, err
	}
	branches := []object{}
	seen := map[string]bool{}
	for _, s := range slices.Backward(steps) {
		if seen[s.BranchID] || summary && s.FinishedAt != "" {
			continue
		}
		seen[s.BranchID] = true
		branch := object{"id": s.BranchID, "stepId": s.ID, "nodeId": s.NodeID, "phase": s.Phase}
		kind := plan.Nodes[s.NodeID].Kind
		if s.Phase == "calling" && s.RequestID != "" && plan.Nodes[s.NodeID].IsAgentCall() {
			branch["waitingFor"] = "agent_native"
		} else if s.Phase == "waiting" && plan.Nodes[s.NodeID].IsAgentCall() {
			branch["waitingFor"] = "agent_question"
			if s.WakeAt != 0 {
				branch["waitingFor"] = "agent_limit"
			}
		} else if s.Phase == "waiting" {
			branch["waitingFor"] = map[string]string{"agent.handoff": "handoff", "git.review": "workspace_review", "ui.choose.single": "choice", "ui.choose.multiple": "choice", "ui.input": "input", "join": "join", "delay": "delay", "wait": "condition", "ui.buttons": "buttons", "ui.confirm": "confirm", "debug.break": "breakpoint"}[kind]
		} else if (s.Phase == "ready" || s.Phase == "evaluating") && plan.Nodes[s.NodeID].IsAgentCall() {
			branch["waitingFor"] = "agent"
		}
		branches = append(branches, branch)
	}
	counts := object{}
	for node, ports := range r.State.Joins {
		q := object{}
		for pin := range plan.Layout[node].ExecPorts("in") {
			q[pin.ID] = len(ports[pin.ID])
		}
		counts[node] = q
	}
	children, err := collect(tx, "SELECT id FROM trigger_events WHERE parent_run_id=? ORDER BY created_at", scanString, id)
	if err != nil {
		return nil, err
	}
	retries, err := collect(tx, "SELECT id FROM runs WHERE retry_of=? ORDER BY created_at", scanString, id)
	if err != nil {
		return nil, err
	}
	out["localValues"], out["branchValues"] = r.State.Locals, r.State.Branches
	out["branches"], out["joinCounts"] = branches, counts
	out["unhandledStepIds"] = append([]int64{}, r.State.Unhandled...)
	out["childEventIds"], out["retryIds"] = children, retries
	return out, nil
}

type StepFilter struct {
	NodeID string
	Errors bool
	Cursor string
	StepID int64
	Limit  int
}

func (b *Board) RunSteps(run string, f StepFilter) (object, error) {
	tx, err := b.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var blueprint string
	var version int
	if err = tx.QueryRow("SELECT blueprint_id,version FROM runs WHERE id=?", run).Scan(&blueprint, &version); err != nil {
		return nil, err
	}
	query := "SELECT id FROM steps WHERE run_id=?"
	args := []any{run}
	if f.Errors {
		query += " AND error_json IS NOT NULL"
	}
	if f.NodeID != "" {
		plan, err := b.plan(tx, blueprint, version)
		if err != nil {
			return nil, err
		}
		members := []string{f.NodeID}
		for _, group := range plan.Graph.Composites {
			if group.ID == f.NodeID {
				members = group.Members
				break
			}
		}
		query += ` AND (node_id IN (SELECT value FROM json_each(?2))
		 OR json_extract(error_json,'$.nodeId') IN (SELECT value FROM json_each(?2)))`
		args = append(args, encode(members))
	}

	// 步骤编号跨执行分配。按筛选条件在游标两侧各多看一个编号，避免用编号差推算页边界。
	left, right := " AND id<?", " AND id>=?"
	limit := cmp.Or(f.Limit, 50)
	before, after := limit, 0
	switch f.Cursor {
	case "":
		left = ""
	case "after":
		left, right = " AND id<=?", " AND id>?"
		before, after = 0, limit
	case "around":
		after = limit
	}
	if f.Cursor != "" {
		args = append(args, f.StepID)
	}
	scanID := func(row scanner) (int64, error) {
		var id int64
		err := row.Scan(&id)
		return id, err
	}
	older, err := collect(tx, query+left+" ORDER BY id DESC LIMIT ?", scanID, append(args, before+1)...)
	if err != nil {
		return nil, err
	}
	var newer []int64
	if f.Cursor != "" {
		newer, err = collect(tx, query+right+" ORDER BY id LIMIT ?", scanID, append(args, after+1)...)
		if err != nil {
			return nil, err
		}
	}
	if f.Cursor == "around" {
		if len(newer) == 0 || newer[0] != f.StepID {
			return nil, ErrMissing
		}
		// 书签尽量居中，靠近首尾时从另一侧补足一页。
		before = min(len(older), max(limit/2, limit-len(newer)))
		after = limit - before
	}
	ids := append(older[:min(before, len(older))], newer[:min(after, len(newer))]...)
	items, err := collect(tx, selectedStepsSQL, scanStep, encode(ids))
	return object{"items": items, "hasBefore": len(older) > before, "hasAfter": len(newer) > after}, err
}

func (b *Board) StepDetail(run string, id int64) (object, error) {
	s, err := scanStep(b.db.QueryRow(stepListSQL+" WHERE s.id=? AND s.run_id=?", id, run))
	if err != nil {
		return nil, ErrMissing
	}
	var args, results, call []byte
	if err = b.db.QueryRow("SELECT inputs_json,outputs_json,call_json FROM steps WHERE id=?", id).Scan(&args, &results, &call); err != nil {
		return nil, err
	}
	var in bp.Evaluation
	if len(args) > 0 {
		if err := json.Unmarshal(args, &in); err != nil {
			return nil, err
		}
	}
	if in.Values == nil {
		in.Values = object{}
	}
	out := object{"step": s, "inputs": in.Values, "outputs": object{}}
	if in.Functions != nil {
		out["functions"] = in.Functions
	}
	if len(results) > 0 {
		out["outputs"] = json.RawMessage(results)
	}
	if len(call) > 0 {
		out["call"] = json.RawMessage(call)
	}
	logs, err := collect(b.db, "SELECT id,kind,message,created_at FROM run_logs WHERE step_id=? ORDER BY id", func(s scanner) (object, error) {
		var logID, ts int64
		var kind, msg string
		if err := s.Scan(&logID, &kind, &msg, &ts); err != nil {
			return nil, err
		}
		return object{"id": logID, "kind": kind, "message": msg, "createdAt": stamp(ts)}, nil
	}, id)
	out["logs"] = logs
	return out, err
}
