package service

import (
	"cmp"
	"context"
	"crypto/rand"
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
	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/kkqy/vibekanban/internal/projectcmd"
)

func (b *Agents) Read(_ context.Context, p modhost.Project, n bp.Node, in object) (any, error) {
	switch n.Kind {
	case "agent.default", "agent.profile":
		id := p.DefaultProfileID
		if n.Kind == "agent.profile" {
			id = n.Str("profileId")
		}
		v, err := LoadProfile(b.DB, id)
		return v.Value, err
	case "session.agent":
		s, err := ReadSession(b.DB, p.ID, in["session"])
		return s.Value, err
	case "task.session.get":
		return TaskSession(b.DB, p.ID, in)
	}
	return nil, fmt.Errorf("不支持的代理读取节点 %s", n.Kind)
}

func (b *Agents) Tools(ctx context.Context, pid, id string) ([]agent.Tool, error) {
	var dir string
	if err := b.DB.QueryRowContext(ctx, "SELECT path FROM projects WHERE id=?", pid).Scan(&dir); err != nil {
		return nil, err
	}
	ext, err := LoadExtension(b.DB, id)
	if err != nil || ext.Kind != "mcp" {
		return nil, errors.New("未找到 MCP 服务")
	}
	ctx, cancel := context.WithTimeout(ctx, b.Timeout())
	defer cancel()
	return ext.Server.WithKeys(*b.Credentials.Load()).Tools(ctx, dir)
}

func (b *Agents) newSession(w *modhost.Action, requested object) (Session, error) {
	in, n := w.Inputs.Values, w.Node
	value, _ := in["agent"].(object)
	id := bp.Text(value["provider"])
	s := Session{ID: rand.Text()}
	if id == "" {
		return s, errors.New("请为调用选择代理")
	}
	dir, err := projectcmd.WorkingDir(w.Project.Path, bp.Text(in["directory"]))
	if err != nil {
		return s, err
	}
	s.Dir = dir
	requested["agent"] = value
	source := "literal"
	if w.Inputs.Wired["agent"] {
		source = "wire"
		src := w.Plan.Sources[bp.Endpoint{n.ID, "agent"}]
		requested["sourceNode"] = w.Plan.Label(src[0])
	} else {
		def, _ := n.Inputs["agent"]["default"].(object)
		profileID := ""
		if n.Inputs["agent"] == nil || def["resolve"] == "projectAgent" {
			source, profileID = "project", w.Project.DefaultProfileID
		}
		if def["resolve"] == "profile" {
			source, profileID = "profile", bp.Text(def["profileId"])
		}
		if profileID != "" {
			requested["profileId"] = profileID
			if rec, err := LoadProfile(b.DB, profileID); err == nil {
				requested["profileName"] = rec.Name
			}
		}
	}
	requested["source"] = source
	requested["nodeModel"] = bp.Text(in["model"])
	if id == "api" {
		return s, errors.New("此配置使用了已移除的内置代理，请改用外部代理")
	}
	provider, err := b.Provider(b.DB, id, bp.Text(value["launchId"]))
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
	options, err := ModelOptions(value)
	if err != nil {
		return s, err
	}
	s.Supplier, err = Connection(b.DB, id, supplierID, model, options.WithDefaults(s.Launch.ModelOptions))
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
	var defaults []string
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
			if defaults == nil {
				defaults, err = modhost.Collect(b.DB, `SELECT id FROM extensions WHERE EXISTS
					(SELECT 1 FROM json_each(body,'$.clients') WHERE value=?) ORDER BY id`, modhost.ScanString, id)
				if err != nil {
					return s, err
				}
			}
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

func (b *Agents) prepareAgent(w *modhost.Action, requested object, outputs []bp.Field, session *Session) (agent.Request, error) {
	var s Session
	var err error
	if pin := w.Definition.SessionInput; pin != "" {
		s, err = ReadSession(b.DB, w.Project.ID, w.Inputs.Values[pin])
		if err == nil {
			// 兼容升级前已经改过项目目录的会话，并重新检查首轮选择的子目录。
			rel, relErr := filepath.Rel(w.Project.Path, s.Dir)
			if relErr != nil || !filepath.IsLocal(rel) {
				return agent.Request{}, errors.New("会话工作目录已不在当前项目内，请重新调用 Agent")
			}
			s.Dir, err = projectcmd.WorkingDir(w.Project.Path, rel)
		}
		requested["source"], requested["session"] = "session", w.Inputs.Values[pin]
		requested["agent"] = s.Value
		requested["mcpMode"], requested["skillMode"] = "session", "session"
	} else {
		s, err = b.newSession(w, requested)
	}
	if err != nil {
		return agent.Request{}, err
	}
	*session = s
	req := agent.Request{
		Keys:  *b.Credentials.Load(),
		Agent: bp.Text(s.Value["provider"]), Model: bp.Text(s.Value["model"]), Dir: s.Dir,
		Supplier: s.Supplier, Launch: s.Launch, SessionID: s.NativeID,
		SessionDir: filepath.Join(b.DataDir, "sessions", s.ID),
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
	if strings.HasPrefix(s.Executable, filepath.Join(b.Installer.Dir, req.Agent)+string(filepath.Separator)) {
		req.Node = b.Installer.NodePath()
	}
	selected := []agent.Summary{}
	for _, key := range []string{"mcp", "skill"} {
		for _, extID := range bp.Decode[[]string](s.Value[key+"Ids"]) {
			ext, err := LoadExtension(b.DB, extID)
			if err != nil || ext.Kind != key {
				requested["extensions"] = selected
				return req, fmt.Errorf("未找到 %s 扩展 %s", key, extID)
			}
			req.Extensions = append(req.Extensions, ext)
			selected = append(selected, ext.Summary)
		}
	}
	requested["extensions"] = selected
	prompt := w.Plan.Prompt(w.Node, w.Inputs.Values)
	if instructions := bp.Text(s.Value["instructions"]); s.NativeID == "" && instructions != "" {
		prompt = instructions + "\n\n" + prompt
	}
	req.Prompt = prompt
	req.ResponseInstructions = Instructions(w.Plan.Catalog, outputs)
	if req.Agent == "codex" {
		req.OutputSchema = Schema(w.Plan.Catalog, outputs)
	}
	requested["prompt"], requested["responseInstructions"] = prompt, req.ResponseInstructions
	req.Log = w.Log
	return req, nil
}

func toolArguments(w *modhost.Action) (object, error) {
	n, in := w.Node, w.Inputs.Values
	schema, _ := n.Config["inputSchema"].(object)
	for _, key := range bp.Decode[[]string](schema["required"]) {
		if _, ok := in[key]; !ok {
			return nil, fmt.Errorf("工具缺少参数 %s", key)
		}
	}
	props, _ := schema["properties"].(object)
	args := maps.Clone(in)
	for _, pin := range w.Plan.Layout[n.ID].Ports {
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

func (b *Agents) Invoke(ctx context.Context, w *modhost.Action) (object, object, *bp.Diagnostic) {
	n := w.Node
	requested := object{}
	var session Session
	record := object{"requested": requested}
	fail := func(err error) (object, object, *bp.Diagnostic) {
		if len(requested) == 0 || w.Definition.Runtime == "call" && requested["extensions"] == nil {
			record = nil
		}
		return object{}, record, &bp.Diagnostic{Code: "call_failed", NodeID: n.ID, Message: err.Error()}
	}
	var outputs []bp.Field
	var req agent.Request
	var server agent.Server
	var args object
	timeout := b.Timeout()
	switch w.Definition.Runtime {
	case "call":
		seconds, _ := w.Inputs.Values["timeout"].(float64)
		if seconds < 0 {
			return fail(errors.New("超时秒数不能小于零"))
		}
		if seconds > 0 {
			timeout = time.Duration(seconds) * time.Second
		}
		requested["timeout"] = timeout.Seconds()
		outputs = n.Fields("outputs")
		prepared, err := b.prepareAgent(w, requested, outputs, &session)
		if err != nil {
			return fail(err)
		}
		req = prepared
	case "tool":
		requested["serverId"], requested["tool"] = n.Str("serverId"), n.Str("tool")
		ext, err := LoadExtension(b.DB, n.Str("serverId"))
		if err != nil || ext.Kind != "mcp" {
			return fail(errors.New("未找到所选 MCP 服务"))
		}
		server = ext.Server.WithKeys(*b.Credentials.Load())
		args, err = toolArguments(w)
		if err != nil {
			return fail(err)
		}
	}
	if err := w.Begin(record); err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if w.Definition.Runtime == "tool" {
		raw, structured, err := server.Call(ctx, w.Project.Path, n.Str("tool"), args)
		out := object{"raw": bp.Render(raw)}
		if err != nil {
			return out, record, &bp.Diagnostic{Code: "tool_failed", NodeID: n.ID, Message: err.Error()}
		}
		schema, _ := n.Config["outputSchema"].(object)
		typ := w.Plan.Layout[n.ID].ValueType()
		val := bp.Decode[any](structured)
		if typ == "text" && schema["type"] != "string" {
			if val == nil {
				val = raw
			}
			val = bp.Render(val)
		}
		if d := w.Plan.Catalog.Check(typ, val); d != nil {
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
		result, err := b.Runner.Run(ctx, req)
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
				out["session"] = object{"id": session.ID}
			}
			return out, record, &bp.Diagnostic{Code: "agent_failed", NodeID: n.ID, Message: reason}
		}
		out, summary, d := Reply(w.Plan.Catalog, n.ID, outputs, result.Text)
		if result.SessionID != "" {
			session.NativeID = result.SessionID
			w.Commit = func(tx *sql.Tx) error { return session.Save(tx, w.Project.ID, time.Now().UnixMilli()) }
			out["session"] = object{"id": session.ID}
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
