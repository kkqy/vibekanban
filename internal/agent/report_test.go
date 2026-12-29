package agent

import (
	"maps"
	"strings"
	"testing"
)

func TestClientReports(t *testing.T) {
	for _, tc := range []struct {
		client, raw, model string
		usage              map[string]int64
	}{
		{"codex", `{"type":"thread.started","thread_id":"native"}
{"type":"item.completed","item":{"type":"agent_message","text":"完成"}}
{"type":"turn.completed","usage":{"input_tokens":9,"cached_input_tokens":3,"output_tokens":2,"reasoning_output_tokens":1}}`, "",
			map[string]int64{"inputTokens": 9, "outputTokens": 2, "totalTokens": 11, "cachedInputTokens": 3, "reasoningTokens": 1}},
		{"claude", `{"type":"result","session_id":"native","result":"完成","usage":{"input_tokens":1,"cache_read_input_tokens":2,"cache_creation_input_tokens":3,"output_tokens":4},"modelUsage":{"sonnet":{"inputTokens":1,"outputTokens":4}}}`, "sonnet",
			map[string]int64{"inputTokens": 6, "outputTokens": 4, "totalTokens": 10, "cachedInputTokens": 2, "cacheWriteTokens": 3}},
		{"gemini", `{"session_id":"native","response":"完成","stats":{"models":{"pro":{"tokens":{"input":1,"prompt":3,"candidates":2,"thoughts":1,"cached":2,"total":6}},"fast":{"tokens":{"prompt":1,"candidates":2,"total":3}}}}}`, "fast、pro",
			map[string]int64{"inputTokens": 4, "outputTokens": 5, "totalTokens": 9, "cachedInputTokens": 2, "reasoningTokens": 1}},
		{"opencode", `{"type":"step_start","sessionID":"native","part":{"modelID":"mini"}}
{"type":"step_finish","part":{"tokens":{"input":2,"output":1,"reasoning":1,"cache":{"read":3,"write":0}}}}
{"type":"text","part":{"text":"完成"}}
{"type":"step_finish","part":{"tokens":{"input":1,"output":2}}}`, "mini",
			map[string]int64{"inputTokens": 6, "outputTokens": 4, "totalTokens": 10, "cachedInputTokens": 3, "cacheWriteTokens": 0, "reasoningTokens": 1}},
	} {
		got, err := parseReply(tc.client, tc.raw)
		if err != nil || got.Model != tc.model || !maps.Equal(got.Usage, tc.usage) || got.Text != "完成" || got.SessionID != "native" {
			t.Fatal(tc.client, got, err)
		}
	}
}

func TestCodexConflictingMCPVariables(t *testing.T) {
	dir := t.TempDir()
	exe := shellClient(t, dir, "client", `#!/bin/sh
test "$TOKEN" = "secret=a" || exit 1
echo "完成"
`)
	req := Request{Agent: "codex", Dir: dir, Launch: Launch{Executable: exe},
		Keys: Keys{"FIRST": "secret=a", "SECOND": "secret=b"},
		Extensions: []Extension{
			{Kind: "mcp", Server: Server{Name: "docs", Transport: "stdio", Command: "docs-tool", Env: map[string]string{"TOKEN": "{env:FIRST}"}}},
			{Kind: "mcp", Server: Server{Name: "search", Transport: "stdio", Command: "search-tool", Env: map[string]string{"TOKEN": "{env:SECOND}"}}},
		}}
	r := Runner{TempDir: dir}
	_, err := r.Run(t.Context(), req)
	if err == nil || !strings.Contains(err.Error(), "docs") || !strings.Contains(err.Error(), "search") ||
		!strings.Contains(err.Error(), "TOKEN") || strings.Contains(err.Error(), "secret") {
		t.Fatal("冲突应列出服务名和变量名，并隐藏值", err)
	}
	req.Keys["SECOND"] = req.Keys["FIRST"]
	if out, err := r.Run(t.Context(), req); err != nil || out.Text != "完成" {
		t.Fatal("相同变量值应能共用", out, err)
	}
}

func TestFailedClientKeepsReportedUsage(t *testing.T) {
	out, err := parseReply("claude", `{"type":"result","is_error":true,"result":"执行失败","modelUsage":{"sonnet":{"inputTokens":4,"outputTokens":3,"thinkingTokens":2}}}`)
	if err == nil || out.Model != "sonnet" || out.Usage["totalTokens"] != 7 || out.Usage["reasoningTokens"] != 2 {
		t.Fatal("错误结果仍应保留已上报的模型和用量", out, err)
	}
}
