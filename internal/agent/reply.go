package agent

import (
	"cmp"
	"encoding/json"
	"errors"
	"strings"
)

// 命令行协议只用于提取会话标识和本轮回答。工具事件和推理过程不参与蓝图的具名输出解析。
func parseReply(client, raw string) (Result, error) {
	if client == "claude" || client == "gemini" {
		var v struct {
			Type      string                    `json:"type"`
			SessionID string                    `json:"session_id"`
			Result    string                    `json:"result"`
			Response  string                    `json:"response"`
			IsError   bool                      `json:"is_error"`
			Error     *struct{ Message string } `json:"error"`
		}
		if json.Unmarshal([]byte(raw), &v) == nil {
			if v.IsError {
				return Result{}, errors.New(cmp.Or(v.Result, "Claude Code 调用失败"))
			}
			if v.Error != nil {
				return Result{}, errors.New(cmp.Or(v.Error.Message, "客户端调用失败"))
			}
			if v.SessionID != "" || client == "claude" && v.Type == "result" {
				return Result{Text: strings.TrimSpace(cmp.Or(v.Result, v.Response)), SessionID: v.SessionID}, nil
			}
		}
		// 仅返回文本的自定义启动脚本仍可单次执行。
		return Result{Text: raw}, nil
	}

	var result Result
	var parts strings.Builder
	var messageID string
	for line := range strings.SplitSeq(raw, "\n") {
		var event struct {
			Type      string `json:"type"`
			ThreadID  string `json:"thread_id"`
			SessionID string `json:"sessionID"`
			Item      struct{ Type, Text string }
			Part      struct{ MessageID, Text string }
			Error     struct {
				Message string
				Data    struct{ Message string }
			}
		}
		if json.Unmarshal([]byte(line), &event) != nil {
			continue
		}
		if client == "codex" {
			switch event.Type {
			case "thread.started":
				result.SessionID = event.ThreadID
			case "item.completed":
				if event.Item.Type == "agent_message" {
					// Codex 的最后一条代理消息是最终回答。
					result.Text = event.Item.Text
				}
			case "turn.failed":
				return result, errors.New(cmp.Or(event.Error.Message, "Codex 调用失败"))
			}
		} else {
			result.SessionID = cmp.Or(event.SessionID, result.SessionID)
			switch event.Type {
			case "text":
				// 同一条回答可能分多段输出。调用工具前的说明不属于最终回答。
				if event.Part.MessageID != messageID {
					parts.Reset()
					messageID = event.Part.MessageID
				}
				parts.WriteString(event.Part.Text)
			case "error":
				return result, errors.New(cmp.Or(event.Error.Data.Message, event.Error.Message, "OpenCode 调用失败"))
			}
		}
	}
	if client == "opencode" {
		result.Text = parts.String()
	}
	if result.SessionID == "" && result.Text == "" {
		result.Text = raw
	}
	result.Text = strings.TrimSpace(result.Text)
	return result, nil
}
