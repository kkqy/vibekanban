package agent

import (
	"cmp"
	"encoding/json/jsontext"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/tidwall/gjson"
)

// 输入包含缓存读写，输出包含推理。各客户端的明细有的已计入总数，有的单独报告。
func (r *Result) addUsage(client string, tokens gjson.Result) {
	if !tokens.IsObject() {
		return
	}
	usage := map[string]int64{}
	collect := func(name, field string, extra ...string) {
		if value := tokens.Get(field); value.Type == gjson.Number {
			usage[name] = value.Int()
			for _, key := range extra {
				usage[name] += tokens.Get(key).Int()
			}
		}
	}
	switch client {
	case "codex":
		collect("inputTokens", "input_tokens")
		collect("outputTokens", "output_tokens")
		collect("cachedInputTokens", "cached_input_tokens")
		collect("reasoningTokens", "reasoning_output_tokens")
		collect("totalTokens", "total_tokens")
	case "app-server":
		collect("inputTokens", "inputTokens")
		collect("outputTokens", "outputTokens")
		collect("cachedInputTokens", "cachedInputTokens")
		collect("cacheWriteTokens", "cacheWriteInputTokens")
		collect("reasoningTokens", "reasoningOutputTokens")
		collect("totalTokens", "totalTokens")
	case "claude":
		collect("inputTokens", "input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")
		collect("outputTokens", "output_tokens")
		collect("cachedInputTokens", "cache_read_input_tokens")
		collect("cacheWriteTokens", "cache_creation_input_tokens")
		collect("reasoningTokens", "thinking_tokens")
		collect("totalTokens", "total_tokens")
	case "modelUsage":
		collect("inputTokens", "inputTokens", "cacheReadInputTokens", "cacheCreationInputTokens")
		collect("outputTokens", "outputTokens")
		collect("cachedInputTokens", "cacheReadInputTokens")
		collect("cacheWriteTokens", "cacheCreationInputTokens")
		collect("reasoningTokens", "thinkingTokens")
	case "gemini":
		if tokens.Get("prompt").Exists() {
			collect("inputTokens", "prompt")
		} else {
			collect("inputTokens", "input", "cached")
		}
		collect("outputTokens", "candidates", "thoughts")
		collect("cachedInputTokens", "cached")
		collect("reasoningTokens", "thoughts")
		collect("totalTokens", "total")
	case "opencode":
		collect("inputTokens", "input", "cache.read", "cache.write")
		collect("outputTokens", "output", "reasoning")
		collect("cachedInputTokens", "cache.read")
		collect("cacheWriteTokens", "cache.write")
		collect("reasoningTokens", "reasoning")
		collect("totalTokens", "total")
	}
	input, hasInput := usage["inputTokens"]
	output, hasOutput := usage["outputTokens"]
	if _, hasTotal := usage["totalTokens"]; !hasTotal && hasInput && hasOutput {
		usage["totalTokens"] = input + output
	}
	if r.Usage == nil {
		r.Usage = usage
		return
	}
	for name, count := range usage {
		r.Usage[name] += count
	}
}

// 只根据客户端结构化错误判定。普通 429、网络断开和自由文本不推测套餐剩余量。
func (r *Result) readLimit(v gjson.Result) {
	for _, key := range []string{"codexErrorInfo", "code", "type", "data.code", "data.type"} {
		switch v.Get(key).Str {
		case "usageLimitExceeded", "usage_limit_reached", "insufficient_quota", "quota_exceeded":
			r.Limit = "quota"
		case "rateLimitExceeded", "rate_limit_exceeded", "rate_limit_error", "rate_limit":
			r.Limit = "rate"
		default:
			continue
		}
		break
	}
	if r.Limit != "" {
		for _, key := range []string{"resets_at", "resetsAt", "reset_at", "data.resets_at", "data.resetsAt", "data.reset_at"} {
			if ts := v.Get(key).Int(); ts > 0 {
				r.ResetsAt = ts
				break
			}
		}
	}
}

// 工具事件和推理过程不参与蓝图的具名输出解析。
func parseReply(client, raw string) (Result, error) {
	var result Result
	if client == "claude" || client == "gemini" {
		if jsontext.Value(raw).IsValid() {
			v := gjson.Parse(raw)
			result.Model = v.Get("model").Str
			models := v.Get("modelUsage").Map()
			if client == "gemini" {
				models = v.Get("stats.models").Map()
				for _, model := range models {
					result.addUsage(client, model.Get("tokens"))
				}
			} else {
				result.addUsage(client, v.Get("usage"))
				// modelUsage 与 usage 有重叠，总量优先使用客户端汇总，缺少的明细才取各模型之和。
				var details Result
				for _, model := range models {
					details.addUsage("modelUsage", model)
				}
				if len(details.Usage) > 0 {
					maps.Copy(details.Usage, result.Usage)
					result.Usage = details.Usage
				}
			}
			if result.Model == "" {
				result.Model = strings.Join(slices.Sorted(maps.Keys(models)), "、")
			}
			result.readLimit(v.Get("error"))
			if result.Limit != "" {
				result.SessionID = v.Get("session_id").Str
			}
			if v.Get("is_error").Bool() {
				return result, errors.New(cmp.Or(v.Get("result").Str, "Claude Code 调用失败"))
			}
			if err := v.Get("error"); err.IsObject() {
				return result, errors.New(cmp.Or(err.Get("message").Str, "客户端调用失败"))
			}
			result.SessionID = v.Get("session_id").Str
			if result.SessionID != "" || client == "claude" && v.Get("type").Str == "result" ||
				client == "gemini" && v.Get("stats").Exists() {
				result.Text = strings.TrimSpace(cmp.Or(v.Get("result").Str, v.Get("response").Str))
				return result, nil
			}
		}
		// 仅返回文本的自定义启动脚本仍可单次执行。
		return Result{Text: raw}, nil
	}

	var parts strings.Builder
	var messageID string
	for line := range strings.SplitSeq(raw, "\n") {
		if !jsontext.Value(line).IsValid() {
			continue
		}
		event := gjson.Parse(line)
		kind := event.Get("type").Str
		if kind == "turn.failed" || client == "opencode" && kind == "error" {
			result.readLimit(event.Get("error"))
		}
		if client == "codex" {
			switch kind {
			case "thread.started":
				result.SessionID = event.Get("thread_id").Str
			case "item.completed":
				if event.Get("item.type").Str == "agent_message" {
					// Codex 的最后一条代理消息是最终回答。
					result.Text = event.Get("item.text").Str
				}
			case "turn.completed", "turn.failed":
				result.addUsage(client, event.Get("usage"))
			}
			result.Model = cmp.Or(event.Get("model").Str, result.Model)
			if kind == "turn.failed" {
				return result, errors.New(cmp.Or(event.Get("error.message").Str, "Codex 调用失败"))
			}
		} else {
			result.SessionID = cmp.Or(event.Get("sessionID").Str, result.SessionID)
			switch kind {
			case "step_start", "step_finish":
				result.Model = cmp.Or(event.Get("part.modelID").Str, event.Get("part.model").Str, event.Get("modelID").Str, event.Get("model").Str, result.Model)
				if kind == "step_finish" {
					result.addUsage(client, event.Get("part.tokens"))
				}
			case "text":
				// 同一条回答可能分多段输出。调用工具前的说明不属于最终回答。
				if id := event.Get("part.messageID").Str; id != messageID {
					parts.Reset()
					messageID = id
				}
				parts.WriteString(event.Get("part.text").Str)
			case "error":
				return result, errors.New(cmp.Or(event.Get("error.data.message").Str, event.Get("error.message").Str, "OpenCode 调用失败"))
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
