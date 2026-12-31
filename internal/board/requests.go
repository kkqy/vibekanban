package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	docs "github.com/kkqy/vibekanban/internal/modules/document/service"
)

type Answer struct {
	Action  string `json:"action"`
	Values  object `json:"values,omitempty"`
	Indices []int  `json:"indices,omitempty"`
}

func createRequest(tx *sql.Tx, w *work) error {
	n, in := w.node, w.inputs.Values
	data := object{"prompt": bp.Text(in["prompt"])}
	switch n.Kind {
	case "debug.break":
		data["kind"] = "breakpoint"
		data["value"], data["valueType"] = in["value"], n.Str("type")
	case "ui.confirm", "ui.buttons":
		data["kind"] = "buttons"
		buttons := []object{}
		for pin := range w.plan.Layout[n.ID].ExecPorts("out") {
			if pin.ID != "cancel" {
				buttons = append(buttons, object{"id": pin.ID, "name": pin.Name})
			}
		}
		data["buttons"] = buttons
	case "ui.input":
		data["kind"] = "input"
		fields := n.Fields("fields")
		for i, f := range fields {
			if v, ok := f.Rule["default"]; ok {
				value, err := resolveDefault(tx, w.project, f.Type, v)
				if err != nil {
					return err
				}
				fields[i].Rule = object{"default": value}
			}
		}
		data["fields"] = fields
	case "ui.choose.single", "ui.choose.multiple":
		items, ok := in["items"].([]any)
		if !ok {
			return errors.New("未提供候选项")
		}
		lo, hi := n.ChoiceLimits()
		hi = min(hi, len(items))
		if lo > hi {
			return errors.New("候选项不足，无法满足最少选择数量")
		}
		data["kind"], data["itemType"], data["items"] = "choice", n.Str("itemType"), items
		data["multiple"], data["min"], data["max"] = n.Kind == "ui.choose.multiple", lo, hi
	}
	if _, err := tx.Exec("INSERT INTO interactions(id,step_id,state,prompt_json,created_at) VALUES(?,?,'pending',?,?)", uid(), w.step.ID, encode(data), now()); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE steps SET phase='waiting' WHERE id=?", w.step.ID)
	return err
}

const requestColumns = `SELECT i.id,i.step_id,i.state,`
const requestFrom = `,i.answer_json,i.created_at,r.id,b.project_id,
(SELECT json_group_array(task_id) FROM run_tasks WHERE run_id=r.id)
FROM interactions i JOIN steps s ON s.id=i.step_id JOIN runs r ON r.id=s.run_id JOIN blueprints b ON b.id=r.blueprint_id`

const requestSQL = requestColumns + "i.prompt_json" + requestFrom
const requestSummarySQL = requestColumns + `json_remove(i.prompt_json,'$.items','$.fields','$.buttons','$.value','$.text','$.report','$.tests','$.untracked')` + requestFrom

func scanRequest(s scanner) (object, error) {
	var id, state, run, pid string
	var stepID, ts int64
	var raw, answer, ids []byte
	if err := s.Scan(&id, &stepID, &state, &raw, &answer, &ts, &run, &pid, &ids); err != nil {
		return nil, err
	}
	data := object{}
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	data["id"], data["stepId"], data["state"], data["createdAt"] = id, stepID, state, stamp(ts)
	data["runId"], data["projectId"], data["taskIds"] = run, pid, json.RawMessage(ids)
	if len(answer) > 0 {
		data["answer"] = json.RawMessage(answer)
	}
	return data, nil
}

func (b *Board) Requests(pid string, tid int64, rid string, summary bool) ([]object, error) {
	query := requestSQL
	if summary {
		query = requestSummarySQL
	}
	return collect(b.db, query+` WHERE i.state='pending' AND (?='' OR b.project_id=?) AND (?='' OR r.id=?)
 AND (?=0 OR r.id IN (SELECT run_id FROM run_tasks WHERE task_id=?)) ORDER BY i.created_at,i.id`, scanRequest, pid, pid, rid, rid, tid, tid)
}
func (b *Board) Request(id string) (object, error) {
	q, err := scanRequest(b.db.QueryRow(requestSQL+" WHERE i.id=?", id))
	if !errors.Is(err, sql.ErrNoRows) {
		return q, err
	}
	// 同一步只保留当前请求。下一问替换旧请求后，原链接仍可从对应问答事件只读回看。
	return scanRequest(b.db.QueryRow(`SELECT ?1,q.step_id,'submitted',
 json_set(q.payload_json,'$.kind',CASE q.kind WHEN 'question' THEN 'agent_question' ELSE 'agent_native' END,
 '$.prompt',json_extract(q.payload_json,'$.text')),a.payload_json,q.created_at,r.id,b.project_id,
 (SELECT json_group_array(task_id) FROM run_tasks WHERE run_id=r.id)
 FROM agent_call_events q JOIN agent_call_events a ON a.step_id=q.step_id AND a.id>q.id
 JOIN steps s ON s.id=q.step_id JOIN runs r ON r.id=s.run_id JOIN blueprints b ON b.id=r.blueprint_id
 WHERE q.kind IN ('question','approval') AND a.kind IN ('answer','decision')
 AND json_extract(q.payload_json,'$.requestId')=?1 AND json_extract(a.payload_json,'$.requestId')=?1`, id))
}

func (b *Board) Answer(id string, answer Answer) (object, error) {
	// 原生答复要等客户端接收，等待期间必须允许事件回写。
	if q, err := b.Request(id); err == nil && q["kind"] == "agent_native" {
		return b.answerNative(q, answer)
	}
	var result object
	var pid string
	err := b.updateProject(&pid, func(tx *sql.Tx) error {
		q, err := scanRequest(tx.QueryRow(requestSQL+" WHERE i.id=?", id))
		if err != nil {
			return err
		}
		if q["state"] != "pending" {
			return ErrConflict
		}
		r, err := runByID(tx, bp.Text(q["runId"]))
		if err != nil {
			return err
		}
		pid = r.ProjectID
		st, err := step(tx, q["stepId"].(int64))
		if err != nil {
			return err
		}
		p, err := b.plan(tx, r.BlueprintID, r.Version)
		if err != nil {
			return err
		}
		if q["kind"] == "agent_question" {
			result, err = answerAgent(tx, &r, p, st, q, answer)
			return err
		}
		next, state := "next", "submitted"
		decision := object{"action": answer.Action}
		output := object{}
		switch answer.Action {
		case "cancel":
			switch q["kind"] {
			case "breakpoint":
				return errors.New("断点只能继续执行或停止整次执行")
			case "workspace_review":
				return errors.New("请接受改动、退回修改或停止整次执行")
			case "handoff":
				return errors.New("请确认交接内容或停止整次执行")
			}
			if answer.Values != nil || answer.Indices != nil {
				return errors.New("取消时不能提交答案")
			}
			next, state = "cancel", "cancelled"
		case "submit":
			switch q["kind"] {
			case "breakpoint":
				if answer.Values != nil || answer.Indices != nil {
					return errors.New("继续执行时不需要填写答案")
				}
			case "handoff":
				text := strings.TrimSpace(bp.Text(answer.Values["text"]))
				if text == "" {
					return errors.New("请保留需要交接的内容")
				}
				output["text"], output["source"] = text, q["source"]
				decision["values"] = answer.Values
			case "workspace_review":
				feedback := strings.TrimSpace(bp.Text(answer.Values["feedback"]))
				switch answer.Values["decision"] {
				case "accept":
					output["commit"] = q["commit"]
				case "revise":
					if feedback == "" {
						return errors.New("请填写需要修改的内容")
					}
					next = "revise"
				default:
					return errors.New("请选择验收结果")
				}
				output["feedback"] = feedback
				decision["values"] = answer.Values
			case "buttons":
				buttons := bp.Decode[[]object](q["buttons"])
				if answer.Values != nil || len(answer.Indices) != 1 || answer.Indices[0] < 0 || answer.Indices[0] >= len(buttons) {
					return errors.New("请选择一个可用的按钮")
				}
				button := buttons[answer.Indices[0]]
				next = bp.Text(button["id"])
				decision["button"] = button
				if p.Nodes[st.NodeID].Kind == "ui.confirm" {
					output["confirmed"] = next == "confirm"
				} else {
					output["selected"] = button["name"]
				}
			case "input":
				if answer.Values == nil || answer.Indices != nil {
					return errors.New("请填写输入表单")
				}
				pr, err := project(tx, r.ProjectID)
				if err != nil {
					return err
				}
				fields := bp.Decode[[]bp.Field](q["fields"])
				output, err = formValues(tx, pr, p.Catalog, fields, answer.Values)
				if err != nil {
					return err
				}
				if err := docs.BindDocumentParams(tx, pr.ID, p.Catalog, fields, output); err != nil {
					return err
				}
				decision["values"] = output
			case "choice":
				lo, hi := int(numberID(q["min"])), int(numberID(q["max"]))
				if answer.Values != nil || answer.Indices == nil || len(answer.Indices) < lo || len(answer.Indices) > hi {
					return fmt.Errorf("请选择 %d 到 %d 项", lo, hi)
				}
				items := q["items"].([]any)
				chosen := []any{}
				slices.Sort(answer.Indices)
				for i, index := range answer.Indices {
					if index < 0 || index >= len(items) || i > 0 && index == answer.Indices[i-1] {
						return errors.New("选项不存在或重复")
					}
					chosen = append(chosen, items[index])
				}
				if q["multiple"] == true {
					output["selected"] = chosen
				} else {
					output["selected"] = chosen[0]
				}
				decision["indices"] = answer.Indices
			}
		default:
			return errors.New("请选择提交或取消")
		}
		if _, err = tx.Exec("UPDATE interactions SET state=?,answer_json=?,answered_at=? WHERE id=?", state, encode(decision), now(), id); err != nil {
			return err
		}
		if err = r.advance(tx, p, st, output, next, nil); err != nil {
			return err
		}
		if err = r.refresh(tx); err != nil {
			return err
		}
		q["state"], q["answer"] = state, decision
		result = q
		return nil
	})
	return result, err
}
