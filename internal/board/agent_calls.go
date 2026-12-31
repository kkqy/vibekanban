package board

import (
	"database/sql"
	"encoding/json/v2"
	"errors"
	"log"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
)

func insertAgentEvent(tx *sql.Tx, id int64, round int, kind string, data object) error {
	_, err := tx.Exec("INSERT INTO agent_call_events(step_id,round,kind,payload_json,created_at) VALUES(?,?,?,?,?)", id, round, kind, encode(data), now())
	return err
}

// 同一步只保留当前请求。之前的提问与答复仍可通过事件中的请求编号查询。
func putAgentRequest(tx *sql.Tx, id int64, key string, prompt object) error {
	_, err := tx.Exec(`INSERT INTO interactions(id,step_id,state,prompt_json,created_at) VALUES(?,?,'pending',?,?)
 ON CONFLICT(step_id) DO UPDATE SET id=excluded.id,state='pending',prompt_json=excluded.prompt_json,created_at=excluded.created_at,answer_json=NULL,answered_at=NULL`, key, id, encode(prompt), now())
	return err
}

func (b *Board) agentEvent(w *work, round int, session, kind string, data object) {
	b.mu.Lock()
	defer b.mu.Unlock()
	id := w.step.ID
	if w.ctx.Err() != nil {
		return
	}
	tx, err := b.writer.Begin()
	if err != nil {
		log.Print(err)
		return
	}
	defer tx.Rollback()
	if kind == "round_started" {
		_, err = tx.Exec(`INSERT INTO agent_call_state(step_id,session_ref,round) VALUES(?,?,?)
 ON CONFLICT(step_id) DO UPDATE SET round=excluded.round,session_ref=excluded.session_ref`, id, session, round)
	}
	call := b.active[id]
	switch kind {
	case "round_started":
		call.resumable = data["resumable"] == true
	case "session":
		call.resumable = true
	case "live":
		call.live = true
	case "approval":
		key := uid()
		data["requestId"] = key
		prompt := object{"kind": "agent_native", "prompt": data["text"], "reason": data["reason"], "fields": data["fields"], "nativeRequest": data["nativeRequest"], "turnId": data["turnId"], "method": data["method"]}
		err = putAgentRequest(tx, id, key, prompt)
	case "decision":
		var key string
		err = tx.QueryRow("UPDATE interactions SET state='submitted',answer_json=?,answered_at=? WHERE step_id=? AND state='pending' AND json_extract(prompt_json,'$.nativeRequest')=? RETURNING id", encode(data), now(), id, data["nativeRequest"]).Scan(&key)
		data["requestId"] = key
	}
	b.active[id] = call
	if err == nil {
		err = insertAgentEvent(tx, id, round, kind, data)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		log.Print("记录代理事件失败 ", err)
		return
	}
	if kind == "approval" || kind == "decision" {
		b.notifyViews(viewChange{project: w.project.ID})
	}
	b.notifyViews(viewChange{step: id})
}

func waitAgent(tx *sql.Tx, id int64, state *modhost.Continuation) error {
	if _, err := tx.Exec("UPDATE agent_call_state SET continuation_json=? WHERE step_id=?", encode(state), id); err != nil {
		return err
	}
	if state.WakeAt > 0 {
		_, err := tx.Exec("UPDATE steps SET phase='waiting',wake_at=? WHERE id=?", state.WakeAt, id)
		return err
	}
	key := uid()
	q := object{"kind": "agent_question", "prompt": state.Question}
	if err := putAgentRequest(tx, id, key, q); err != nil {
		return err
	}
	if err := insertAgentEvent(tx, id, state.Round, "question", object{"requestId": key, "text": state.Question}); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE steps SET phase='waiting',wake_at=NULL WHERE id=?", id)
	return err
}

func answerAgent(tx *sql.Tx, r *Run, p *bp.Plan, s Step, q object, answer Answer) (object, error) {
	var raw []byte
	if err := tx.QueryRow("SELECT continuation_json FROM agent_call_state WHERE step_id=?", s.ID).Scan(&raw); err != nil {
		return nil, err
	}
	var state modhost.Continuation
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, err
	}
	text := strings.TrimSpace(bp.Text(answer.Values["text"]))
	event := object{"requestId": q["id"], "text": text, "action": answer.Action}
	status := "submitted"
	switch answer.Action {
	case "submit":
		if text == "" {
			return nil, errors.New("请填写回答")
		}
		state.Prompt = "用户回答了你的问题「" + state.Question + "」：" + text + "。请核对已有进度，继续完成原任务。"
		if _, err := tx.Exec("UPDATE agent_call_state SET continuation_json=? WHERE step_id=?", encode(state), s.ID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec("UPDATE steps SET phase='ready' WHERE id=?", s.ID); err != nil {
			return nil, err
		}
	case "cancel":
		status = "cancelled"
		event["text"] = "用户结束了本次调用"
		if _, err := tx.Exec("UPDATE agent_call_state SET continuation_json=NULL WHERE step_id=?", s.ID); err != nil {
			return nil, err
		}
		if err := r.advance(tx, p, s, object{"session": object{"id": state.Session}}, "fail", endedAgent(s.NodeID)); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("请选择回答或结束本次调用")
	}
	if err := insertAgentEvent(tx, s.ID, state.Round, "answer", event); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE interactions SET state=?,answer_json=?,answered_at=? WHERE id=?", status, encode(event), now(), q["id"]); err != nil {
		return nil, err
	}
	q["state"], q["answer"] = status, event
	return q, r.refresh(tx)
}

func endedAgent(node string) *bp.Diagnostic {
	return &bp.Diagnostic{Code: "agent_ended", NodeID: node, Message: "用户结束了本次调用"}
}

func (b *Board) EndAgent(id int64) error {
	b.mu.Lock()
	if call, ok := b.active[id]; ok && call.agent && call.calling {
		call.ending = true
		b.active[id] = call
		call.cancel()
		b.mu.Unlock()
		return nil
	}
	b.mu.Unlock()
	var key string
	if err := b.db.QueryRow("SELECT id FROM interactions WHERE step_id=? AND state='pending' AND json_extract(prompt_json,'$.kind')='agent_question'", id).Scan(&key); err != nil {
		var project string
		return b.updateProject(&project, func(tx *sql.Tx) error {
			s, err := step(tx, id)
			if err != nil || s.Phase != "waiting" || s.WakeAt == 0 {
				return ErrConflict
			}
			r, err := runByID(tx, s.RunID)
			if err != nil {
				return err
			}
			project = r.ProjectID
			p, err := b.plan(tx, r.BlueprintID, r.Version)
			if err != nil {
				return err
			}
			if !p.Nodes[s.NodeID].IsAgentCall() {
				return ErrConflict
			}
			if _, err = tx.Exec("UPDATE agent_call_state SET continuation_json=NULL WHERE step_id=?", id); err != nil {
				return err
			}
			if err = r.advance(tx, p, s, nil, "fail", endedAgent(s.NodeID)); err != nil {
				return err
			}
			return r.refresh(tx)
		})
	}
	_, err := b.Answer(key, Answer{Action: "cancel"})
	return err
}

func (b *Board) AgentInput(id int64, text string, immediate bool) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("请填写补充要求")
	}
	b.mu.Lock()
	call := b.active[id]
	b.mu.Unlock()
	if call.round == nil || call.round.Err() != nil {
		return ErrConflict
	}
	if !immediate {
		if !call.resumable || call.control != nil {
			return ErrConflict
		}
		call.interrupt(modhost.Supplement(text))
		return nil
	}
	if !call.live {
		return ErrConflict
	}
	return sendAgentInput(call, agent.Input{Text: text})
}

func sendAgentInput(call runningCall, input agent.Input) error {
	if call.control == nil {
		return ErrConflict
	}
	input.Done = make(chan error, 1)
	select {
	case call.control <- input:
	case <-call.round.Done():
		return ErrConflict
	}
	select {
	case err := <-input.Done:
		return err
	case <-call.round.Done():
		return ErrConflict
	}
}

func (b *Board) answerNative(q object, answer Answer) (object, error) {
	if q["state"] != "pending" || answer.Action != "submit" {
		return nil, ErrConflict
	}
	id := q["stepId"].(int64)
	b.mu.Lock()
	call := b.active[id]
	b.mu.Unlock()
	text := ""
	if q["method"] == "item/tool/requestUserInput" {
		for _, f := range bp.Decode[[]object](q["fields"]) {
			v := strings.TrimSpace(bp.Text(answer.Values[bp.Text(f["id"])]))
			if v == "" {
				return nil, errors.New("请回答所有问题")
			}
			text += bp.Text(f["label"]) + "：" + v + "\n"
		}
	} else {
		switch answer.Values["decision"] {
		case "accept":
			text = "已批准本次操作"
		case "decline":
			text = "已拒绝本次操作"
		default:
			return nil, errors.New("请选择批准或拒绝")
		}
	}
	if err := sendAgentInput(call, agent.Input{RequestID: bp.Text(q["nativeRequest"]), Text: text, Values: answer.Values}); err != nil {
		return nil, err
	}
	q["state"] = "submitted"
	return q, nil
}

type AgentFilter = service.AgentFilter

func (b *Board) AgentCalls(f AgentFilter) ([]object, error) {
	var parked []int64
	b.mu.Lock()
	for id, call := range b.active {
		if call.wait != nil {
			parked = append(parked, id)
		}
	}
	b.mu.Unlock()
	return b.Agents.Calls(f, parked)
}

func (b *Board) AgentCall(id int64) (object, error) {
	if id <= 0 {
		return nil, ErrMissing
	}
	list, err := b.AgentCalls(AgentFilter{Step: id})
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrMissing
	}
	call := list[0]
	detail, err := b.StepDetail(bp.Text(call["runId"]), id)
	if err != nil {
		return nil, err
	}
	call["detail"] = detail
	var source int64
	if err = b.db.QueryRow(`SELECT coalesce((SELECT json_extract(h.outputs_json,'$.source') FROM steps h WHERE h.id=json_extract(s.call_json,'$.handoffStep')),0) FROM steps s WHERE s.id=?`, id).Scan(&source); err != nil {
		return nil, err
	}
	if source != 0 {
		call["source"] = source
	}
	b.mu.Lock()
	active := b.active[id]
	call["ending"] = active.ending && call["finishedAt"] == nil
	if active.round != nil && active.round.Err() == nil {
		call["resumable"] = active.resumable && active.control == nil
		call["live"] = active.live
	}
	b.mu.Unlock()
	return call, nil
}
