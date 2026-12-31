package agent

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kkqy/vibekanban/internal/projectcmd"
	"github.com/tidwall/gjson"
)

// 通信中断时，宿主无法判断在途操作的结果。
var ErrDisconnected = errors.New("Codex 交互连接已关闭")

// 每次调用通过标准输入输出连接独立的 Codex 进程。客户端请求与当前轮次一起结束。
func runCodexServer(ctx context.Context, req Request, command, model string, flags, env []string, diag *diagnostics) (Result, error) {
	type obj = map[string]any
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := clientCommand(ctx, command, req.Node, flags...)
	cmd.Env, cmd.Dir, cmd.Stderr = env, req.Dir, diag
	cmd.WaitDelay = 2 * time.Second
	projectcmd.CancelWithChildren(cmd)
	var result Result
	in, err := cmd.StdinPipe()
	if err != nil {
		return result, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return result, err
	}
	if err = cmd.Start(); err != nil {
		return result, err
	}
	defer func() { in.Close(); cancel(); cmd.Wait(); diag.flush() }()
	lines := make(chan string)
	go func() {
		defer close(lines)
		reader := bufio.NewReader(out)
		for {
			line, err := reader.ReadString('\n')
			if line != "" {
				select {
				case lines <- line:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	send := func(message obj) error {
		data, err := json.Marshal(message)
		if err != nil {
			return err
		}
		_, err = in.Write(append(data, '\n'))
		if err != nil {
			return fmt.Errorf("%w：%v", ErrDisconnected, err)
		}
		return nil
	}
	invoke := func(id int, method string, params obj) error {
		return send(obj{"id": id, "method": method, "params": params})
	}
	input := func(text string) []obj { return []obj{{"type": "text", "text": text, "text_elements": []string{}}} }
	err = invoke(1, "initialize", obj{"clientInfo": obj{"name": "vibekanban", "version": "1.0.0"}, "capabilities": obj{"experimentalApi": true}})
	var turn string
	resets := map[string]int64{}
	targets := map[string]string{}
	var answering Input
	seq := 10
	pending := map[int]Input{}
	var questions []gjson.Result
	show := func() error {
		q := questions[0]
		p := q.Get("params")
		data := obj{"nativeRequest": q.Get("id").Raw, "turnId": turn, "method": q.Get("method").Str, "reason": p.Get("reason").Str}
		switch q.Get("method").Str {
		case "item/tool/requestUserInput":
			var fields []obj
			for _, field := range p.Get("questions").Array() {
				if field.Get("isSecret").Bool() {
					return errors.New("请在客户端处理需要保密的输入")
				}
				var options []string
				for _, option := range field.Get("options").Array() {
					options = append(options, diag.clean(option.Get("label").Str))
				}
				fields = append(fields, obj{"id": field.Get("id").Str, "label": diag.clean(field.Get("question").Str), "options": options})
			}
			data["fields"] = fields
			data["text"] = "Codex 需要补充信息"
		case "item/fileChange/requestApproval":
			target := targets[p.Get("itemId").Str]
			if root := p.Get("grantRoot").Str; root != "" {
				target += "\n申请在本次会话内写入目录：" + root
			}
			if target == "" {
				return errors.New("Codex 未提供待修改的文件或目录，无法确认本次操作")
			}
			data["text"] = "允许修改以下文件？\n" + target
		case "item/commandExecution/requestApproval":
			command := cmp.Or(p.Get("command").Str, targets[p.Get("itemId").Str])
			if command == "" && p.Get("networkApprovalContext.host").Str == "" {
				return errors.New("Codex 未提供待执行的命令或访问目标，无法确认本次操作")
			}
			data["text"] = commandApproval(p, command)
		}
		req.Event("approval", data)
		return nil
	}
	for err == nil {
		select {
		case <-ctx.Done():
			return result, ctx.Err()
		case control := <-req.Control:
			if control.RequestID == "" {
				seq++
				pending[seq] = control
				err = invoke(seq, "turn/steer", obj{"threadId": result.SessionID, "expectedTurnId": turn, "input": input(control.Text)})
				continue
			}
			if answering.RequestID != "" || len(questions) == 0 || questions[0].Get("id").Raw != control.RequestID {
				control.Done <- errors.New("该请求已结束")
				continue
			}
			q := questions[0]
			response := obj{}
			if q.Get("method").Str == "item/tool/requestUserInput" {
				answers := obj{}
				for _, item := range q.Get("params.questions").Array() {
					id := item.Get("id").Str
					text, _ := control.Values[id].(string)
					answers[id] = obj{"answers": []string{text}}
				}
				response["answers"] = answers
			} else {
				response["decision"] = control.Values["decision"]
			}
			err = send(obj{"id": q.Get("id").Value(), "result": response})
			if err != nil {
				control.Done <- err
			} else {
				// 写入管道并不表示已处理，等待 Codex 确认对应请求。
				answering = control
			}
		case line, ok := <-lines:
			if !ok {
				return result, ErrDisconnected
			}
			v := gjson.Parse(line)
			p := v.Get("params")
			method := v.Get("method").Str
			if method == "" {
				id := int(v.Get("id").Int())
				var problem error
				if msg := v.Get("error.message").Str; msg != "" {
					problem = errors.New(diag.clean(msg))
				}
				if c, ok := pending[id]; ok {
					delete(pending, id)
					if problem == nil && v.Get("result.turnId").Str != turn {
						problem = errors.New("Codex 未确认本轮补充要求")
					}
					if problem == nil {
						req.Event("supplement", obj{"text": c.Text})
					}
					c.Done <- problem
					continue
				}
				if problem != nil {
					result.readLimit(v.Get("error"))
					return result, problem
				}
				switch id {
				case 1:
					if err = send(obj{"method": "initialized", "params": obj{}}); err != nil {
						break
					}
					method := "thread/start"
					params := obj{"cwd": req.Dir, "approvalPolicy": "on-request", "sandbox": "workspace-write", "approvalsReviewer": "user"}
					if model != "" {
						params["model"] = model
					}
					if req.SessionID != "" {
						method = "thread/resume"
						params["threadId"] = req.SessionID
					}
					err = invoke(2, method, params)
				case 2:
					result.SessionID = v.Get("result.thread.id").Str
					result.Model = v.Get("result.model").Str
					if result.SessionID == "" || req.SessionID != "" && req.SessionID != result.SessionID {
						return Result{}, errors.New("Codex 未打开指定的会话")
					}
					req.Event("session", obj{"nativeId": result.SessionID})
					params := obj{"threadId": result.SessionID, "input": input(req.Prompt)}
					if len(req.OutputSchema) > 0 {
						params["outputSchema"] = gjson.ParseBytes(req.OutputSchema).Value()
					}
					err = invoke(3, "turn/start", params)
				case 3:
					turn = v.Get("result.turn.id").Str
					if turn != "" {
						req.Event("live", obj{"available": true})
					}
				}
				continue
			}
			if thread := p.Get("threadId").Str; thread != "" && thread != result.SessionID {
				continue
			}
			// 恢复会话时，启动新轮次之前还会重发上一轮的用量。
			if id := p.Get("turnId").Str; id != "" && id != turn {
				continue
			}
			switch method {
			case "serverRequest/resolved":
				if len(questions) == 0 || questions[0].Get("id").Raw != p.Get("requestId").Raw {
					continue
				}
				if answering.RequestID == "" {
					return result, errors.New("Codex 已关闭当前请求")
				}
				req.Event("decision", obj{"text": answering.Text, "nativeRequest": answering.RequestID})
				answering.Done <- nil
				answering = Input{}
				questions = questions[1:]
				if len(questions) > 0 {
					err = show()
				}
			case "item/fileChange/patchUpdated":
				targets[p.Get("itemId").Str] = fileTargets(p.Get("changes"))
			case "item/commandExecution/requestApproval", "item/fileChange/requestApproval", "item/tool/requestUserInput":
				questions = append(questions, v)
				if len(questions) == 1 {
					err = show()
				}
			case "item/started", "item/completed":
				item := p.Get("item")
				switch item.Get("type").Str {
				case "agentMessage":
					if method == "item/completed" {
						result.Text = diag.clean(item.Get("text").Str)
						req.Event("message", obj{"text": result.Text, "id": item.Get("id").Str})
					}
				case "commandExecution", "fileChange", "mcpToolCall", "webSearch", "collabAgentToolCall":
					kind := map[string]string{"commandExecution": "command_execution", "fileChange": "file_change", "mcpToolCall": "mcp_tool_call", "webSearch": "web_search", "collabAgentToolCall": "collab_tool_call"}[item.Get("type").Str]
					target := req.codexTool(item, kind, strings.TrimPrefix(method, "item/"))
					id := item.Get("id").Str
					if method == "item/started" {
						targets[id] = target
					} else {
						delete(targets, id)
					}
				}
			case "thread/tokenUsage/updated":
				// total 包含会话前几轮，last 只包含本次模型响应。一轮可能多次调用模型。
				result.addUsage("app-server", p.Get("tokenUsage.last"))
			case "account/rateLimits/updated":
				for _, key := range []string{"primary", "secondary"} {
					window := p.Get("rateLimits." + key)
					if window.Get("usedPercent").Type == gjson.Number {
						delete(resets, key)
						if window.Get("usedPercent").Float() >= 100 {
							resets[key] = window.Get("resetsAt").Int()
						}
						req.Event("quota", obj{"window": key, "usedPercent": window.Get("usedPercent").Float(), "minutes": window.Get("windowDurationMins").Int(), "resetsAt": window.Get("resetsAt").Int()})
					}
				}
			case "turn/completed":
				if turn != "" && p.Get("turn.id").Str != turn {
					continue
				}
				if p.Get("turn.status").Str != "completed" {
					result.readLimit(p.Get("turn.error"))
					if result.Limit == "quota" && result.ResetsAt == 0 {
						result.ResetsAt = max(resets["primary"], resets["secondary"])
					}
					return result, errors.New(cmp.Or(diag.clean(p.Get("turn.error.message").Str), "Codex 未完成本轮"))
				}
				return result, nil
			default:
				if v.Get("id").Exists() {
					err = send(obj{"id": v.Get("id").Value(), "error": obj{"code": -32601, "message": "看板尚未支持该请求"}})
				}
			}
		}
	}
	return result, err
}

// 网络审批可能只有主机，命令的额外文件权限可能同时包含读取和写入。
func commandApproval(p gjson.Result, command string) string {
	var lines []string
	if network := p.Get("networkApprovalContext"); network.IsObject() {
		lines = append(lines, "允许本次网络访问？", network.Get("protocol").Str+"://"+network.Get("host").Str)
	} else if p.Get("kind").Str == "writeStdin" {
		lines = append(lines, "允许本次向终端发送输入？")
	} else {
		lines = append(lines, "允许本次运行命令？")
	}
	if command != "" {
		lines = append(lines, command)
	}
	if cwd := p.Get("cwd").Str; cwd != "" {
		lines = append(lines, "目录："+cwd)
	}
	if p.Get("additionalPermissions.network.enabled").Bool() {
		lines = append(lines, "额外权限：允许联网")
	}
	fs := p.Get("additionalPermissions.fileSystem")
	actions := map[string]string{"read": "读取", "write": "写入", "deny": "禁止访问"}
	for _, access := range []string{"read", "write"} {
		for _, path := range fs.Get(access).Array() {
			lines = append(lines, actions[access]+"："+path.Str)
		}
	}
	for _, entry := range fs.Get("entries").Array() {
		path := entry.Get("path")
		target := cmp.Or(path.Get("path").Str, path.Get("pattern").Str)
		if path.Get("type").Str == "special" {
			kind := path.Get("value.kind").Str
			label := map[string]string{"root": "根目录", "project_roots": "项目目录", "tmpdir": "临时目录", "slash_tmp": "系统临时目录", "minimal": "最小系统路径"}
			target = cmp.Or(label[kind], path.Get("value.path").Str, kind)
			if sub := path.Get("value.subpath").Str; sub != "" {
				target += "/" + sub
			}
		}
		lines = append(lines, actions[entry.Get("access").Str]+"："+target)
	}
	return strings.Join(lines, "\n")
}
