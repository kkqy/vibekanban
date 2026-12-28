package wire

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"fmt"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v6/sdk/translator"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Chat 要求一条助手消息列出同轮的全部工具，后面紧跟各自的结果。
// SDK 把 Responses 的并行调用拆成多条消息，Gemini 的结果后面还会多出空用户消息。
func chatHistory(body []byte) []byte {
	var messages []jsontext.Value
	previousRole := ""
	changed := false
	for _, msg := range gjson.GetBytes(body, "messages").Array() {
		role := msg.Get("role").String()
		if role == "user" && previousRole == "tool" && msg.Get("content").String() == "" {
			changed = true
			continue
		}
		if calls := msg.Get("tool_calls"); calls.IsArray() && role == "assistant" && previousRole == "assistant" && msg.Get("content").String() == "" {
			last := len(messages) - 1
			for _, call := range calls.Array() {
				messages[last], _ = sjson.SetRawBytes(messages[last], "tool_calls.-1", []byte(call.Raw))
			}
			changed = true
			continue
		}
		messages = append(messages, jsontext.Value(msg.Raw))
		previousRole = role
	}
	if changed {
		body, _ = sjson.SetBytes(body, "messages", messages)
	}
	return body
}

// Gemini 允许省略调用 ID。SDK 一律重新生成，且部分路径按最后一次调用填结果。
// 只在 Gemini 相关路径上按顺序匹配各协议的调用与结果，优先使用客户端提供的 ID。
type toolField struct {
	path, name, id string
	result         bool
}

func history(format translator.Format, data []byte) []toolField {
	var fields []toolField
	add := func(path string, part gjson.Result, key, name string, result bool) {
		fields = append(fields, toolField{path + "." + key, part.Get(name).String(), part.Get(key).String(), result})
	}
	switch format {
	case gemini:
		for i, msg := range gjson.GetBytes(data, "contents").Array() {
			for j, part := range msg.Get("parts").Array() {
				prefix := fmt.Sprintf("contents.%d.parts.%d.", i, j)
				if call := part.Get("functionCall"); call.Exists() {
					add(prefix+"functionCall", call, "id", "name", false)
				}
				if reply := part.Get("functionResponse"); reply.Exists() {
					add(prefix+"functionResponse", reply, "id", "name", true)
				}
			}
		}
	case codex:
		for i, item := range gjson.GetBytes(data, "input").Array() {
			kind := item.Get("type").String()
			if kind == "function_call" || kind == "function_call_output" {
				add(fmt.Sprintf("input.%d", i), item, "call_id", "name", kind == "function_call_output")
			}
		}
	case claude, chat:
		for i, msg := range gjson.GetBytes(data, "messages").Array() {
			prefix := fmt.Sprintf("messages.%d", i)
			if msg.Get("role").String() == "tool" {
				add(prefix, msg, "tool_call_id", "name", true)
			}
			for j, tool := range msg.Get("tool_calls").Array() {
				add(fmt.Sprintf("%s.tool_calls.%d", prefix, j), tool, "id", "function.name", false)
			}
			for j, part := range msg.Get("content").Array() {
				path := fmt.Sprintf("%s.content.%d", prefix, j)
				switch part.Get("type").String() {
				case "tool_use":
					add(path, part, "id", "name", false)
				case "tool_result":
					add(path, part, "tool_use_id", "name", true)
				}
			}
		}
	}
	return fields
}

func matchHistory(from, to translator.Format, input, body []byte) []byte {
	src, dst := history(from, input), history(to, body)
	pending := map[string][]string{}
	names := map[string]string{}
	for i, field := range src {
		if i >= len(dst) || dst[i].result != field.result {
			break
		}
		target := dst[i]
		id := cmp.Or(field.id, target.id)
		if !field.result {
			pending[field.name] = append(pending[field.name], id)
			names[id] = field.name
		} else if to == gemini {
			// Claude 的 tool_result 仅引用 ID，Gemini 还要求原函数名。
			body, _ = sjson.SetBytes(body, strings.TrimSuffix(target.path, "id")+"name", names[id])
		} else if queue := pending[field.name]; len(queue) > 0 {
			id = cmp.Or(field.id, queue[0])
			pending[field.name] = queue[1:]
		}
		if id != "" && id != target.id {
			body, _ = sjson.SetBytes(body, target.path, id)
		}
	}
	return body
}

// SDK 处理 Gemini 时会忽略显式调用 ID。转换响应时只修正调用标识字段，参数和正文仍由 SDK 处理。
type callIDs struct {
	pending   map[string][]string
	assigned  map[string]string
	chatNames map[string]string
}

func (c *callIDs) collect(provider translator.Format, data []byte) []byte {
	remember := func(name, id string) {
		if name == "" {
			return
		}
		if c.pending == nil {
			c.pending = map[string][]string{}
			c.assigned = map[string]string{}
		}
		c.pending[name] = append(c.pending[name], id)
	}
	root := gjson.ParseBytes(data)
	switch provider {
	case gemini:
		for _, part := range root.Get("candidates.0.content.parts").Array() {
			remember(part.Get("functionCall.name").String(), part.Get("functionCall.id").String())
		}
	case claude:
		remember(root.Get("content_block.name").String(), root.Get("content_block.id").String())
	case codex:
		if root.Get("type").String() == "response.output_item.done" {
			remember(root.Get("item.name").String(), root.Get("item.call_id").String())
		}
		if root.Get("type").String() == "" {
			for _, part := range root.Get("output").Array() {
				remember(part.Get("name").String(), part.Get("call_id").String())
			}
		}
	case chat:
		for _, call := range root.Get("choices.0.message.tool_calls").Array() {
			remember(call.Get("function.name").String(), call.Get("id").String())
		}
		// SDK 按无序映射输出 Gemini 工具块，转换期间用工具序号区分同名并行调用。
		for i, call := range root.Get("choices.0.delta.tool_calls").Array() {
			name := call.Get("function.name").String()
			if name == "" {
				continue
			}
			if c.chatNames == nil {
				c.chatNames = map[string]string{}
			}
			key := fmt.Sprintf("tool_%d", call.Get("index").Int())
			c.chatNames[key] = name
			remember(key, call.Get("id").String())
			data, _ = sjson.SetBytes(data, fmt.Sprintf("choices.0.delta.tool_calls.%d.function.name", i), key)
		}
	}
	return data
}

func (c *callIDs) restore(client translator.Format, output []byte) []byte {
	if c.pending == nil {
		return output
	}
	lines := bytes.Split(output, []byte("\n"))
	for i, line := range lines {
		data, sse := bytes.CutPrefix(line, []byte("data: "))
		if !sse {
			data = line
		}
		if !bytes.HasPrefix(data, []byte("{")) {
			continue
		}
		fix := func(path string, part gjson.Result, key string) {
			old, name := part.Get(key).String(), part.Get("name").String()
			if original := c.chatNames[name]; original != "" {
				data, _ = sjson.SetBytes(data, path+".name", original)
			}
			id := c.assigned[old]
			if queue := c.pending[name]; id == "" && len(queue) > 0 {
				id = queue[0]
				c.pending[name] = queue[1:]
				if old != "" {
					c.assigned[old] = id
				}
			}
			if id != "" {
				data, _ = sjson.SetBytes(data, path+"."+key, id)
			}
		}
		root := gjson.ParseBytes(data)
		switch client {
		case gemini:
			for j, part := range root.Get("candidates.0.content.parts").Array() {
				fix(fmt.Sprintf("candidates.0.content.parts.%d.functionCall", j), part.Get("functionCall"), "id")
			}
		case claude:
			fix("content_block", root.Get("content_block"), "id")
			for j, part := range root.Get("content").Array() {
				fix(fmt.Sprintf("content.%d", j), part, "id")
			}
		case responses:
			fix("item", root.Get("item"), "call_id")
			for _, key := range []string{"output", "response.output"} {
				for j, part := range root.Get(key).Array() {
					fix(fmt.Sprintf("%s.%d", key, j), part, "call_id")
				}
			}
		}
		if sse {
			data = append([]byte("data: "), data...)
		}
		lines[i] = data
	}
	return bytes.Join(lines, []byte("\n"))
}
