package wire

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

func TestTruncatedReplies(t *testing.T) {
	for provider, replace := range map[string][2]string{
		"openai":    {`"finish_reason":"tool_calls"`, `"finish_reason":"length"`},
		"anthropic": {`"stop_reason":"tool_use"`, `"stop_reason":"max_tokens"`},
		"gemini":    {`"finishReason":"STOP"`, `"finishReason":"MAX_TOKENS"`},
		"responses": {`"output":[`, `"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[`},
	} {
		plain := strings.Replace(replies[provider], replace[0], replace[1], 1)
		stream := "data: " + strings.Join(streams[provider], "\n\ndata: ") + "\n\n"
		stream = strings.Replace(stream, replace[0], replace[1], 1)
		stream = strings.Replace(stream, "response.completed", "response.incomplete", 1)
		for client := range requests {
			if client == provider {
				continue
			}
			t.Run(provider+"-"+client, func(t *testing.T) {
				output := gjson.Parse(exchange(t, client, provider, false, plain))
				raw := exchange(t, client, provider, true, stream)
				var seen int
				for _, event := range events(t, raw) {
					switch client {
					case "responses":
						if event.Get("type").Str == "response.incomplete" && event.Get("response.status").Str == "incomplete" &&
							event.Get("response.incomplete_details.reason").Str == "max_output_tokens" &&
							output.Get("status").Str == "incomplete" && output.Get("incomplete_details.reason").Str == "max_output_tokens" &&
							strings.Contains(raw, "event: response.incomplete") && !strings.Contains(raw, "event: response.completed") {
							seen++
						}
					case "anthropic":
						if event.Get("delta.stop_reason").Str == "max_tokens" && output.Get("stop_reason").Str == "max_tokens" {
							seen++
						}
					case "gemini":
						if event.Get("candidates.0.finishReason").Str == "MAX_TOKENS" && output.Get("candidates.0.finishReason").Str == "MAX_TOKENS" {
							seen++
						}
					}
				}
				if seen != 1 || !strings.Contains(raw, "sample-text") {
					t.Fatalf("需保留截断前的正文并正确标明一次截断 %s %s", output, raw)
				}
			})
		}
	}
}

func TestMissingStreamEnd(t *testing.T) {
	for provider, partial := range map[string]string{
		"openai":    streams["openai"][0] + "\n\ndata: [DONE]",
		"anthropic": strings.Join(streams["anthropic"][:9], "\n\ndata: "),
		"responses": strings.Join(streams["responses"][:3], "\n\ndata: "),
		"gemini":    `{"candidates":[{"content":{"parts":[{"text":"未完成"}]}}]}`,
	} {
		for client := range requests {
			if provider == client {
				continue
			}
			x, err := Convert(client, provider, "real", true, []byte(requests[client]))
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err = x.Reply(t.Context(), &out, strings.NewReader("data: "+partial+"\n\n"))
			if err == nil || strings.Contains(out.String(), "event: response.completed") ||
				strings.Contains(out.String(), "event: message_stop") || strings.Contains(out.String(), `"finishReason":"STOP"`) {
				t.Errorf("%s 到 %s 不能将提前中断视为正常完成 %v %s", provider, client, err, out.String())
			}
		}
	}
}

func TestContentFilteredResponse(t *testing.T) {
	raw := "data: " + streams["openai"][0] + "\n\ndata: " +
		`{"choices":[{"index":0,"delta":{},"finish_reason":"content_filter"}]}` + "\n\ndata: [DONE]\n\n"
	for client, want := range map[string]string{
		"anthropic": `"stop_reason":"refusal"`,
		"gemini":    `"finishReason":"SAFETY"`,
		"responses": `"incomplete_details":{"reason":"content_filter"}`,
	} {
		if got := exchange(t, client, "openai", true, raw); !strings.Contains(got, want) {
			t.Fatalf("%s 丢失内容过滤原因 %s", client, got)
		}
	}
}
