package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

// 只跟踪代理实际读过的任务。一次调用同时读取变更前后快照时，以更新的版本为准。
func (w *work) rememberTask(value any) {
	if list, ok := value.([]any); ok {
		for _, v := range list {
			w.rememberTask(v)
		}
		return
	}
	card, _ := value.(object)
	if card["projectId"] != w.project.ID {
		return
	}
	id, version := numberID(card["id"]), numberID(card["contentVersion"])
	if id > 0 && version > w.taskVersions[id] {
		if w.taskVersions == nil {
			w.taskVersions = map[int64]int64{}
		}
		w.taskVersions[id] = version
	}
}

// 取参时按需读取上游输出、项目数据和文件，同一步骤内复用上游结果。
func (b *Board) resolve(w *work) (bp.Evaluation, *bp.Diagnostic) {
	p := w.project
	outputs := map[int64]object{}
	agent := w.node.IsAgentCall()
	inputs, diag := w.plan.ResolveInputs(w.node.ID, bp.Reads{
		Output: func(node, pin string) (any, error) {
			ref := w.step.Context.Refs[node]
			if ref == 0 {
				return nil, nil
			}
			if ref < 0 {
				return nil, fmt.Errorf("节点 %s 在汇合后有多个输出来源", w.plan.Label(node))
			}
			if outputs[ref] == nil {
				var raw []byte
				if err := b.db.QueryRow("SELECT outputs_json FROM steps WHERE id=?", ref).Scan(&raw); err != nil {
					return nil, err
				}
				var out object
				if err := json.Unmarshal(raw, &out); err != nil {
					return nil, err
				}
				outputs[ref] = out
			}
			value := outputs[ref][pin]
			if agent {
				// 展开任务的标题等引脚后，代理的最终输入中可能只有文本。
				w.rememberTask(value)
			}
			return value, nil
		},
		Default: func(t string, v any) (any, error) { return resolveDefault(b.db, p, t, v) },
		Read: func(n bp.Node, in object) (any, error) {
			switch n.Kind {
			case "call.info":
				return b.callInfo(w.run.EventID)
			case "project.info":
				return object{"name": p.Name, "path": p.Path, "description": p.Description}, nil
			case "variable.get", "variable.getField":
				v, _ := w.plan.Graph.Variable(n.Str("variableId"))
				var value any
				if v.Local() {
					value = w.run.localValue(v, w.step.BranchID)
				} else {
					current, err := variable(b.db, w.run.BlueprintID, v.ID)
					if err != nil {
						return nil, err
					}
					value = current.Value
				}
				if n.Kind == "variable.getField" {
					// 读取嵌套任务的标题等属性时，只记录这条路径经过的任务。
					for _, key := range n.Path() {
						if agent {
							w.rememberTask(value)
						}
						fields, _ := value.(object)
						value = fields[key]
					}
				}
				return value, nil
			case "agent.default", "agent.profile":
				id := p.DefaultProfileID
				if n.Kind == "agent.profile" {
					id = n.Str("profileId")
				}
				v, err := profile(b.db, id)
				return v.Value, err
			case "session.agent":
				s, err := readSession(b.db, p.ID, in)
				return s.Value, err
			case "task.session.get":
				return taskSession(b.db, p.ID, in)
			case "task.get":
				t, err := task(b.db, numberID(in["id"]))
				if err != nil || t.ProjectID != p.ID {
					return nil, errors.New("未找到项目任务")
				}
				return bp.Decode[object](t), nil
			case "task.history", "task.results":
				t, _ := in["task"].(object)
				id := numberID(t["id"])
				current, err := task(b.db, id)
				if err != nil || current.ProjectID != p.ID {
					return nil, errors.New("请选择当前项目的任务")
				}
				if n.Kind == "task.history" {
					return b.taskRunValues(id)
				}
				return b.taskResultValues(id)
			case "run.info":
				r := w.run
				e, err := scanEvent(b.db.QueryRow(eventSQL+" WHERE id=?", r.EventID))
				if err != nil {
					return nil, err
				}
				return object{"id": r.ID, "branchId": w.step.BranchID, "projectId": p.ID, "blueprintId": r.BlueprintID, "version": float64(r.Version), "createdAt": r.CreatedAt, "eventId": r.EventID, "event": e["kind"], "source": e["source"], "triggeredAt": e["createdAt"]}, nil
			case "board.stats":
				var todo, doing, done int
				err := b.db.QueryRow(`SELECT count(*) FILTER(WHERE status='todo'),count(*) FILTER(WHERE status='doing'),count(*) FILTER(WHERE status='done')
				 FROM cards WHERE project_id=? AND (archived_at IS NULL OR ?)`, p.ID, in["includeArchived"] == true).Scan(&todo, &doing, &done)
				return object{"todo": float64(todo), "doing": float64(doing), "done": float64(done), "total": float64(todo + doing + done)}, err
			case "board.list":
				list, err := cards(b.db, p.ID, in["includeArchived"] == true)
				return bp.Decode[[]any](list), err
			case "document.list", "document.search", "task.documents":
				return documentList(b.db, p.ID, n.Kind, in)
			case "file.read", "file.exists", "file.list", "file.search.name", "file.search.content":
				return readFiles(w.ctx, p.Path, n.Kind, in)
			}
			return nil, fmt.Errorf("不支持的读取节点 %s", n.Kind)
		},
	})
	if agent {
		for _, v := range inputs.Values {
			w.rememberTask(v)
		}
		for _, f := range inputs.Functions {
			w.rememberTask(f["value"])
		}
	}
	return inputs, diag
}

// 本地动作与步骤结果、后继调度记录在同一事务中提交或回滚。
func (b *Board) local(tx *sql.Tx, r *Run, w *work) error {
	n, s, p, in := w.node, w.step, w.plan, w.inputs.Values
	if p.Layout[n.ID].Category == "event" {
		out, err := eventOutputs(tx, *r, p)
		if err != nil {
			return err
		}
		return r.advance(tx, p, s, out, "next", nil)
	}
	origin := Origin{r.ID, s.ID}
	out, exit := object{}, "next"
	switch n.Kind {
	case "call.progress", "call.return", "call.error":
		if err := callAction(tx, r, p, n, in); err != nil {
			return err
		}
		if n.Kind != "call.progress" {
			exit = ""
		}
	case "task.session.set", "task.session.remove":
		if err := changeTaskSession(tx, r, n.Kind, in, out); err != nil {
			return err
		}
	case "document.read", "document.create", "document.edit", "document.append", "document.move", "document.delete", "task.document.link", "task.document.unlink":
		err := b.documentAction(tx, r.ProjectID, n.Kind, in, out, origin)
		if errors.Is(err, ErrDocumentConflict) {
			return r.advance(tx, p, s, out, "conflict", &bp.Diagnostic{Code: "document_conflict", Message: err.Error()})
		}
		if err != nil {
			return err
		}
	case "task.note":
		t, _ := in["task"].(object)
		id := numberID(t["id"])
		v, err := task(tx, id)
		if err != nil || v.ProjectID != r.ProjectID {
			return errors.New("请选择当前项目的任务")
		}
		if strings.TrimSpace(bp.Text(in["text"])) == "" && len(bp.Decode[[]string](in["files"])) == 0 {
			return errors.New("请填写记录或关联文件")
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO run_tasks VALUES(?,?)", r.ID, id); err != nil {
			return err
		}
		out["noteTaskId"], out["text"] = id, bp.Text(in["text"])
		out["files"] = []string{}
		if in["files"] != nil {
			out["files"] = in["files"]
		}
	case "task.create", "task.edit", "task.status", "task.delete", "task.archive", "task.restore":
		var id int64
		if n.Kind != "task.create" {
			obj, _ := in["task"].(object)
			id = numberID(obj["id"])
			if id <= 0 {
				return errors.New("未提供目标任务")
			}
		}
		patch := object{}
		for _, k := range []string{"title", "content", "status"} {
			if v, ok := in[k]; ok {
				patch[k] = v
			}
		}
		if n.Kind == "task.archive" || n.Kind == "task.restore" {
			patch["archived"] = n.Kind == "task.archive"
		}
		if n.Kind == "task.status" && patch["status"] == nil {
			return errors.New("请提供目标任务状态")
		}
		// 按任务快照核对需求，避免把旧成果算到新需求上。状态移动和排序不改变内容版本。
		if n.Kind == "task.status" && (patch["status"] == "done" || patch["status"] == "todo") {
			snapshot := in["task"].(object)
			current, err := task(tx, id)
			if err != nil || current.ProjectID != r.ProjectID {
				return errors.New("未找到项目任务")
			}
			version := numberID(snapshot["contentVersion"])
			stale := version != current.ContentVersion
			if version == 0 {
				// 升级前的执行没有内容版本号。
				stale = snapshot["title"] != current.Title || snapshot["content"] != current.Content
			}
			if sent := r.State.TaskVersions[id]; stale || sent != 0 && sent != current.ContentVersion {
				if current.Status == "doing" {
					if _, err := b.changeTask(tx, r.ProjectID, id, object{"status": "todo"}, false, origin); err != nil {
						return err
					}
				}
				return r.advance(tx, p, s, out, "", &bp.Diagnostic{Code: "task_changed", Message: "任务标题或内容已修改，原执行的结果已保留，请按最新需求重新执行"})
			}
		}
		m, err := b.changeTask(tx, r.ProjectID, id, patch, n.Kind == "task.delete", origin)
		if err != nil {
			return err
		}
		if m.Task != nil {
			out["task"] = m.Task
		} else {
			e, err := scanEvent(tx.QueryRow(eventSQL+" WHERE id=?", m.Events[0].EventID))
			if err != nil {
				return err
			}
			out["task"] = e["before"]
		}
	case "variable.set", "variable.setField":
		v, _ := p.Graph.Variable(n.Str("variableId"))
		if v.Local() {
			value, err := r.assignLocal(p, v, s.BranchID, n.Path(), in["value"])
			if err != nil {
				return err
			}
			out["value"] = value
		} else {
			value, err := writeVariable(tx, p, r.BlueprintID, v.ID, n.Path(), in["value"])
			if err != nil {
				return err
			}
			out["value"] = value.Value
		}
	case "operation.emit.project", "operation.emit.task", "operation.emit.document":
		op, ok := p.Catalog.Operation(n.Str("operationId"))
		if !ok {
			return errors.New("没有可触发的操作")
		}
		input := TriggerInput{Args: in}
		if op.Target == "task" || op.Target == "document" {
			target, _ := in[op.Target].(object)
			if op.Target == "task" {
				input.TaskID = numberID(target["id"])
			} else {
				input.DocumentID = bp.Text(target["id"])
			}
			input.Args = maps.Clone(in)
			delete(input.Args, op.Target)
		}
		d, err := b.emit(tx, r.ProjectID, p.Catalog, op, input, origin, callOrigin{source: "blueprint"})
		if err != nil {
			return err
		}
		out["eventId"] = d.EventID
	case "switch":
		exit = n.Choice(p.Catalog, in["key"])
	case "branch":
		flag, ok := in["condition"].(bool)
		if !ok {
			return errors.New("未提供判断条件")
		}
		exit = "no"
		if flag {
			exit = "yes"
		}
	case "fork":
		return r.fork(tx, p, s)
	case "join":
		return r.join(tx, p, s)
	case "foreach", "for", "while":
		return r.iterate(tx, p, s, in)
	case "break", "continue":
		if len(s.Context.Frames) == 0 {
			return errors.New("当前步骤不在循环内")
		}
		if n.Kind == "break" {
			for _, key := range s.Context.Frames {
				r.State.Loops[key].Break = true
			}
		}
		exit = ""
	case "delay", "wait":
		if n.Kind == "delay" && s.WakeAt > 0 {
			break
		}
		seconds, has := in["seconds"].(float64)
		if n.Kind == "wait" {
			ready, ok := in["condition"].(bool)
			if !ok {
				return errors.New("未提供等待条件")
			}
			if ready {
				break
			}
			seconds, has = in["interval"].(float64)
			if !has || seconds <= 0 {
				return errors.New("检查间隔需要大于零")
			}
		}
		if !has || seconds < 0 {
			return errors.New("请指定非负的延时秒数")
		}
		if seconds > 0 {
			due := now() + int64(math.Ceil(seconds*1000))
			_, err := tx.Exec("UPDATE steps SET phase='waiting',wake_at=? WHERE id=?", due, s.ID)
			return err
		}
	case "gate", "once":
		if r.State.Flags == nil {
			r.State.Flags = map[string]bool{}
		}
		flag, set := r.State.Flags[n.ID]
		if !set && n.Kind == "gate" {
			flag = n.Config["open"] == true
		}
		switch s.InputPort {
		case "reset":
			flag, exit = false, "reset"
		case "open":
			flag, exit = true, "changed"
		case "close":
			flag, exit = false, "changed"
		case "toggle":
			flag, exit = !flag, "changed"
		case "in":
			if n.Kind == "once" {
				if flag {
					exit = "skipped"
				}
				flag = true
			} else if !flag {
				exit = "closed"
			}
		}
		r.State.Flags[n.ID] = flag
		if n.Kind == "gate" {
			out["open"] = flag
		}
	case "end":
		exit = ""
		out["reason"] = in["reason"]
	case "debug.error":
		return r.advance(tx, p, s, out, "", &bp.Diagnostic{Code: "explicit_error", Message: bp.Text(in["message"])})
	case "debug.log":
		value, ok := in["value"]
		text := "未提供"
		if ok {
			text = bp.Render(value)
			out["value"] = value
		}
		if label := bp.Text(in["label"]); label != "" {
			text = label + " · " + text
		}
		if _, err := tx.Exec("INSERT INTO run_logs(step_id,kind,message,created_at) VALUES(?,'debug',?,?)", s.ID, text, now()); err != nil {
			return err
		}
	case "ui.diff.text", "ui.diff.patch":
		out["comparison"] = in
		if _, err := tx.Exec("INSERT INTO run_logs(step_id,kind,message,created_at) VALUES(?,'display',?,?)", s.ID, bp.Text(in["title"]), now()); err != nil {
			return err
		}
	case "ui.show":
		out["text"] = bp.Text(in["text"])
		if n.Str("format") == "plain" {
			out["format"] = "plain"
		}
		if _, err := tx.Exec("INSERT INTO run_logs(step_id,kind,message,created_at) VALUES(?,'display',?,?)", s.ID, out["text"], now()); err != nil {
			return err
		}
	case "ui.input", "ui.choose.single", "ui.choose.multiple", "ui.confirm", "ui.buttons", "debug.break":
		return createRequest(tx, w)
	default:
		return fmt.Errorf("无法执行 %s", n.Kind)
	}
	return r.advance(tx, p, s, out, exit, nil)
}
