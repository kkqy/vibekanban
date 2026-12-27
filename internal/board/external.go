package board

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func (b *Board) Tools(ctx context.Context, pid, id string) ([]agent.Tool, error) {
	p, err := b.Project(pid)
	if err != nil {
		return nil, err
	}
	ext, err := extension(b.db, id)
	if err != nil || ext.Kind != "mcp" {
		return nil, errors.New("未找到 MCP 服务")
	}
	ctx, cancel := context.WithTimeout(ctx, b.config.Timeout)
	defer cancel()
	return ext.Server.Tools(ctx, p.Path)
}

func (b *Board) history(session, projectID string) ([]agent.Turn, error) {
	var turns []agent.Turn
	for session != "" {
		var raw []byte
		err := b.db.QueryRow("SELECT coalesce(parent_id,''),context_json FROM agent_sessions WHERE id=? AND project_id=? AND provider='api'", session, projectID).Scan(&session, &raw)
		if err != nil {
			return nil, errors.New("找不到当前项目的兼容会话")
		}
		var turn agent.Turn
		if err = json.Unmarshal(raw, &turn); err != nil {
			return nil, err
		}
		turns = append(turns, turn)
	}
	slices.Reverse(turns)
	return turns, nil
}

func (b *Board) prepareAgent(w *work, requested object) (agent.Request, error) {
	in, n := w.inputs.Values, w.node
	value, _ := in["agent"].(object)
	id := bp.Text(value["provider"])
	req := agent.Request{Agent: id, Dir: w.project.Path, Report: &agent.Report{}}
	if id == "" {
		return req, errors.New("请为调用选择代理")
	}
	requested["agent"] = value
	source := "literal"
	if w.inputs.Wired["agent"] {
		source = "wire"
		src := w.plan.Sources[bp.Endpoint{n.ID, "agent"}]
		requested["sourceNode"] = w.plan.Label(src[0])
	} else {
		def, _ := n.Inputs["agent"]["default"].(object)
		profileID := ""
		if n.Inputs["agent"] == nil || def["resolve"] == "projectAgent" {
			source, profileID = "project", w.project.DefaultProfileID
		}
		if def["resolve"] == "profile" {
			source, profileID = "profile", bp.Text(def["profileId"])
		}
		if profileID != "" {
			requested["profileId"] = profileID
			if rec, err := profile(b.db, profileID); err == nil {
				requested["profileName"] = rec.Name
			}
		}
	}
	requested["source"] = source
	requested["nodeModel"] = bp.Text(in["model"])
	req.Model = cmp.Or(bp.Text(in["model"]), bp.Text(value["model"]))
	available := false
	for _, provider := range b.Providers() {
		if id == provider.ID {
			available = provider.Available
			req.Model = cmp.Or(req.Model, provider.Model)
		}
	}
	if req.Model != "" {
		requested["effectiveModel"] = req.Model
	}
	selected := []agent.Summary{}
	ids := map[string][]string{}
	for _, key := range []string{"mcp", "skill"} {
		list, provided := in[key+"Ids"]
		if provided {
			requested[key+"Mode"] = "replace"
		} else {
			list = value[key+"Ids"]
			requested[key+"Mode"] = "inherit"
		}
		ids[key] = bp.Decode[[]string](list)
	}
	for _, key := range []string{"mcp", "skill"} {
		for _, extID := range ids[key] {
			ext, err := extension(b.db, extID)
			if err != nil || ext.Kind != key {
				requested["extensions"] = selected
				return req, fmt.Errorf("未找到 %s 扩展 %s", key, extID)
			}
			req.Extensions = append(req.Extensions, ext)
			selected = append(selected, ext.Summary)
		}
	}
	requested["extensions"] = selected
	if !available {
		return req, fmt.Errorf("代理 %s 尚未安装或配置", id)
	}
	if session := bp.Text(in["sessionId"]); session != "" {
		if id != "api" {
			return req, fmt.Errorf("当前 %s 接入暂不支持会话续接", id)
		}
		requested["sessionId"] = session
		turns, err := b.history(session, w.project.ID)
		if err != nil {
			return req, err
		}
		req.History = turns
	}
	prompt := w.plan.Prompt(n, in)
	w.turn.Prompt = prompt
	if instructions := bp.Text(value["instructions"]); instructions != "" {
		prompt = instructions + "\n\n" + prompt
	}
	req.Prompt = prompt
	requested["prompt"] = prompt
	req.Log = func(msg string) {
		if w.ctx.Err() != nil {
			return
		}
		_ = b.update(func(tx *sql.Tx) error {
			_, err := tx.Exec("INSERT INTO run_logs(step_id,kind,message,created_at) VALUES(?,'progress',?,?)", w.step.ID, msg, now())
			return err
		})
	}
	return req, nil
}

func toolArguments(n bp.Node, in object) (object, error) {
	schema, _ := n.Config["inputSchema"].(object)
	for _, key := range bp.Decode[[]string](schema["required"]) {
		if _, ok := in[key]; !ok {
			return nil, fmt.Errorf("工具缺少参数 %s", key)
		}
	}
	props, _ := schema["properties"].(object)
	bindings := bp.Decode[map[string]string](n.Config["inputTypes"])
	args := object{}
	for k, v := range in {
		prop, _ := props[k].(object)
		if cmp.Or(bindings[k], bp.ToolType(prop)) == "text" && prop["type"] != "string" {
			var decoded any
			if err := json.Unmarshal([]byte(bp.Text(v)), &decoded); err != nil {
				return nil, fmt.Errorf("参数 %s 需要 JSON 文本", k)
			}
			v = decoded
		}
		args[k] = v
	}
	return args, nil
}

func (b *Board) external(w *work) (object, object, *bp.Diagnostic) {
	n := w.node
	requested := object{}
	record := object{"requested": requested}
	fail := func(err error) (object, object, *bp.Diagnostic) {
		if n.Kind == "agent.call" && requested["extensions"] == nil {
			record = nil
		}
		return object{}, record, &bp.Diagnostic{Code: "call_failed", NodeID: n.ID, Message: err.Error()}
	}
	var req agent.Request
	var server agent.Server
	var args object
	if n.Kind == "agent.call" {
		prepared, err := b.prepareAgent(w, requested)
		if err != nil {
			return fail(err)
		}
		req = prepared
	} else {
		requested["serverId"], requested["tool"] = n.Str("serverId"), n.Str("tool")
		ext, err := extension(b.db, n.Str("serverId"))
		if err != nil || ext.Kind != "mcp" {
			return fail(errors.New("未找到所选 MCP 服务"))
		}
		server = ext.Server
		args, err = toolArguments(n, w.inputs.Values)
		if err != nil {
			return fail(err)
		}
	}
	// 外部效果开始前先提交调用记录，重启时才能区别未开始与已中断的调用。
	err := b.update(func(tx *sql.Tx) error {
		var id int64
		return tx.QueryRow(`UPDATE steps SET phase='calling',inputs_json=?,call_json=? WHERE id=? AND phase='evaluating' RETURNING id`, encode(w.inputs), encode(record), w.step.ID).Scan(&id)
	})
	if err != nil {
		return fail(err)
	}
	if n.Kind == "agent.call" {
		b.mu.Lock()
		call := b.active[w.step.ID]
		call.calling = true
		b.active[w.step.ID] = call
		b.mu.Unlock()
	}
	ctx, cancel := context.WithTimeout(w.ctx, b.config.Timeout)
	defer cancel()
	if n.Kind == "mcp.call" {
		raw, structured, err := server.Call(ctx, w.project.Path, n.Str("tool"), args)
		out := object{"raw": bp.Render(raw)}
		if err != nil {
			return out, record, &bp.Diagnostic{Code: "tool_failed", NodeID: n.ID, Message: err.Error()}
		}
		schema, _ := n.Config["outputSchema"].(object)
		typ := cmp.Or(n.Str("outputType"), bp.ToolType(schema))
		val := bp.Decode[any](structured)
		if typ == "text" && schema["type"] != "string" {
			if val == nil {
				val = raw
			}
			val = bp.Render(val)
		}
		if d := w.plan.Catalog.Check(typ, val); d != nil {
			return out, record, d
		}
		out["value"] = val
		return out, record, nil
	}
	raw, err := b.runner.Run(ctx, req)
	record["reported"] = req.Report
	if err != nil {
		reason := err.Error()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			reason = "调用超过时限 " + b.config.Timeout.String()
		}
		return object{"raw": raw}, record, &bp.Diagnostic{Code: "agent_failed", NodeID: n.ID, Message: reason}
	}
	out, d := w.plan.Outputs(n, raw)
	if req.Agent == "api" && strings.TrimSpace(raw) != "" {
		w.turn.Reply = raw
		out["sessionId"] = uid()
	}
	return out, record, d
}
