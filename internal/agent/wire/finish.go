package wire

import (
	"bytes"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// 在 SDK 转换前识别上游结束原因。中间事件没有结束原因，不能仅凭 EOF 或 [DONE] 宣告完成。
func (e *Exchange) finishReason(data []byte) (string, error) {
	root := gjson.ParseBytes(data)
	if root.Get("error.message").Exists() || root.Get("type").Str == "error" {
		return "", errResponse
	}
	var reason string
	switch e.to {
	case chat:
		reason = root.Get("choices.0.finish_reason").Str
	case gemini:
		reason = root.Get("candidates.0.finishReason").Str
	case claude:
		if e.stream {
			reason = root.Get("delta.stop_reason").Str
		} else {
			reason = root.Get("stop_reason").Str
		}
	case codex:
		kind := root.Get("type").Str
		if e.stream {
			switch kind {
			case "response.failed", "response.cancelled":
				return "", errResponse
			case "response.completed", "response.incomplete":
				root = root.Get("response")
			default:
				return "", nil
			}
		}
		status := root.Get("status").Str
		if status == "incomplete" || kind == "response.incomplete" {
			reason = root.Get("incomplete_details.reason").Str
			if reason == "" {
				return "", errResponse
			}
		} else if status == "completed" || status == "" && (e.stream || root.Get("output").IsArray()) {
			return "completed", nil
		} else {
			return "", errResponse
		}
	}
	switch reason {
	case "":
		if e.stream {
			return "", nil
		}
	case "stop", "tool_calls", "function_call", "end_turn", "tool_use", "stop_sequence", "STOP":
		return "completed", nil
	case "max_output_tokens", "length", "max_tokens", "MAX_TOKENS":
		return "max_output_tokens", nil
	case "content_filter", "refusal", "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII":
		return "content_filter", nil
	}
	return "", errResponse
}

// SDK 会把部分截断回复改写成正常结束，尤其在回复中包含工具调用时。
func (e *Exchange) restoreFinish(chunk []byte, reason string) []byte {
	if reason == "" || reason == "completed" {
		return chunk
	}
	if e.from == gemini {
		if gjson.GetBytes(chunk, "candidates.0.finishReason").Exists() {
			finish := "MAX_TOKENS"
			if reason == "content_filter" {
				finish = "SAFETY"
			}
			chunk, _ = sjson.SetBytes(chunk, "candidates.0.finishReason", finish)
		}
		return chunk
	}
	// Claude 的同一块里可能有多条事件。仅修改最后的消息状态，保留正文和工具参数。
	lines := bytes.Split(chunk, []byte("\n"))
	for i, line := range lines {
		data := line
		if e.stream {
			if bytes.Equal(line, []byte("event: response.completed")) {
				lines[i] = []byte("event: response.incomplete")
				continue
			}
			var ok bool
			if data, ok = bytes.CutPrefix(line, []byte("data: ")); !ok {
				continue
			}
		}
		switch e.from {
		case responses:
			prefix := ""
			if e.stream {
				if gjson.GetBytes(data, "type").Str != "response.completed" {
					continue
				}
				data, _ = sjson.SetBytes(data, "type", "response.incomplete")
				prefix = "response."
			}
			data, _ = sjson.SetBytes(data, prefix+"status", "incomplete")
			data, _ = sjson.SetBytes(data, prefix+"incomplete_details.reason", reason)
		case claude:
			path := "stop_reason"
			if e.stream {
				if gjson.GetBytes(data, "type").Str != "message_delta" {
					continue
				}
				path = "delta.stop_reason"
			}
			stop := "max_tokens"
			if reason == "content_filter" {
				stop = "refusal"
			}
			data, _ = sjson.SetBytes(data, path, stop)
		}
		if e.stream {
			data = append([]byte("data: "), data...)
		}
		lines[i] = data
	}
	return bytes.Join(lines, []byte("\n"))
}
