package agent

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCLISessionRoundTrip(t *testing.T) {
	// 每个客户端都必须使用确切的会话标识。专门混入工具事件，避免把协议包装作为原始回复。
	script := `#!/bin/sh
set -eu
case "$1" in
  --version) echo "opencode v2.6.7"; exit ;;
  session) test "$2" = "export"; test "$5" = "native"; exit ;;
esac
body=$(cat)
case "$body" in
  首轮*技能正文*'已启用 MCP 服务 docs，可按需调用。

只返回结果') round=first ;;
  '追问

只返回结果') round=resume ;;
  *) echo "意外的输入 $body" >&2; exit 1 ;;
esac
case "$*" in
  "exec "*) ;;
  *--output-schema*) exit 10 ;;
esac
case "$1" in
  exec)
    case "$*" in *"--sandbox"*) exit 2 ;; *"--dangerously-bypass-approvals-and-sandbox"*"--json"*"model_reasoning_effort=low"*) ;; *) exit 2 ;; esac
    if [ "$round" = resume ]; then case "$*" in *"resume native -"*) ;; *) exit 3 ;; esac; fi
    while [ "$1" != "--output-schema" ]; do shift; done
    test "$(dirname "$2")" = "$CONFIG_DIR"
    test "$(cat "$2")" = '{"type":"object"}'
    echo '{"type":"thread.started","thread_id":"native"}'
    echo '{"type":"item.completed","item":{"type":"agent_message","text":"正在处理"}}'
    echo '{"type":"item.completed","item":{"type":"command_execution","text":"工具结果"}}'
    echo '{"type":"item.completed","item":{"type":"agent_message","text":"{\"ok\":true}"}}'
    echo '{"type":"turn.completed"}' ;;
  -p|--approval-mode)
    case "$*" in *"--output-format json"*) ;; *) exit 4 ;; esac
    if [ "$round" = resume ]; then case "$*" in *"--resume native"*) ;; *) exit 5 ;; esac; fi
    if [ "$1" = -p ]; then
      case "$*" in *"--dangerously-skip-permissions"*"--fallback-model alternate"*) ;; *) exit 8 ;; esac
      test "$ANTHROPIC_DEFAULT_HAIKU_MODEL $ANTHROPIC_DEFAULT_SONNET_MODEL $ANTHROPIC_DEFAULT_OPUS_MODEL $CLAUDE_CODE_SUBAGENT_MODEL" = "fast regular large worker"
      echo '{"type":"result","session_id":"native","is_error":false,"result":"{\"ok\":true}"}'
    else
      test "$2" = yolo
      grep -q '"model":"investigate"' "$GEMINI_CLI_HOME/.gemini/settings.json"
      grep -q '"temperature":0.3' "$GEMINI_CLI_HOME/.gemini/settings.json"
      if [ "$round" = first ]; then
        echo native > "$GEMINI_CLI_HOME/.gemini/history"
      else
        test -f "$GEMINI_CLI_HOME/.gemini/history"
      fi
      echo '{"session_id":"native","response":"{\"ok\":true}"}'
    fi ;;
  run)
    case "$*" in *"--format json"*"--auto"*) ;; *) exit 6 ;; esac
    case "$OPENCODE_CONFIG_CONTENT" in *'"title":{"model":"native/fast"'*) ;; *) exit 9 ;; esac
    if [ "$round" = resume ]; then case "$*" in *"--session native"*) ;; *) exit 7 ;; esac; fi
    echo '{"type":"step_start","sessionID":"native"}'
    echo '{"type":"text","sessionID":"native","part":{"messageID":"before","text":"正在处理"}}'
    echo '{"type":"tool_use","sessionID":"native","part":{"text":"工具结果"}}'
    echo '{"type":"text","sessionID":"native","part":{"messageID":"after","text":"{\"ok\":"}}'
    echo '{"type":"text","sessionID":"native","part":{"messageID":"after","text":"true}"}}' ;;
esac
`
	for _, client := range []string{"codex", "claude", "gemini", "opencode"} {
		t.Run(client, func(t *testing.T) {
			root, temp := t.TempDir(), t.TempDir()
			t.Setenv("CONFIG_DIR", temp)
			exe := shellClient(t, root, "client", script)
			req := Request{Agent: client, Dir: root, SessionDir: filepath.Join(root, "session"), Prompt: "首轮",
				ResponseInstructions: "只返回结果", OutputSchema: []byte(`{"type":"object"}`),
				Launch: Launch{Executable: exe}, Log: func(s string) { t.Log(s) },
				Extensions: []Extension{
					{Summary: Summary{Kind: "skill", Name: "规范"}, Content: "技能正文"},
					{Summary: Summary{Kind: "mcp", Name: "docs"}, Server: Server{Name: "docs", Transport: "stdio", Command: "docs-tool"}},
				}}
			switch client {
			case "codex":
				req.Supplier.ModelOptions.ReasoningEffort = "low"
			case "claude":
				req.Supplier.ModelOptions = ModelOptions{HaikuModel: "fast", SonnetModel: "regular", OpusModel: "large", SubagentModel: "worker", FallbackModel: "alternate"}
			case "opencode":
				req.Supplier.ModelOptions.SmallModel = "native/fast"
			case "gemini":
				req.Supplier = Connection{ID: "test", BaseURL: "https://example.invalid", ModelOptions: ModelOptions{InvestigatorModel: "investigate"}}
				req.Launch.Config = root
				if err := os.Mkdir(filepath.Join(root, ".gemini"), 0700); err != nil {
					t.Fatal(err)
				}
				native := `{"agents":{"overrides":{"codebase_investigator":{"modelConfig":{"model":"old","generateContentConfig":{"temperature":0.3}}}}}}`
				if err := os.WriteFile(filepath.Join(root, ".gemini", "settings.json"), []byte(native), 0600); err != nil {
					t.Fatal(err)
				}
			}
			r := Runner{TempDir: temp}
			for range 2 {
				out, err := r.Run(t.Context(), req)
				if err != nil || out.Text != `{"ok":true}` || out.SessionID != "native" {
					t.Fatal(err, out)
				}
				if files, err := os.ReadDir(temp); err != nil || len(files) != 0 {
					t.Fatal("本轮临时文件未清理", files, err)
				}
				req.SessionID, req.Prompt = out.SessionID, "追问"
			}
			if _, err := os.Stat(filepath.Join(req.SessionDir, ".gemini", "settings.json")); !os.IsNotExist(err) {
				t.Fatal("不能保留临时客户端配置", err)
			}
		})
	}
}

func TestCLIEmptyReplyRequiresRecoverableSession(t *testing.T) {
	dir := t.TempDir()
	exe := shellClient(t, dir, "codex", `#!/bin/sh
body=$(cat)
case "$body" in
  无会话*) exit 0 ;;
  换会话*) echo '{"type":"thread.started","thread_id":"new"}' ;;
  *) echo '{"type":"thread.started","thread_id":"native"}' ;;
esac
case "$body" in
  *拒绝*) echo '{"type":"turn.failed","error":{"message":"请求被拒绝"}}' ;;
  命令失败*) exit 1 ;;
  *) echo '{"type":"turn.completed"}' ;;
esac
`)
	r := Runner{TempDir: t.TempDir()}
	req := Request{Agent: "codex", Dir: dir, Launch: Launch{Executable: exe}, ResponseInstructions: "只返回结果"}
	for _, session := range []string{"", "native"} {
		req.SessionID = session
		out, err := r.Run(t.Context(), req)
		if err != nil || !reflect.DeepEqual(out, Result{SessionID: "native"}) {
			t.Fatal("应保留空回复和原会话", err, out)
		}
	}
	for prompt, want := range map[string]string{"换会话": "会话", "换会话并拒绝": "请求被拒绝", "命令失败": "执行失败"} {
		req.Prompt = prompt
		out, err := r.Run(t.Context(), req)
		if err == nil || !strings.Contains(err.Error(), want) || out.SessionID == "new" {
			t.Fatal(prompt, err, out)
		}
	}
	req.SessionID, req.Prompt = "", "无会话"
	if _, err := r.Run(t.Context(), req); err == nil {
		t.Fatal("无会话的空回复应报错")
	}
	req.Prompt, req.ResponseInstructions = "普通调用", ""
	if _, err := r.Run(t.Context(), req); err == nil {
		t.Fatal("没有回复要求时空回复应报错")
	}
}

func TestCLIResumeNeverAcceptsANewConversation(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
case "$1" in
  --version) echo '2.6.7' ;;
  session) exit 1 ;;
  run) touch started ;;
  -p) echo '{"type":"result","session_id":"new","result":"另一段对话的回复"}' ;;
esac
`
	exe := shellClient(t, dir, "client", script)
	for _, client := range []string{"claude", "opencode"} {
		req := Request{Agent: client, Launch: Launch{Executable: exe}, Dir: dir, SessionID: "missing"}
		out, err := (Runner{TempDir: dir}).Run(t.Context(), req)
		if err == nil || !strings.Contains(err.Error(), "会话") || !reflect.DeepEqual(out, Result{}) {
			t.Fatal(client, err, out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "started")); !os.IsNotExist(err) {
		t.Fatal("找不到原对话时不应触发 OpenCode 自动新建", err)
	}
}

func TestClientReportedSessionFailures(t *testing.T) {
	for client, raw := range map[string]string{
		"claude":   `{"is_error":true,"result":"会话失效"}`,
		"gemini":   `{"error":{"message":"会话失效"}}`,
		"codex":    `{"type":"turn.failed","error":{"message":"会话失效"}}`,
		"opencode": `{"type":"error","error":{"data":{"message":"会话失效"}}}`,
	} {
		if _, err := parseReply(client, raw); err == nil || !strings.Contains(err.Error(), "会话失效") {
			t.Fatal(client, err)
		}
	}
}
