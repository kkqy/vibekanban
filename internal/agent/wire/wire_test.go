package wire

import (
	"bytes"
	"encoding/json/jsontext"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

var requests = map[string]string{
	"responses": `{"model":"alias","instructions":"guide","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hello"}]},{"type":"function_call","name":"lookup","call_id":"call_test","arguments":"{\"q\":1}"},{"type":"function_call_output","call_id":"call_test","output":"found"}],"tools":[{"type":"function","name":"lookup","description":"search","parameters":{"type":"object"}},{"type":"namespace","name":"mcp"},{"type":"web_search"}]}`,
	"gemini":    `{"systemInstruction":{"parts":[{"text":"guide"}]},"contents":[{"role":"user","parts":[{"text":"hello"}]},{"role":"model","parts":[{"functionCall":{"id":"call_test","name":"lookup","args":{"q":1}}}]},{"role":"user","parts":[{"functionResponse":{"id":"call_test","name":"lookup","response":{"result":"found"}}}]}],"tools":[{"functionDeclarations":[{"name":"lookup","description":"search","parameters":{"type":"object"}}]}]}`,
	"anthropic": `{"model":"alias","system":"guide","max_tokens":1024,"messages":[{"role":"user","content":"hello"},{"role":"assistant","content":[{"type":"tool_use","id":"call_test","name":"lookup","input":{"q":1}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_test","content":"found"}]}],"tools":[{"name":"lookup","description":"search","input_schema":{"type":"object"}}]}`,
}
var replies = map[string]string{
	"responses": `{"id":"resp_123","model":"real","output":[{"type":"message","content":[{"type":"output_text","text":"sample-text"}]},{"type":"function_call","id":"fc_123","call_id":"call_123","name":"lookup","arguments":"{\"q\":1}"}]}`,
	"gemini":    `{"responseId":"resp_123","modelVersion":"real","candidates":[{"content":{"role":"model","parts":[{"text":"sample-text"},{"functionCall":{"id":"call_123","name":"lookup","args":{"q":1}}}]},"finishReason":"STOP"}]}`,
	"anthropic": `{"id":"resp_123","model":"real","type":"message","role":"assistant","content":[{"type":"text","text":"sample-text"},{"type":"tool_use","id":"call_123","name":"lookup","input":{"q":1}}],"stop_reason":"tool_use"}`,
	"openai":    `{"id":"resp_123","model":"real","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"sample-text","tool_calls":[{"id":"call_123","type":"function","function":{"name":"lookup","arguments":"{\"q\":1}"}}]},"finish_reason":"tool_calls"}]}`,
}

var streams = map[string][]string{
	"openai": {
		`{"id":"resp_123","model":"real","choices":[{"index":0,"delta":{"role":"assistant","content":"sample-text"},"finish_reason":null}]}`,
		`{"id":"resp_123","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_123","type":"function","function":{"name":"lookup","arguments":"{\"q\":"}}]}}]}`,
		`{"id":"resp_123","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1}"}}]}}]}`,
		`{"id":"resp_123","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
		`{"id":"resp_123","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14}}`,
		"[DONE]",
	},
	"anthropic": {
		`{"type":"message_start","message":{"id":"resp_123","model":"real","role":"assistant","content":[]}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"sample-text"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"call_123","name":"lookup","input":{}}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"q\":"}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"1}"}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":4}}`,
		`{"type":"message_stop"}`,
	},
	"responses": {
		`{"type":"response.created","response":{"id":"resp_123","model":"real"}}`,
		`{"type":"response.content_part.added","part":{"type":"output_text","text":""}}`,
		`{"type":"response.output_text.delta","delta":"sample-text"}`,
		`{"type":"response.content_part.done","part":{"type":"output_text","text":"sample-text"}}`,
		`{"type":"response.output_item.added","item":{"type":"function_call","id":"fc_123","call_id":"call_123","name":"lookup","arguments":""}}`,
		`{"type":"response.function_call_arguments.delta","item_id":"fc_123","delta":"{\"q\":"}`,
		`{"type":"response.function_call_arguments.delta","item_id":"fc_123","delta":"1}"}`,
		`{"type":"response.output_item.done","item":{"type":"function_call","id":"fc_123","call_id":"call_123","name":"lookup","arguments":"{\"q\":1}"}}`,
		`{"type":"response.completed","response":` + replies["responses"] + "}",
	},
	"gemini": {replies["gemini"]},
}

type recording struct {
	bytes.Buffer
	flushes int
}

func (r *recording) Flush() { r.flushes++ }

func TestExchange(t *testing.T) {
	for from, input := range requests {
		for to, reply := range replies {
			if from == to {
				continue
			}
			t.Run(from+"-"+to, func(t *testing.T) {
				t.Parallel()
				for _, stream := range []bool{false, true} {
					x, err := Convert(from, to, "real", stream, []byte(input))
					if err != nil {
						t.Fatal(err)
					}
					body := gjson.ParseBytes(x.Body)
					for _, want := range []string{"guide", "found", "hello"} {
						if !bytes.Contains(x.Body, []byte(want)) {
							t.Errorf("请求缺少 %s %s", want, x.Body)
						}
					}
					if !jsontext.Value(x.Body).IsValid() || body.Get("tools.#").Int() != 1 || body.Get("metadata").Exists() || body.Get("safetySettings").Exists() {
						t.Errorf("请求字段错误 %s", x.Body)
					}
					if to != "gemini" && (body.Get("model").String() != "real" || body.Get("stream").Bool() != stream) {
						t.Errorf("模型或流式设置错误 %s", x.Body)
					}
					if bytes.Count(x.Body, []byte("call_test")) != 2 {
						t.Errorf("请求调用 ID 错误 %s", x.Body)
					}
					src := reply
					if stream {
						src = ": 心跳\r\n\r\ndata: " + strings.Join(streams[to], "\r\n\r\ndata: ") + "\r\n\r\n"
					}
					var dst recording
					if err := x.Reply(t.Context(), &dst, strings.NewReader(src)); err != nil {
						t.Fatalf("响应转换失败 %v %s", err, src)
					}

					if !strings.Contains(dst.String(), `"sample-text"`) || !strings.Contains(dst.String(), "lookup") || !strings.Contains(dst.String(), "call_123") {
						t.Errorf("响应缺少文本或工具调用 %s", dst.String())
					}
					if stream {
						var args strings.Builder
						for line := range strings.SplitSeq(dst.String(), "\n") {
							data, ok := strings.CutPrefix(line, "data: ")
							if !ok {
								continue
							}
							if !jsontext.Value(data).IsValid() {
								t.Fatalf("事件缺少 JSON %s", data)
							}
							event := gjson.Parse(data)
							switch from {
							case "responses":
								if event.Get("type").String() == "response.function_call_arguments.delta" {
									args.WriteString(event.Get("delta").String())
								}
							case "anthropic":
								args.WriteString(event.Get("delta.partial_json").String())
							case "gemini":
								args.WriteString(event.Get("candidates.0.content.parts.0.functionCall.args").Raw)
							}
						}
						if args.String() != `{"q":1}` {
							t.Errorf("工具参数片段不完整 %q", args.String())
						}
						end := map[string]string{"responses": "event: response.completed", "anthropic": "event: message_stop", "gemini": `"finishReason"`}[from]
						if strings.Count(dst.String(), end) != 1 || dst.flushes == 0 {
							t.Errorf("事件结束或刷新异常 %s", dst.String())
						}
					}
				}
			})
		}
	}
}

func TestParallelToolArguments(t *testing.T) {
	x, err := Convert("responses", "openai", "real", true, []byte(requests["responses"]))
	if err != nil {
		t.Fatal(err)
	}
	raw := `data: {"id":"resp","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_A","type":"function","function":{"name":"lookup","arguments":"{\"q\":"}},{"index":1,"id":"call_B","type":"function","function":{"name":"lookup","arguments":"{\"q\":"}}]}}]}

data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"function":{"arguments":"2}"}},{"index":0,"function":{"arguments":"1}"}}]}}]}

data: {"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}

data: [DONE]

`
	var dst recording
	if err := x.Reply(t.Context(), &dst, strings.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	args := map[string]string{}
	for line := range strings.SplitSeq(dst.String(), "\n") {
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		event := gjson.Parse(data)
		if event.Get("type").String() == "response.function_call_arguments.delta" {
			args[event.Get("item_id").String()] += event.Get("delta").String()
		}
	}
	if args["fc_call_A"] != `{"q":1}` || args["fc_call_B"] != `{"q":2}` {
		t.Fatalf("并行工具的参数发生混用 %s", dst.String())
	}
	x, err = Convert("gemini", "openai", "real", true, []byte(requests["gemini"]))
	if err != nil {
		t.Fatal(err)
	}
	dst.Reset()
	if err := x.Reply(t.Context(), &dst, strings.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	calls := map[string]int64{}
	for line := range strings.SplitSeq(dst.String(), "\n") {
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		for _, part := range gjson.Get(data, "candidates.0.content.parts").Array() {
			call := part.Get("functionCall")
			if call.Get("name").String() == "lookup" {
				calls[call.Get("id").String()] = call.Get("args.q").Int()
			}
		}
	}
	if calls["call_A"] != 1 || calls["call_B"] != 2 {
		t.Fatalf("同名函数的 ID 与参数不一致 %s", dst.String())
	}
}

func TestGeminiTextStop(t *testing.T) {
	for to, raw := range map[string]string{
		"responses": `data: {"type":"response.created","response":{"id":"resp","model":"real"}}

data: {"type":"response.output_text.delta","delta":"你好"}

data: {"type":"response.completed","response":{"id":"resp","model":"real"}}

`,
		"openai": `data: {"choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}

data: {"choices":[{"index":0,"delta":{"content":"你好"},"finish_reason":null}]}

data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}

`,
	} {
		x, err := Convert("gemini", to, "real", true, []byte(requests["gemini"]))
		if err != nil {
			t.Fatal(err)
		}
		var dst recording
		if err := x.Reply(t.Context(), &dst, strings.NewReader(raw)); err != nil {
			t.Fatal(err)
		}
		if strings.Count(dst.String(), `"finishReason":"STOP"`) != 1 || !strings.Contains(dst.String(), "你好") {
			t.Errorf("%s 纯文本事件结束异常 %s", to, dst.String())
		}
	}
}

func TestParallelToolHistory(t *testing.T) {
	input := `{"input":[
 {"type":"function_call","name":"lookup","call_id":"A","arguments":"{}"},
 {"type":"function_call","name":"lookup","call_id":"B","arguments":"{}"},
 {"type":"function_call_output","call_id":"B","output":"second"},
 {"type":"function_call_output","call_id":"A","output":"first"}]}`
	x, err := Convert("responses", "openai", "real", true, []byte(input))
	if err != nil {
		t.Fatal(err)
	}
	msgs := gjson.GetBytes(x.Body, "messages")
	if msgs.Get("#").Int() != 3 || msgs.Get("0.tool_calls.0.id").String() != "A" || msgs.Get("0.tool_calls.1.id").String() != "B" || msgs.Get("1.tool_call_id").String() != "B" || msgs.Get("2.tool_call_id").String() != "A" {
		t.Fatalf("同轮调用和结果未正确配对 %s", x.Body)
	}
}
