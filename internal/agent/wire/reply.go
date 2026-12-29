package wire

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net/http"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func claudeCompletion(data []byte) []byte {
	root := gjson.ParseBytes(data)
	var text, thinking strings.Builder
	var calls []any
	for _, part := range root.Get("content").Array() {
		switch part.Get("type").String() {
		case "text":
			text.WriteString(part.Get("text").String())
		case "thinking":
			thinking.WriteString(part.Get("thinking").String())
		case "tool_use":
			calls = append(calls, map[string]any{
				"id": part.Get("id").String(), "type": "function",
				"function": map[string]string{"name": part.Get("name").String(), "arguments": part.Get("input").Raw},
			})
		}
	}
	reason := "stop"
	switch root.Get("stop_reason").String() {
	case "tool_use":
		reason = "tool_calls"
	case "max_tokens":
		reason = "length"
	}
	input, output := root.Get("usage.input_tokens").Int(), root.Get("usage.output_tokens").Int()
	message := map[string]any{
		"role": "assistant", "content": text.String(), "reasoning_content": thinking.String(), "tool_calls": calls,
	}
	result, _ := json.Marshal(map[string]any{
		"id": root.Get("id").String(), "object": "chat.completion", "model": root.Get("model").String(),
		"choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": reason}},
		"usage":   map[string]int64{"prompt_tokens": input, "completion_tokens": output, "total_tokens": input + output},
	})
	return result
}

func (e *Exchange) replyStream(ctx context.Context, dst io.Writer, src io.Reader) error {
	var state any
	var ids callIDs
	var reason string
	flusher, _ := dst.(http.Flusher)
	emit := func(data []byte) error {
		if e.from == gemini || e.to == gemini {
			data = ids.collect(e.to, data)
		}
		// Gemini 转换器需要裸 JSON，其余上游的转换器读取一条 data 行。
		completed := e.to == codex && gjson.GetBytes(data, "type").String() == "response.completed"
		if e.to != gemini {
			data = append([]byte("data: "), data...)
		}
		chunks := registry.TranslateStream(ctx, e.to, e.from, e.model, e.original, e.replyRequest(), data, &state)
		for i, chunk := range chunks {
			chunk = ids.restore(e.from, bytes.TrimSpace(chunk))
			if len(chunk) == 0 {
				continue
			}
			if e.from == gemini {
				// SDK 会在工具块和整条消息结束时各发一次 STOP，统一在最后一个候选块结束。
				if e.to == codex {
					chunk, _ = sjson.DeleteBytes(chunk, "createTime")
					if i == len(chunks)-1 && completed {
						chunk, _ = sjson.SetBytes(chunk, "candidates.0.finishReason", "STOP")
					} else {
						chunk, _ = sjson.DeleteBytes(chunk, "candidates.0.finishReason")
					}
				} else if e.to == claude && gjson.GetBytes(chunk, "candidates.0.content.parts.0.functionCall").Exists() {
					chunk, _ = sjson.DeleteBytes(chunk, "candidates.0.finishReason")
				}
			}
			chunk = e.restoreFinish(chunk, reason)
			if e.from == gemini {
				chunk = append([]byte("data: "), chunk...)
			}
			if _, err := dst.Write(append(chunk, '\n', '\n')); err != nil {
				return err
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		return nil
	}

	// 按事件组装 data 行。工具参数可能超过 Scanner 的默认行长。
	reader := bufio.NewReader(src)
	var data []byte
	var messageDelta []byte
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		line, err := reader.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return err
		}
		line = bytes.TrimRight(line, "\r\n")
		if part, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			if len(data) > 0 {
				data = append(data, '\n')
			}
			data = append(data, bytes.TrimSpace(part)...)
		}
		if (len(line) == 0 || err == io.EOF) && len(data) > 0 {
			if bytes.Equal(data, []byte("[DONE]")) {
				break
			}
			if !jsontext.Value(data).IsValid() {
				return errResponse
			}
			finish, err := e.finishReason(data)
			if err != nil {
				return err
			}
			if finish != "" {
				reason = finish
			}
			// Claude 的 message_delta 携带结束原因，收到 message_stop 后才能发送给客户端。
			if e.to == claude && finish != "" {
				messageDelta, data = data, nil
				continue
			}
			if e.to == claude && gjson.GetBytes(data, "type").Str == "message_stop" {
				if messageDelta == nil {
					return errResponse
				}
				if err := emit(messageDelta); err != nil {
					return err
				}
				messageDelta = nil
			}
			if e.to == codex && e.from == gemini && gjson.GetBytes(data, "type").Str == "response.incomplete" {
				// Gemini 转换器只处理 completed，输出时再恢复原始结束原因。
				data, _ = sjson.SetBytes(data, "type", "response.completed")
			}
			if e.to == chat && e.from == gemini && gjson.GetBytes(data, "choices.0.finish_reason").Raw == "null" {
				// Chat 的首块经常只有角色，不能把 null 当作结束原因。
				data, _ = sjson.DeleteBytes(data, "choices.0.finish_reason")
			}
			if e.to == gemini && e.from == claude && gjson.GetBytes(data, "candidates.0.finishReason").Exists() && !gjson.GetBytes(data, "usageMetadata.candidatesTokenCount").Exists() {
				// SDK 仅在收到候选令牌数时关闭 Claude 的最后一个内容块。
				data, _ = sjson.SetBytes(data, "usageMetadata.candidatesTokenCount", 0)
			}
			if err := emit(data); err != nil {
				return err
			}
			data = nil
		}
		if err == io.EOF {
			break
		}
	}
	if reason == "" || messageDelta != nil {
		return errResponse
	}
	// Chat 在 [DONE] 时合并最后的用量，Gemini 以 EOF 结束。只向 SDK 通知一次。
	if e.to == chat || e.to == gemini {
		return emit([]byte("[DONE]"))
	}
	return nil
}
