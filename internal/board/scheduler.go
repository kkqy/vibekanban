package board

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"log"
	"os"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/kkqy/vibekanban/internal/modules"
	"github.com/kkqy/vibekanban/internal/modules/agents"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
)

type work struct {
	workspace       *taskWorkspace
	review          object
	run             Run
	step            Step
	plan            *bp.Plan
	node            bp.Node
	project         Project
	inputs          bp.Evaluation
	commit          func(*sql.Tx) error
	sessionID       string
	previousCall    object
	resume, waitFor *modhost.Continuation
	taskVersions    map[int64]int64
	ctx             context.Context
	cancel          context.CancelFunc
}

// 断点挂起本次执行的后续步骤，已开始的外部调用仍可记录结果。
const runnable = ` NOT EXISTS(SELECT 1 FROM interactions question JOIN steps paused ON paused.id=question.step_id
 WHERE question.state='pending' AND paused.run_id=s.run_id AND json_extract(question.prompt_json,'$.kind')='breakpoint')`

func (b *Board) schedule() {
	// 到点但没有名额的调用由 release 唤醒，计时器只负责上次扫描后才到期的步骤。
	var scannedAt int64
	for b.ctx.Err() == nil {
		var timer <-chan time.Time
		var due sql.NullInt64
		err := b.db.QueryRow("SELECT min(s.wake_at) FROM steps s WHERE s.phase='waiting' AND s.wake_at>? AND "+runnable, scannedAt).Scan(&due)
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
			scannedAt = now()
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

// 取参后才能确定续接的会话。等待时让出名额，调度器按步骤顺序重新分配。
func (b *Board) waitForTurn(w *work) {
	b.mu.Lock()
	call := b.active[w.step.ID]
	call.session = w.sessionID
	call.wait = make(chan struct{})
	b.active[w.step.ID] = call
	b.notify(viewChange{project: w.run.ProjectID})
	b.mu.Unlock()
	select {
	case <-call.wait:
	case <-w.ctx.Done():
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
	id, err := b.nextStep(tx)
	if err != nil || id == 0 {
		return nil, err
	}
	s, err := step(tx, id)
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
	var resume *modhost.Continuation
	var inputs bp.Evaluation
	var previousCall object
	if agent && (s.RequestID != "" || s.WakeAt != 0) {
		var raw, saved, call []byte
		if err = tx.QueryRow("SELECT s.inputs_json,c.continuation_json,s.call_json FROM steps s JOIN agent_call_state c ON c.step_id=s.id WHERE s.id=?", id).Scan(&raw, &saved, &call); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &inputs); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(call, &previousCall); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(saved, &resume); err != nil {
			return nil, err
		}
	}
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
	b.active[s.ID] = runningCall{runID: r.ID, projectID: pr.ID, agent: agent, cancel: cancel}
	return &work{previousCall: previousCall, resume: resume, inputs: inputs, run: r, step: s, plan: p, node: n, project: pr, ctx: ctx, cancel: cancel}, nil
}

// 已取参的会话与新步骤共用同一条队列，均受断点、全局和项目上限约束。
// 只查候选节点的标识，不为每个排队代理加载步骤上下文和运行检查点。
func (b *Board) nextStep(tx *sql.Tx) (int64, error) {
	slots := agents.NewSlots(b.Concurrency())
	for _, call := range b.active {
		if call.agent && call.wait == nil {
			slots.Take(call.projectID, call.session)
		}
	}
	reserved := map[string]int64{}
	owners, err := tx.Query("SELECT session_ref,step_id FROM agent_call_state JOIN steps ON steps.id=step_id WHERE continuation_json IS NOT NULL AND finished_at IS NULL")
	if err != nil {
		return 0, err
	}
	for owners.Next() {
		var session string
		var id int64
		if err = owners.Scan(&session, &id); err != nil {
			owners.Close()
			return 0, err
		}
		reserved[session] = id
	}
	if err = owners.Err(); err != nil {
		return 0, err
	}
	rows, err := tx.Query(`SELECT s.id,s.phase,s.node_id,r.blueprint_id,r.version,p.id,p.concurrency
		FROM steps s JOIN runs r ON r.id=s.run_id JOIN blueprints b ON b.id=r.blueprint_id JOIN projects p ON p.id=b.project_id
		WHERE (s.phase IN ('ready','evaluating') OR (s.phase='waiting' AND s.wake_at<=?)) AND `+runnable+" ORDER BY s.id", now())
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var phase, node, blueprint, pid string
		var version, limit int
		if err := rows.Scan(&id, &phase, &node, &blueprint, &version, &pid, &limit); err != nil {
			return 0, err
		}
		if phase == "evaluating" {
			call := b.active[id]
			if call.wait == nil {
				continue
			}
			if call.agent {
				if owner := reserved[call.session]; owner != 0 && owner != id || !slots.Available(pid, limit, call.session) {
					continue
				}
				slots.Take(pid, call.session)
			}
			close(call.wait)
			call.wait = nil
			b.active[id] = call
			continue
		}
		if _, ok := b.active[id]; ok {
			continue
		}
		if !slots.Available(pid, limit, "") {
			plan, err := b.plan(tx, blueprint, version)
			if err != nil {
				return 0, err
			}
			if plan.Nodes[node].IsAgentCall() {
				continue
			}
		}
		return id, nil
	}
	return 0, rows.Err()
}

// 取参和外部调用在完成步骤的事务之外执行。提交时重新读取运行状态，合并其他分支的进展。
func (b *Board) perform(w *work) {
	var d *bp.Diagnostic
	var out, call object
	var artifact *Artifact
	delayDone := w.node.Kind == "delay" && w.step.WakeAt > 0
	evaluate := w.step.InputPort != "item"
	if !evaluate && w.node.Kind == "while" {
		evaluate = !w.run.State.Loops[w.step.Context.Frames[0]].Break
	}
	if w.step.Context.Workspace != 0 && w.node.Kind != "git.workspace" {
		ws, err := workspaceByTask(b.db, w.step.Context.Workspace)
		if err != nil || ws.Root != w.project.Path || ws.Project != w.project.ID {
			d = &bp.Diagnostic{Code: "workspace_missing", NodeID: w.node.ID, Message: "任务工作区已移除或项目目录已变更"}
		} else {
			w.workspace = &ws
			w.project.Path = ws.Directory
		}
	}
	if d == nil && !delayDone && evaluate && w.resume == nil {
		w.inputs, d = b.resolve(w)
	}
	m, def := modules.Lookup(w.node.Kind)
	if w.resume != nil {
		w.sessionID = w.resume.Session
		b.waitForTurn(w)
	} else if d == nil && def != nil && def.SessionInput != "" {
		w.sessionID = service.SessionID(w.inputs.Values[def.SessionInput])
		if w.sessionID != "" {
			b.waitForTurn(w)
		}
	}
	external := false
	exit := "next"
	if d == nil && w.ctx.Err() == nil {
		switch w.node.Kind {
		case "artifact.publish":
			external = true
			var err error
			artifact, err = b.copyArtifact(w)
			if err != nil {
				d = &bp.Diagnostic{Code: "artifact_failed", NodeID: w.node.ID, Message: err.Error()}
			} else {
				// 只有登记产物并提交步骤后才保留副本。手动停止或回滚时没有输出。
				defer func() {
					if out == nil {
						os.Remove(b.artifactPath(artifact.ID))
					}
				}()
			}
		default:
			if def == nil {
				break
			}
			if invoke := hostActions[def.Runtime]; invoke != nil {
				external = true
				out, call, d = invoke(b, w)
			} else if def.Execute != nil {
				external = true
				out, d = b.executeModule(w, m, def)
			} else if def.Runtime == "call" || def.Runtime == "tool" || def.Runtime == "invoke" {
				external = true
				out, call, exit, d = b.invokeModule(w, m.ID, def)
			}
		}
	}
	if w.ctx.Err() != nil && (b.ctx.Err() != nil || call["reported"] == nil) {
		return
	}
	finish := func(tx *sql.Tx) error {
		s, err := step(tx, w.step.ID)
		if err != nil {
			return err
		}
		// 续接在启动前失败时，保留首轮的输入、来源以及累计用量。
		if w.resume != nil && s.Phase == "evaluating" {
			call = w.previousCall
			if report, ok := call["reported"].(object); ok {
				report["status"] = "failed"
			}
		}
		// 手动停止时仍统计已经发生的调用，不写回结果或推进后继节点。
		if call["reported"] != nil {
			if _, err = tx.Exec("UPDATE steps SET call_json=? WHERE id=?", encode(call), s.ID); err != nil {
				return err
			}
		}
		if s.Phase == "stopped" {
			return nil
		}
		r, err := runByID(tx, w.run.ID)
		if err != nil {
			return err
		}
		if !delayDone && s.Phase != "calling" && w.resume == nil {
			var details any
			if call != nil {
				details = encode(call)
			}
			if _, err = tx.Exec("UPDATE steps SET inputs_json=?,call_json=? WHERE id=?", encode(w.inputs), details, s.ID); err != nil {
				return err
			}
		}
		if d != nil || external {
			if artifact != nil && d == nil {
				if err := artifact.save(tx, r); err != nil {
					return err
				}
				out = object{"artifact": artifact}
			}
			// 从失败位置重试会复用上游成果，因此也要保留当时的需求版本。
			if s.Phase == "calling" && len(w.taskVersions) > 0 {
				if r.State.TaskVersions == nil {
					r.State.TaskVersions = map[int64]int64{}
				}
				for id, version := range w.taskVersions {
					if old := r.State.TaskVersions[id]; old == 0 || version < old {
						r.State.TaskVersions[id] = version
					}
				}
			}
			if w.commit != nil {
				if err := w.commit(tx); err != nil {
					return err
				}
			}
			if d == nil && w.node.Kind == "git.workspace" {
				s.Context.Workspace = w.workspace.Task
				if _, err = tx.Exec("INSERT OR IGNORE INTO run_tasks VALUES(?,?)", r.ID, w.workspace.Task); err != nil {
					return err
				}
			}
			if d == nil && w.node.Kind == "git.cleanup" {
				s.Context.Workspace = 0
			}
			if d == nil && w.review != nil {
				if _, err = tx.Exec("INSERT INTO interactions(id,step_id,state,prompt_json,created_at) VALUES(?,?,'pending',?,?)", uid(), s.ID, encode(w.review), now()); err != nil {
					return err
				}
				if _, err = tx.Exec("UPDATE steps SET phase='waiting' WHERE id=?", s.ID); err != nil {
					return err
				}
				return r.refresh(tx)
			}
			if w.node.IsAgentCall() {
				if _, err = tx.Exec("UPDATE interactions SET state='stopped',answered_at=? WHERE step_id=? AND state='pending' AND json_extract(prompt_json,'$.kind')='agent_native'", now(), s.ID); err != nil {
					return err
				}
			}
			if b.active[s.ID].ending {
				d = endedAgent(s.NodeID)
				out = object{}
			}
			if w.waitFor != nil && d == nil {
				if err := waitAgent(tx, w.step.ID, w.waitFor); err != nil {
					return err
				}
				return r.refresh(tx)
			}
			if w.resume != nil {
				if _, err = tx.Exec("UPDATE agent_call_state SET continuation_json=NULL WHERE step_id=?", s.ID); err != nil {
					return err
				}
			}
			if d != nil && d.Code == "interrupted" {
				if err = r.interrupted(tx, s, d); err != nil {
					return err
				}
				return r.refresh(tx)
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
		if artifact != nil {
			out = nil
		}
		d = &bp.Diagnostic{Code: "action_failed", NodeID: w.node.ID, Message: err.Error()}
		if nextErr := b.updateProject(&w.run.ProjectID, finish); nextErr != nil {
			log.Printf("记录步骤 %d 失败 %v", w.step.ID, nextErr)
		}
	}
}
