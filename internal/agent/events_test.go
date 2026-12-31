package agent

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestAgentCallStream(t *testing.T) {
	var data bytes.Buffer
	var events []string
	w := eventOutput{out: &data, req: Request{Event: func(kind string, p map[string]any) { events = append(events, kind) }}}
	for _, part := range []string{`{"type":"item.started","item":{"type":"command`, `_execution","command":"go test"}}
{"type":"item.completed","item":{"type":"reasoning","text":"不展示"}}
{"type":"item.completed","item":{"type":"agent_message","text":"完成"}}
`} {
		w.Write([]byte(part))
	}
	if len(events) != 2 || events[0] != "tool" || events[1] != "message" {
		t.Fatal(events)
	}
	reply, err := parseReply("codex", data.String())
	if err != nil || reply.Text != "完成" {
		t.Fatal(err, reply)
	}
}

func TestAgentCallOpenCodeStream(t *testing.T) {
	var data bytes.Buffer
	var messages []string
	var target string
	w := eventOutput{out: &data, req: Request{Agent: "opencode", Event: func(kind string, p map[string]any) {
		switch kind {
		case "message":
			messages = append(messages, p["id"].(string)+":"+p["text"].(string))
		case "tool":
			target = p["target"].(string)
		}
	}}}
	w.Write([]byte(`{"type":"text","part":{"messageID":"one","text":"准备开始"}}
{"type":"tool_use","part":{"tool":"read","state":{"status":"running","input":{"filePath":"readme.md"}}}}
{"type":"text","part":{"messageID":"two","text":"已`))
	if target != "readme.md" || !slices.Equal(messages, []string{"one:准备开始"}) {
		t.Fatal(target, messages)
	}
	w.Write([]byte(`经"}}
{"type":"text","part":{"messageID":"two","text":"完成"}}
`))
	reply, err := parseReply("opencode", data.String())
	if err != nil || reply.Text != "已经完成" || !slices.Equal(messages, []string{"one:准备开始", "two:已经", "two:完成"}) {
		t.Fatal(messages, reply, err)
	}
}

func TestAgentCallRedaction(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TEST_DOCUMENT_KEY", "docs-token")
	exe := shellClient(t, dir, "client", `#!/bin/sh
echo '{"type":"thread.started","thread_id":"native-thread"}'
echo '{"type":"item.started","item":{"type":"command_execution","command":"echo docs-token"}}'
echo '{"type":"item.completed","item":{"type":"agent_message","text":"thread docs-token"}}'
printf 'docs-token' >&2
`)
	var got []string
	var log string
	req := Request{Agent: "codex", Dir: dir, Launch: Launch{Executable: exe}, Keys: Keys{"CODEX_API_KEY": "thread"},
		Extensions: []Extension{{Kind: "mcp", Server: Server{Name: "docs", Transport: "stdio", Command: "docs", Env: map[string]string{"TOKEN": "{env:TEST_DOCUMENT_KEY}"}}}},
		Event: func(kind string, p map[string]any) {
			if kind == "tool" {
				got = append(got, p["target"].(string))
			}
			if kind == "message" {
				got = append(got, p["text"].(string))
			}
		}, Log: func(msg string) { log = msg }}
	result, err := (Runner{TempDir: dir}).Run(t.Context(), req)
	if err != nil || result.SessionID != "native-thread" || result.Text != "*** ***" || log != "***" || !slices.Equal(got, []string{"echo ***", "*** ***"}) {
		t.Fatal(result, got, log, err)
	}
	d := diagnostics{redact: strings.NewReplacer("docs-token", "***")}
	d.Write([]byte("第一行\ndocs-"))
	d.Write([]byte("token\n"))
	if d.last != "***" {
		t.Fatal(d.last)
	}
}

func TestAgentCallLimits(t *testing.T) {
	for _, tc := range []struct {
		client, raw, limit string
		ts                 int64
	}{
		{"codex", `{"type":"turn.failed","error":{"message":"失败","code":"insufficient_quota","resets_at":120}}`, "quota", 120},
		{"opencode", `{"type":"error","error":{"data":{"code":"rate_limit_exceeded","reset_at":150}}}`, "rate", 150},
		{"claude", `{"is_error":true,"error":{"type":"rate_limit_error"}}`, "rate", 0},
		{"gemini", `{"error":{"code":429,"message":"usageLimitExceeded","resetsAt":175}}`, "", 0},
		{"codex", `{"type":"error","error":{"code":"insufficient_quota"}}
{"type":"turn.failed","error":{"message":"连接断开"}}`, "", 0},
	} {
		result, err := parseReply(tc.client, tc.raw)
		if err == nil || result.Limit != tc.limit || result.ResetsAt != tc.ts {
			t.Fatal(tc, result, err)
		}
	}
}
