package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCLISessionRoundTrip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("本用例使用临时 shell 命令模拟四种命令行代理")
	}
	// 每个客户端都必须使用确切的会话标识。专门混入工具事件，避免把协议包装作为原始回复。
	script := `#!/bin/sh
set -eu
case "$1" in
  --version) echo "opencode v2.6.7"; exit ;;
  session) test "$2" = "export"; test "$5" = "native"; exit ;;
esac
body=$(cat)
case "$body" in
  *首轮*技能正文*) round=first ;;
  追问) round=resume ;;
  *) echo "意外的输入 $body" >&2; exit 1 ;;
esac
case "$1" in
  exec)
    case "$*" in *"--json"*) ;; *) exit 2 ;; esac
    if [ "$round" = resume ]; then case "$*" in *"resume native -"*) ;; *) exit 3 ;; esac; fi
    echo '{"type":"thread.started","thread_id":"native"}'
    echo '{"type":"item.completed","item":{"type":"agent_message","text":"正在处理"}}'
    echo '{"type":"item.completed","item":{"type":"command_execution","text":"工具结果"}}'
    echo '{"type":"item.completed","item":{"type":"agent_message","text":"{\"ok\":true}"}}'
    echo '{"type":"turn.completed"}' ;;
  -p|--approval-mode)
    case "$*" in *"--output-format json"*) ;; *) exit 4 ;; esac
    if [ "$round" = resume ]; then case "$*" in *"--resume native"*) ;; *) exit 5 ;; esac; fi
    if [ "$1" = -p ]; then
      echo '{"type":"result","session_id":"native","is_error":false,"result":"{\"ok\":true}"}'
    else
      test -f "$GEMINI_CLI_HOME/.gemini/settings.json"
      if [ "$round" = first ]; then
        echo native > "$GEMINI_CLI_HOME/.gemini/history"
      else
        test -f "$GEMINI_CLI_HOME/.gemini/history"
      fi
      echo '{"session_id":"native","response":"{\"ok\":true}"}'
    fi ;;
  run)
    case "$*" in *"--format json"*) ;; *) exit 6 ;; esac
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
			root := t.TempDir()
			exe := filepath.Join(root, "client")
			if err := os.WriteFile(exe, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			req := Request{Agent: client, Dir: root, SessionDir: filepath.Join(root, "session"), Prompt: "首轮",
				Launch: Launch{Executable: exe}, Log: func(s string) { t.Log(s) },
				Extensions: []Extension{{Summary: Summary{Kind: "skill", Name: "规范"}, Content: "技能正文"}}}
			if client == "gemini" {
				req.Supplier = Connection{ID: "test", Endpoint: Endpoint{BaseURL: "https://example.invalid"}}
			}
			r := Runner{TempDir: root}
			for range 2 {
				out, err := r.Run(t.Context(), req)
				if err != nil || out.Text != `{"ok":true}` || out.SessionID != "native" {
					t.Fatal(err, out)
				}
				req.SessionID, req.Prompt = out.SessionID, "追问"
			}
			if _, err := os.Stat(filepath.Join(req.SessionDir, ".gemini", "settings.json")); !os.IsNotExist(err) {
				t.Fatal("不能保留临时客户端配置", err)
			}
		})
	}
}

func TestCLIResumeNeverAcceptsANewConversation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("本用例使用临时 shell 命令模拟命令行代理")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "client")
	script := `#!/bin/sh
case "$1" in
  --version) echo '2.6.7' ;;
  session) exit 1 ;;
  run) touch started ;;
  -p) echo '{"type":"result","session_id":"new","result":"另一段对话的回复"}' ;;
esac
`
	if err := os.WriteFile(exe, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	for _, client := range []string{"claude", "opencode"} {
		req := Request{Agent: client, Launch: Launch{Executable: exe}, Dir: dir, SessionID: "missing"}
		out, err := (Runner{TempDir: dir}).Run(t.Context(), req)
		if err == nil || !strings.Contains(err.Error(), "会话") || out != (Result{}) {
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
