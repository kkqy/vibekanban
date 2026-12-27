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
	"time"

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

func (b *Board) prepareAgent(w *work, requested object) (agent.Request, error) {
	in, n := w.inputs.Values, w.node
	value, _ := in["agent"].(object)
	id := bp.Text(value["provider"])
	req := agent.Request{Agent: id, Dir: w.project.Path}
	if id == "" {
		return req, errors.New("请为调用选择代理")
	}
	dir, err := workingDir(w.project.Path, bp.Text(in["directory"]))
	if err != nil {
		return req, err
	}
	req.Dir = dir
	requested["directory"] = dir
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
	if id == "api" {
		return req, errors.New("此配置使用了已移除的内置代理，请改用外部代理")
	}
	provider, err := b.provider(b.db, id, bp.Text(value["launchId"]))
	if err != nil {
		return req, err
	}
	req.Launch = provider.Launches.Current()
	if req.Launch.ID != "" {
		requested["launch"] = req.Launch
	}
	requested["executable"] = provider.Executable
	supplierID := cmp.Or(bp.Text(value["supplierId"]), provider.DefaultSupplierID)
	req.Supplier, err = connection(b.db, id, supplierID)
	if err != nil {
		return req, err
	}
	req.Model = cmp.Or(req.Model, req.Launch.Model)
	if req.Supplier.ID != "" {
		s := req.Supplier
		requested["supplier"] = object{"id": s.ID, "name": s.Name, "protocol": s.Protocol, "baseUrl": s.BaseURL}
		if req.Model == "" && len(s.Models) > 0 {
			req.Model = s.Models[0]
		}
	}
	if req.Model != "" {
		requested["effectiveModel"] = req.Model
	}
	selected := []agent.Summary{}
	defaults, err := collect(b.db, `SELECT id FROM extensions WHERE EXISTS
		(SELECT 1 FROM json_each(body,'$.clients') WHERE value=?) ORDER BY id`, func(s scanner) (string, error) {
		var extID string
		err := s.Scan(&extID)
		return extID, err
	}, id)
	if err != nil {
		return req, err
	}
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
		// 调用明确给出的列表具有最终决定权，包括空列表。
		if !provided && value[key+"Only"] != true {
			for _, extID := range defaults {
				if strings.HasPrefix(extID, key+":") {
					ids[key] = append(ids[key], extID)
				}
			}
		}
	}
	for _, key := range []string{"mcp", "skill"} {
		seen := map[string]bool{}
		for _, extID := range ids[key] {
			if seen[extID] {
				continue
			}
			seen[extID] = true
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
	if !provider.Available {
		return req, errors.New(cmp.Or(provider.Problem, "未找到 "+provider.Name+" 的命令，请检查代理中心的启动方案"))
	}
	if bp.Text(in["sessionId"]) != "" {
		return req, fmt.Errorf("当前 %s 接入暂不支持会话续接", id)
	}
	prompt := w.plan.Prompt(n, in)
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
		if len(requested) == 0 || n.Kind == "agent.call" && requested["extensions"] == nil {
			record = nil
		}
		return object{}, record, &bp.Diagnostic{Code: "call_failed", NodeID: n.ID, Message: err.Error()}
	}
	var req agent.Request
	var server agent.Server
	var args object
	var command ProjectCommand
	var dir string
	timeout := b.config.Timeout
	switch n.Kind {
	case "agent.call":
		seconds := numberID(w.inputs.Values["timeout"])
		if seconds < 0 {
			return fail(errors.New("超时秒数不能小于零"))
		}
		if seconds > 0 {
			timeout = time.Duration(seconds) * time.Second
		}
		requested["timeout"] = timeout.Seconds()
		prepared, err := b.prepareAgent(w, requested)
		if err != nil {
			return fail(err)
		}
		req = prepared
	case "file.write", "file.append":
		requested["path"] = w.inputs.Values["path"]
	case "project.command":
		idx := slices.IndexFunc(w.project.Commands, func(c ProjectCommand) bool { return c.ID == n.Str("commandId") })
		if idx < 0 {
			return fail(errors.New("未找到命令，请检查项目设置"))
		}
		command = w.project.Commands[idx]
		var err error
		dir, err = workingDir(w.project.Path, command.Directory)
		if err != nil {
			return fail(err)
		}
		if command.Timeout > 0 {
			timeout = time.Duration(command.Timeout) * time.Second
		}
		requested["command"] = command
		requested["directory"] = dir
		requested["timeout"] = timeout.Seconds()
	case "mcp.call":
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
	ctx, cancel := context.WithTimeout(w.ctx, timeout)
	defer cancel()
	switch n.Kind {
	case "file.write", "file.append":
		out, err := writeFile(w.project.Path, n.Kind == "file.append", w.inputs.Values)
		if err != nil {
			return fail(err)
		}
		return out, record, nil
	case "project.command":
		out, err := executeCommand(ctx, dir, command)
		if err != nil {
			reason := err.Error()
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				reason = "执行超过时限 " + timeout.String()
			}
			return out, record, &bp.Diagnostic{Code: "command_failed", NodeID: n.ID, Message: reason}
		}
		return out, record, nil
	case "mcp.call":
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
	if err != nil {
		reason := err.Error()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			reason = "调用超过时限 " + timeout.String()
		}
		return object{"raw": raw}, record, &bp.Diagnostic{Code: "agent_failed", NodeID: n.ID, Message: reason}
	}
	out, d := w.plan.Outputs(n, raw)
	return out, record, d
}
