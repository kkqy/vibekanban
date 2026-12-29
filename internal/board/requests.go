package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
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
		for _, pin := range w.plan.Layout[n.ID].Ports {
			if pin.Kind == "exec" && pin.Direction == "out" && pin.ID != "cancel" {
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
	case "ui.choose":
		items, ok := in["items"].([]any)
		if !ok {
			return errors.New("未提供候选项")
		}
		multi := n.Config["multiple"] == true
		lo, hi := 1, 1
		if multi {
			if _, ok := n.Config["min"]; ok {
				lo = bp.Decode[int](n.Config["min"])
			}
			hi = len(items)
			if _, ok := n.Config["max"]; ok {
				hi = min(hi, bp.Decode[int](n.Config["max"]))
			}
		}
		if lo > hi || lo > len(items) {
			return errors.New("候选项不足，无法满足最少选择数量")
		}
		data["kind"], data["itemType"], data["items"] = "choice", n.Str("itemType"), items
		data["multiple"], data["min"], data["max"] = multi, lo, hi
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
const requestSummarySQL = requestColumns + `json_remove(i.prompt_json,'$.items','$.fields','$.buttons','$.value')` + requestFrom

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
	return scanRequest(b.db.QueryRow(requestSQL+" WHERE i.id=?", id))
}

func (b *Board) Answer(id string, answer Answer) (object, error) {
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
		next, state := "next", "submitted"
		decision := object{"action": answer.Action}
		output := object{}
		switch answer.Action {
		case "cancel":
			if q["kind"] == "breakpoint" {
				return errors.New("断点只能继续执行或停止整次执行")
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
				if err := bindDocumentParams(tx, pr.ID, p.Catalog, fields, output); err != nil {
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
