package board

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"slices"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type work struct {
	run     Run
	step    Step
	plan    *bp.Plan
	node    bp.Node
	project Project
	inputs  bp.Evaluation
	session *session
	ctx     context.Context
	cancel  context.CancelFunc
}

// 断点挂起本次执行的后续步骤，已开始的外部调用仍可记录结果。
const runnable = ` NOT EXISTS(SELECT 1 FROM interactions question JOIN steps paused ON paused.id=question.step_id
 WHERE question.state='pending' AND paused.run_id=s.run_id AND json_extract(question.prompt_json,'$.kind')='breakpoint')`

func (b *Board) schedule() {
	for b.ctx.Err() == nil {
		var timer <-chan time.Time
		var due sql.NullInt64
		err := b.db.QueryRow("SELECT min(s.wake_at) FROM steps s WHERE s.phase='waiting' AND s.wake_at IS NOT NULL AND " + runnable).Scan(&due)
		if err != nil {
			log.Printf("查询等待时间失败 %v", err)
		}
		if due.Valid {
			timer = time.After(time.Until(time.UnixMilli(due.Int64)))
		}
		select {
		case <-b.ctx.Done():
			return
		case <-b.wake:
		case <-timer:
		}
		for b.ctx.Err() == nil {
			w, err := b.claim()
			if err != nil {
				log.Printf("认领蓝图步骤失败 %v", err)
				break
			}
			if w == nil {
				break
			}
			b.wg.Go(func() {
				defer w.cancel()
				defer b.release(w.step.ID)
				b.perform(w)
			})
		}
	}
}

// 同一会话只允许一轮对话在执行。等待时让出全局名额，由调度器重新分配。
func (b *Board) waitForSession(w *work, id string) {
	b.mu.Lock()
	call := b.active[w.step.ID]
	call.session = id
	for _, other := range b.active {
		if other.session == id && other.wait == nil {
			call.wait = make(chan struct{})
			b.notify(viewChange{project: w.run.ProjectID})
			break
		}
	}
	b.active[w.step.ID] = call
	b.mu.Unlock()
	if call.wait != nil {
		select {
		case <-call.wait:
		case <-w.ctx.Done():
		}
	}
}

func (b *Board) release(id int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.active, id)
	b.notify(viewChange{})
}

// 单个调度循环认领步骤。名额已满时仍可越过排队中的代理推进普通动作。
func (b *Board) claim() (*work, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	tx, err := b.writer.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	remaining := b.Concurrency()
	busySessions := map[string]bool{}
	var waiting []int64
	for id, call := range b.active {
		if call.wait != nil {
			waiting = append(waiting, id)
		} else if call.agent {
			remaining--
			busySessions[call.session] = true
		}
	}
	// 续接在取参后才知道要等哪个会话。按步骤顺序恢复，同时遵守当前并发上限。
	slices.Sort(waiting)
	for _, id := range waiting {
		if remaining <= 0 {
			break
		}
		call := b.active[id]
		if busySessions[call.session] {
			continue
		}
		busySessions[call.session] = true
		remaining--
		close(call.wait)
		call.wait = nil
		b.active[id] = call
	}
	var s Step
	if remaining > 0 {
		s, err = scanStep(tx.QueryRow(stepSQL+" WHERE "+readyStep+" ORDER BY s.id LIMIT 1", now()))
	} else {
		var id int64
		id, err = b.nextNonAgent(tx)
		if err != nil || id == 0 {
			return nil, err
		}
		s, err = step(tx, id)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r, err := runByID(tx, s.RunID)
	if err != nil {
		return nil, err
	}
	p, err := b.plan(tx, r.BlueprintID, r.Version)
	if err != nil {
		return nil, err
	}
	n := p.Nodes[s.NodeID]
	agent := n.IsAgentCall()
	pr, err := project(tx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec("UPDATE steps SET phase='evaluating',started_at=coalesce(started_at,?) WHERE id=?", now(), s.ID); err != nil {
		return nil, err
	}
	if _, err = tx.Exec("UPDATE runs SET status='running' WHERE id=?", r.ID); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(b.ctx)
	b.active[s.ID] = runningCall{runID: r.ID, agent: agent, cancel: cancel}
	return &work{run: r, step: s, plan: p, node: n, project: pr, ctx: ctx, cancel: cancel}, nil
}

const readyStep = "(s.phase='ready' OR (s.phase='waiting' AND s.wake_at<=?)) AND " + runnable

// 名额已满时只查候选节点的标识，不为每个排队代理加载步骤上下文和运行检查点。
func (b *Board) nextNonAgent(tx *sql.Tx) (int64, error) {
	rows, err := tx.Query(`SELECT s.id,s.node_id,r.blueprint_id,r.version FROM steps s JOIN runs r ON r.id=s.run_id WHERE `+readyStep+" ORDER BY s.id", now())
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var node, blueprint string
		var version int
		if err := rows.Scan(&id, &node, &blueprint, &version); err != nil {
			return 0, err
		}
		plan, err := b.plan(tx, blueprint, version)
		if err != nil {
			return 0, err
		}
		if !plan.Nodes[node].IsAgentCall() {
			return id, nil
		}
	}
	return 0, rows.Err()
}

// 取参和外部调用在完成步骤的事务之外执行。提交时重新读取运行状态，合并其他分支的进展。
func (b *Board) perform(w *work) {
	var d *bp.Diagnostic
	var out, call object
	delayDone := w.node.Kind == "delay" && w.step.WakeAt > 0
	evaluate := w.step.InputPort != "item"
	if !evaluate && w.node.Kind == "while" {
		evaluate = !w.run.State.Loops[w.step.Context.Frames[0]].Break
	}
	if !delayDone && evaluate {
		w.inputs, d = b.resolve(w)
	}
	if d == nil && w.node.Kind == "session.continue" {
		if id := sessionID(w.inputs.Values); id != "" {
			b.waitForSession(w, id)
		}
	}
	external := false
	exit := "next"
	if d == nil && w.ctx.Err() == nil {
		switch w.node.Kind {
		case "agent.call", "session.continue", "mcp.call", "file.write", "file.append", "project.command":
			external = true
			out, call, d = b.external(w)
			if w.node.Kind == "project.command" && d == nil && out["code"] != 0 {
				exit = "notPassed"
			}
		case "git.status", "git.diff", "git.log":
			external = true
			ctx, cancel := context.WithTimeout(w.ctx, b.settings.Load().limit)
			var err error
			out, err = queryGit(ctx, w.project.Path, w.node.Kind, w.inputs.Values)
			cancel()
			if err != nil {
				d = &bp.Diagnostic{Code: "git_failed", NodeID: w.node.ID, Message: err.Error()}
			}
		}
	}
	if w.ctx.Err() != nil {
		return
	}
	finish := func(tx *sql.Tx) error {
		s, err := step(tx, w.step.ID)
		if err != nil {
			return err
		}
		if s.Phase == "stopped" {
			return nil
		}
		r, err := runByID(tx, w.run.ID)
		if err != nil {
			return err
		}
		if !delayDone && s.Phase != "calling" {
			var details any
			if call != nil {
				details = encode(call)
			}
			if _, err = tx.Exec("UPDATE steps SET inputs_json=?,call_json=? WHERE id=?", encode(w.inputs), details, s.ID); err != nil {
				return err
			}
		} else if call["reported"] != nil {
			if _, err = tx.Exec("UPDATE steps SET call_json=? WHERE id=?", encode(call), s.ID); err != nil {
				return err
			}
		}
		if d != nil || external {
			if w.session != nil && out["session"] != nil {
				ts := now()
				_, err = tx.Exec(`INSERT INTO sessions(id,project_id,binding_json,created_at,updated_at) VALUES(?,?,?,?,?)
					ON CONFLICT(id) DO UPDATE SET updated_at=excluded.updated_at`, w.session.ID, w.project.ID, encode(w.session), ts, ts)
				if err != nil {
					return err
				}
			}
			if s.InputPort == "item" {
				key := s.Context.Frames[0]
				// 条件失败时从循环外走失败出口，无后继时保留帧供原位置重试。
				s.Context = r.State.Loops[key].Base
				if _, handled := w.plan.Next[bp.Endpoint{s.NodeID, "fail"}]; handled {
					delete(r.State.Loops, key)
				}
			}
			err = r.advance(tx, w.plan, s, out, exit, d)
		} else {
			err = b.local(tx, &r, w)
		}
		if err != nil {
			return err
		}
		return r.refresh(tx)
	}
	if err := b.updateProject(&w.run.ProjectID, finish); err != nil {
		// 本地动作未提交时，其副作用与后继一并回滚，再记录该步骤的失败出口。
		d = &bp.Diagnostic{Code: "action_failed", NodeID: w.node.ID, Message: err.Error()}
		if nextErr := b.updateProject(&w.run.ProjectID, finish); nextErr != nil {
			log.Printf("记录步骤 %d 失败 %v", w.step.ID, nextErr)
		}
	}
}
