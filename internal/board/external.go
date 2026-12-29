package board

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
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
	ctx, cancel := context.WithTimeout(ctx, b.settings.Load().limit)
	defer cancel()
	return ext.Server.WithKeys(*b.keys.Load()).Tools(ctx, p.Path)
}

func (b *Board) newSession(w *work, requested object) (session, error) {
	in, n := w.inputs.Values, w.node
	value, _ := in["agent"].(object)
	id := bp.Text(value["provider"])
	s := session{ID: uid()}
	if bp.Text(in["sessionId"]) != "" {
		return s, errors.New("旧版文本标识不能续接对话，请用「继续会话」连接会话输出")
	}
	if id == "" {
		return s, errors.New("请为调用选择代理")
	}
	dir, err := workingDir(w.project.Path, bp.Text(in["directory"]))
	if err != nil {
		return s, err
	}
	s.Dir = dir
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
	if id == "api" {
		return s, errors.New("此配置使用了已移除的内置代理，请改用外部代理")
	}
	provider, err := b.provider(b.db, id, bp.Text(value["launchId"]))
	if err != nil {
		return s, err
	}
	if !provider.Available {
		return s, errors.New(cmp.Or(provider.Problem, "未找到 "+provider.Name+" 的命令，请检查代理中心的启动方案"))
	}
	s.Launch = provider.Launches.Current()
	s.Executable = provider.Executable
	supplierID := cmp.Or(bp.Text(value["supplierId"]), provider.DefaultSupplierID)
	model := cmp.Or(bp.Text(in["model"]), bp.Text(value["model"]), s.Launch.Model)
	options, err := agentModelOptions(value)
	if err != nil {
		return s, err
	}
	s.Supplier, err = connection(b.db, id, supplierID, model, options.WithDefaults(s.Launch.ModelOptions))
	if err != nil {
		return s, err
	}
	s.Value = maps.Clone(value)
	s.Value["launchId"] = cmp.Or(s.Launch.ID, "native")
	s.Value["supplierId"] = cmp.Or(s.Supplier.ID, "native")
	if model == "" && len(s.Supplier.Models) > 0 {
		model = s.Supplier.Models[0]
	}
	s.Value["model"] = model
	if s.Supplier.ModelOptions == (agent.ModelOptions{}) {
		delete(s.Value, "modelOptions")
	} else {
		s.Value["modelOptions"] = s.Supplier.ModelOptions
	}
	defaults, err := collect(b.db, `SELECT id FROM extensions WHERE EXISTS
		(SELECT 1 FROM json_each(body,'$.clients') WHERE value=?) ORDER BY id`, func(s scanner) (string, error) {
		var extID string
		err := s.Scan(&extID)
		return extID, err
	}, id)
	if err != nil {
		return s, err
	}
	for _, key := range []string{"mcp", "skill"} {
		list, provided := in[key+"Ids"]
		if provided {
			requested[key+"Mode"] = "replace"
		} else {
			list = value[key+"Ids"]
			requested[key+"Mode"] = "inherit"
		}
		ids := bp.Decode[[]string](list)
		// 调用明确给出的列表具有最终决定权，包括空列表。
		if !provided && value[key+"Only"] != true {
			for _, extID := range defaults {
				if strings.HasPrefix(extID, key+":") {
					ids = append(ids, extID)
				}
			}
		}
		selected := []string{}
		for _, extID := range ids {
			if !slices.Contains(selected, extID) {
				selected = append(selected, extID)
			}
		}
		s.Value[key+"Ids"], s.Value[key+"Only"] = selected, true
	}
	return s, nil
}

func (b *Board) prepareAgent(w *work, requested object) (agent.Request, error) {
	var s session
	var err error
	if w.node.Kind == "session.continue" {
		s, err = readSession(b.db, w.project.ID, w.inputs.Values)
		if err == nil {
			// 兼容升级前已经改过项目目录的会话，并重新检查首轮选择的子目录。
			rel, relErr := filepath.Rel(w.project.Path, s.Dir)
			if relErr != nil || !filepath.IsLocal(rel) {
				return agent.Request{}, errors.New("会话工作目录已不在当前项目内，请重新调用 Agent")
			}
			s.Dir, err = workingDir(w.project.Path, rel)
		}
		requested["source"], requested["session"] = "session", w.inputs.Values["session"]
		requested["agent"] = s.Value
		requested["mcpMode"], requested["skillMode"] = "session", "session"
	} else {
		s, err = b.newSession(w, requested)
	}
	if err != nil {
		return agent.Request{}, err
	}
	w.session = &s
	req := agent.Request{
		Keys:  *b.keys.Load(),
		Agent: bp.Text(s.Value["provider"]), Model: bp.Text(s.Value["model"]), Dir: s.Dir,
		Supplier: s.Supplier, Launch: s.Launch, SessionID: s.NativeID,
		SessionDir: filepath.Join(b.dataDir, "sessions", s.ID),
	}
	requested["directory"], requested["executable"] = s.Dir, s.Executable
	if s.Launch.ID != "" {
		requested["launch"] = s.Launch
	}
	if s.Supplier.ID != "" {
		ep := s.Supplier
		supplier := object{"id": ep.ID, "name": ep.Name, "protocol": ep.Protocol, "baseUrl": ep.BaseURL}
		if ep.ClientProtocol != "" {
			supplier["clientProtocol"] = ep.ClientProtocol
		}
		requested["supplier"] = supplier
	}
	if req.Model != "" {
		requested["effectiveModel"] = req.Model
	}
	if options := req.Supplier.EffectiveModelOptions(req.Agent); options != (agent.ModelOptions{}) {
		requested["effectiveModelOptions"] = options
	}
	req.Launch.Executable = cmp.Or(s.Executable, req.Launch.Executable)
	if strings.HasPrefix(s.Executable, filepath.Join(b.installer.Dir, req.Agent)+string(filepath.Separator)) {
		req.Node = b.installer.NodePath()
	}
	selected := []agent.Summary{}
	for _, key := range []string{"mcp", "skill"} {
		for _, extID := range bp.Decode[[]string](s.Value[key+"Ids"]) {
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
	prompt := w.plan.Prompt(w.node, w.inputs.Values)
	if instructions := bp.Text(s.Value["instructions"]); s.NativeID == "" && instructions != "" {
		prompt = instructions + "\n\n" + prompt
	}
	req.Prompt = prompt
	req.ResponseInstructions = w.plan.AgentInstructions(w.node)
	if req.Agent == "codex" {
		req.OutputSchema = w.plan.AgentSchema(w.node)
	}
	requested["prompt"], requested["responseInstructions"] = prompt, req.ResponseInstructions
	req.Log = func(msg string) {
		if w.ctx.Err() != nil {
			return
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, err := b.writer.Exec("INSERT INTO run_logs(step_id,kind,message,created_at) VALUES(?,'progress',?,?)", w.step.ID, msg, now()); err == nil {
			b.notifyViews(viewChange{step: w.step.ID})
		}
	}
	return req, nil
}

func toolArguments(w *work) (object, error) {
	n, in := w.node, w.inputs.Values
	schema, _ := n.Config["inputSchema"].(object)
	for _, key := range bp.Decode[[]string](schema["required"]) {
		if _, ok := in[key]; !ok {
			return nil, fmt.Errorf("工具缺少参数 %s", key)
		}
	}
	props, _ := schema["properties"].(object)
	args := maps.Clone(in)
	for _, pin := range w.plan.Layout[n.ID].Ports {
		v, ok := in[pin.ID]
		if !ok || pin.Direction != "in" || pin.Type != "text" {
			continue
		}
		prop, _ := props[pin.ID].(object)
		if prop["type"] != "string" {
			var decoded any
			if err := json.Unmarshal([]byte(bp.Text(v)), &decoded); err != nil {
				return nil, fmt.Errorf("参数 %s 需要 JSON 文本", pin.ID)
			}
			args[pin.ID] = decoded
		}
	}
	return args, nil
}

func (b *Board) external(w *work) (object, object, *bp.Diagnostic) {
	n := w.node
	requested := object{}
	record := object{"requested": requested}
	fail := func(err error) (object, object, *bp.Diagnostic) {
		if len(requested) == 0 || n.IsAgentCall() && requested["extensions"] == nil {
			record = nil
		}
		return object{}, record, &bp.Diagnostic{Code: "call_failed", NodeID: n.ID, Message: err.Error()}
	}
	var req agent.Request
	var server agent.Server
	var args object
	var command ProjectCommand
	var dir string
	timeout := b.settings.Load().limit
	switch n.Kind {
	case "agent.call", "session.continue":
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
		server = ext.Server.WithKeys(*b.keys.Load())
		args, err = toolArguments(w)
		if err != nil {
			return fail(err)
		}
	}
	if err := b.beginCall(w, record); err != nil {
		return fail(err)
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
		typ := w.plan.Layout[n.ID].ValueType()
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
	// 自动修正只续接本轮会话，沿用当前步骤的时限、配置和并发名额。
	reported := object{"status": "failed"}
	record["reported"] = reported
	usage := map[string]int64{}
	usageCalls := 0
	var duration time.Duration
	for corrections := 0; ; corrections++ {
		reported["corrections"] = corrections
		start := time.Now()
		result, err := b.runner.Run(ctx, req)
		duration += time.Since(start)
		reported["calls"], reported["durationMs"] = corrections+1, duration.Milliseconds()
		if result.Model != "" {
			reported["model"] = result.Model
		}
		if len(result.Usage) > 0 {
			if _, ok := result.Usage["totalTokens"]; ok {
				usageCalls++
				reported["usageCalls"] = usageCalls
			}
			for name, count := range result.Usage {
				usage[name] += count
			}
			reported["usage"] = usage
		}
		if err = cmp.Or(ctx.Err(), err); err != nil {
			reason := err.Error()
			if errors.Is(err, context.DeadlineExceeded) {
				reason = "调用超过时限 " + timeout.String()
			}
			out := object{"raw": result.Text}
			if corrections > 0 {
				// 修正报错时沿用上一轮确认的会话，不采纳本轮可能返回的替代标识。
				out["session"] = object{"id": w.session.ID}
			}
			return out, record, &bp.Diagnostic{Code: "agent_failed", NodeID: n.ID, Message: reason}
		}
		out, summary, d := w.plan.AgentReply(n, result.Text)
		if result.SessionID != "" {
			w.session.NativeID = result.SessionID
			out["session"] = object{"id": w.session.ID}
		}
		switch {
		case d == nil:
			reported["status"] = "completed"
			if summary != "" {
				reported["summary"] = summary
			}
		case d.Code == "agent_blocked":
			reported["status"] = "blocked"
		case d.Code == "output_format" || d.Code == "output_type":
			if result.SessionID == "" {
				d.Message += "。客户端未提供可续接的会话，无法自动修正"
				break
			}
			if corrections == 2 {
				d.Message = fmt.Sprintf("自动修正 %d 次后仍未得到有效结果。%s", corrections, d.Message)
				break
			}
			req.Log(fmt.Sprintf("第 %d 次自动修正。%s", corrections+1, d.Message))
			req.SessionID = result.SessionID
			req.Prompt = "上一轮回复未通过检查。" + d.Message + "。请根据已有进度完成剩余工作，不要重复已执行的操作，按要求返回最终结果。"
			continue
		}
		return out, record, d
	}
}

// 外部效果开始前先提交调用记录，重启时才能区别未开始与已中断的调用。
func (b *Board) beginCall(w *work, record object) error {
	inputs, details := encode(w.inputs), encode(record)
	b.mu.Lock()
	defer b.mu.Unlock()
	var id int64
	// 取参或准备调用期间也可能到达断点，开始前在同一次写入中检查。
	for {
		err := b.writer.QueryRow(`UPDATE steps AS s SET phase='calling',inputs_json=?,call_json=?
			WHERE id=? AND phase='evaluating' AND `+runnable+" RETURNING id", inputs, details, w.step.ID).Scan(&id)
		if !errors.Is(err, sql.ErrNoRows) {
			if err != nil {
				return err
			}
			break
		}
		b.mu.Unlock()
		b.waitForTurn(w, sessionID(w.inputs.Values))
		b.mu.Lock()
		if w.ctx.Err() != nil {
			return w.ctx.Err()
		}
	}
	if w.node.IsAgentCall() {
		call := b.active[id]
		call.calling = true
		b.active[id] = call
	}
	b.notifyViews(viewChange{project: w.run.ProjectID})
	return nil
}
