// Package wire 在一次请求内转换客户端与供应商的模型协议。
package wire

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"io"

	"github.com/router-for-me/CLIProxyAPI/v6/sdk/translator"
	"github.com/router-for-me/CLIProxyAPI/v6/sdk/translator/builtin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	responses = translator.FormatOpenAIResponse
	claude    = translator.FormatClaude
	gemini    = translator.FormatGemini
	chat      = translator.FormatOpenAI
	codex     = translator.FormatCodex
)

var registry = builtin.Registry()

func init() {
	// v6.10.9 首次生成 Claude 元数据时写包级变量。先串行初始化，实际请求会去掉这些共享标识。
	for _, from := range []translator.Format{responses, gemini} {
		registry.TranslateRequest(from, claude, "", []byte("{}"), false)
	}
}

// Exchange 只保留本次响应转换需要的请求和模型信息。
type Exchange struct {
	Body     []byte
	original []byte
	from, to translator.Format
	model    string
	stream   bool
}

// Convert 生成上游请求。Gemini 的模型和流式选项由调用方放在 URL 中。
func Convert(from, to, model string, stream bool, input []byte) (*Exchange, error) {
	// SDK 将 Responses 客户端和提供 Responses 接口的上游分别称为 OpenAIResponse 和 Codex。
	client := map[string]translator.Format{"responses": responses, "anthropic": claude, "gemini": gemini}[from]
	provider := map[string]translator.Format{"responses": codex, "anthropic": claude, "gemini": gemini, "openai": chat}[to]
	if from == to || !registry.HasResponseTransformer(client, provider) {
		return nil, errors.New("不支持这组模型协议")
	}
	if !jsontext.Value(input).IsValid() || !gjson.ParseBytes(input).IsObject() {
		return nil, errors.New("模型请求格式错误")
	}
	switch client {
	case responses:
		if text := gjson.GetBytes(input, "input"); text.Type == gjson.String && provider == claude {
			input, _ = sjson.SetBytes(input, "input", []map[string]string{{"role": "user", "content": text.String()}})
		}
		// Codex 还会声明命名空间和供应商内置工具。其它协议只能接收普通函数。
		if tools := gjson.GetBytes(input, "tools"); tools.IsArray() {
			var functions []jsontext.Value
			for _, tool := range tools.Array() {
				if tool.Get("type").String() == "function" {
					functions = append(functions, jsontext.Value(tool.Raw))
				}
			}
			if len(functions) == 0 {
				input, _ = sjson.DeleteBytes(input, "tools")
			} else if len(functions) != int(tools.Get("#").Int()) {
				input, _ = sjson.SetBytes(input, "tools", functions)
			}
		}
	case gemini:
		if system := gjson.GetBytes(input, "systemInstruction"); provider != chat && system.Exists() {
			input, _ = sjson.SetRawBytes(input, "system_instruction", []byte(system.Raw))
		}
	case claude:
		if system := gjson.GetBytes(input, "system"); provider == codex && system.Type == gjson.String {
			input, _ = sjson.SetBytes(input, "system", []map[string]string{{"type": "text", "text": system.String()}})
		}
		input, _ = sjson.SetBytes(input, "stream", stream)
	}
	body := registry.TranslateRequest(client, provider, model, input, stream)
	switch provider {
	case chat:
		if client == responses || client == gemini {
			body = chatHistory(body)
		}
	case codex:
		// 通用 Responses 接口不需要 Codex 后端的强制流式和默认推理选项。
		body, _ = sjson.SetBytes(body, "stream", stream)
		body, _ = sjson.DeleteBytes(body, "include")
		body, _ = sjson.DeleteBytes(body, "reasoning")
		limit := gjson.GetBytes(input, "max_tokens")
		if client == gemini {
			limit = gjson.GetBytes(input, "generationConfig.maxOutputTokens")
		}
		if limit.Exists() {
			body, _ = sjson.SetBytes(body, "max_output_tokens", limit.Int())
		}
	case claude:
		body, _ = sjson.DeleteBytes(body, "metadata")
	case gemini:
		body, _ = sjson.DeleteBytes(body, "model")
		// 保留供应商的默认安全设置，去掉 SDK 额外加入的覆盖值。
		body, _ = sjson.DeleteBytes(body, "safetySettings")
	}
	if client == gemini || (provider == gemini && client == claude) {
		body = matchHistory(client, provider, input, body)
	}
	return &Exchange{Body: body, original: input, from: client, to: provider, model: model, stream: stream}, nil
}

var errResponse = errors.New("无法转换模型响应")

// Reply 将供应商的 JSON 或事件流转换回客户端协议，响应状态只在本次调用内使用。
func (e *Exchange) Reply(ctx context.Context, dst io.Writer, src io.Reader) error {
	if e.stream {
		return e.replyStream(ctx, dst, src)
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return err
	}
	if !jsontext.Value(data).IsValid() {
		return errResponse
	}
	reason, err := e.finishReason(data)
	if err != nil {
		return err
	}
	var ids callIDs
	provider := e.to
	if provider == claude {
		// SDK 的 Claude 非流式入口要求完整 SSE 记录。将普通 Messages 对象转成等价的 Chat 消息复用转换器。
		data = claudeCompletion(data)
		provider = chat
	}
	if e.from == gemini || provider == gemini {
		ids.collect(provider, data)
	}
	if provider == codex {
		// SDK 的非流式入口接收最后一条事件，标准接口只返回其中的 response。
		data = append(append([]byte(`{"type":"response.completed","response":`), data...), '}')
	}
	var state any
	output := registry.TranslateNonStream(ctx, provider, e.from, e.model, e.original, e.replyRequest(), data, &state)
	output = ids.restore(e.from, output)
	output = e.restoreFinish(output, reason)
	if !jsontext.Value(output).IsValid() {
		return errResponse
	}
	_, err = dst.Write(output)
	return err
}

// SDK 从这个参数回填 Responses 回复中的工具和指令，应使用客户端的字段格式。
func (e *Exchange) replyRequest() []byte {
	if e.from == responses {
		return e.original
	}
	return e.Body
}
