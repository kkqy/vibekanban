package agent

import (
	"bytes"
	"cmp"
	"strings"

	"github.com/tidwall/gjson"
)

// 一次写入可能只有半行，也可能带来多个事件。保留原始输出用于现有最终回复解析。
type eventOutput struct {
	out *bytes.Buffer
	pos int
	req Request
}

func (s *eventOutput) Write(p []byte) (int, error) {
	n, err := s.out.Write(p)
	for {
		rest := s.out.Bytes()[s.pos:]
		end := bytes.IndexByte(rest, '\n')
		if end < 0 {
			break
		}
		s.pos += end + 1
		s.emit(string(rest[:end]))
	}
	return n, err
}

func (s *eventOutput) emit(line string) {
	if !gjson.Valid(line) {
		return
	}
	v := gjson.Parse(line)
	send := s.req.Event
	kind := v.Get("type").Str
	if s.req.Agent == "opencode" {
		switch kind {
		case "step_start":
			if id := v.Get("sessionID").Str; id != "" {
				send("session", map[string]any{"nativeId": id})
			}
		case "text":
			send("message", map[string]any{"text": v.Get("part.text").Str, "id": v.Get("part.messageID").Str})
		case "tool_use":
			state := v.Get("part.state")
			target := cmp.Or(state.Get("input.command").Str, state.Get("input.filePath").Str, state.Get("input.url").Str, state.Get("title").Str)
			send("tool", map[string]any{"tool": v.Get("part.tool").Str, "target": target, "status": state.Get("status").Str, "id": v.Get("part.callID").Str, "exitCode": state.Get("metadata.exit").Value()})
		}
		return
	}
	switch kind {
	case "thread.started":
		send("session", map[string]any{"nativeId": v.Get("thread_id").Str})
	case "item.started", "item.completed":
		item := v.Get("item")
		switch item.Get("type").Str {
		case "agent_message":
			if kind == "item.completed" {
				send("message", map[string]any{"text": item.Get("text").Str, "id": item.Get("id").Str})
			}
		case "command_execution", "file_change", "mcp_tool_call", "web_search", "collab_tool_call":
			s.req.codexTool(item, item.Get("type").Str, strings.TrimPrefix(kind, "item."))
		}
	}
}

// exec 和 app-server 使用不同的字段命名，二者都只展示操作摘要。
func (req Request) codexTool(item gjson.Result, kind, phase string) string {
	status := cmp.Or(item.Get("status").Str, phase)
	if status == "inProgress" {
		status = "in_progress"
	}
	target := cmp.Or(item.Get("command").Str, item.Get("tool").Str, item.Get("query").Str)
	if kind == "file_change" {
		target = fileTargets(item.Get("changes"))
	}
	if server := item.Get("server").Str; server != "" {
		target = server + " / " + target
	}
	code := item.Get("exitCode")
	if !code.Exists() {
		code = item.Get("exit_code")
	}
	req.Event("tool", map[string]any{"tool": kind, "target": target, "id": item.Get("id").Str, "status": status, "exitCode": code.Value()})
	return target
}

func fileTargets(changes gjson.Result) string {
	var paths []string
	for _, change := range changes.Array() {
		path := change.Get("path").Str
		switch cmp.Or(change.Get("kind.type").Str, change.Get("kind").Str) {
		case "add":
			path = "新增 " + path
		case "delete":
			path = "删除 " + path
		case "update":
			path = "修改 " + path
			if move := change.Get("kind.move_path").Str; move != "" {
				path += " → " + move
			}
		}
		paths = append(paths, path)
	}
	return strings.Join(paths, "\n")
}
