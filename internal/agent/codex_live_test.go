package agent

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tidwall/gjson"
)

// 可选实机测试只向本地模拟供应商请求，独立的客户端目录不读取日常会话。
func TestCodexLocalProtocol(t *testing.T) {
	if os.Getenv("VK_CODEX_PROBE") != "1" {
		t.Skip("设置 VK_CODEX_PROBE=1 后使用本机 Codex")
	}
	home, dir := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("OPENAI_API_KEY", "")
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(`[sandbox_workspace_write]
exclude_tmpdir_env_var = true
exclude_slash_tmp = true
`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "trial.config.toml"), []byte(`model = "gpt-5.4"`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"file", "resume", "exec", "steer", "question", "accept", "decline", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			ctx, cancel := context.WithTimeout(t.Context(), 18*time.Second)
			gate := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/responses" {
					http.NotFound(w, r)
					return
				}
				order := calls.Add(1)
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("x-codex-primary-used-percent", "37")
				w.Header().Set("x-codex-primary-window-minutes", "300")
				w.Header().Set("x-codex-primary-reset-at", "1900000000")
				send := func(value any) {
					b, _ := json.Marshal(value)
					fmt.Fprintf(w, "data: %s\n\n", b)
					w.(http.Flusher).Flush()
				}
				type obj = map[string]any
				send(obj{"type": "response.created", "response": obj{"id": fmt.Sprintf("resp_%d", order)}})
				message := func(text, phase string) {
					send(obj{"type": "response.output_item.done", "item": obj{"type": "message", "id": phase, "role": "assistant", "phase": phase, "content": []obj{{"type": "output_text", "text": text}}}})
				}
				if order == 1 {
					message("读取项目", "commentary")
					if mode == "steer" || mode == "exec" || mode == "cancel" {
						select {
						case <-gate:
						case <-ctx.Done():
							return
						}
					}
				}
				if mode == "file" && order == 1 {
					patch := "*** Begin Patch\n*** Add File: " + filepath.Join(home, "trial.txt") + "\n+demo\n*** End Patch"
					args, _ := json.Marshal(obj{"cmd": "apply_patch <<'PATCH'\n" + patch + "\nPATCH"})
					send(obj{"type": "response.output_item.done", "item": obj{"type": "function_call", "name": "exec_command", "call_id": "test_file", "arguments": string(args)}})
				} else if mode == "question" && order == 1 {
					args, _ := json.Marshal(obj{"questions": []obj{{"header": "范围", "id": "range", "question": "导出哪些订单？", "options": []obj{{"label": "全部", "description": "所有订单"}, {"label": "本页", "description": "只导出本页"}}}}})
					send(obj{"type": "response.output_item.done", "item": obj{"type": "function_call", "name": "request_user_input", "call_id": "test_question", "arguments": string(args)}})
				} else if (mode == "accept" || mode == "decline") && order == 1 {
					args, _ := json.Marshal(obj{"cmd": "printf probe", "sandbox_permissions": "require_escalated", "justification": "运行本地输出测试？"})
					send(obj{"type": "response.output_item.done", "item": obj{"type": "function_call", "name": "exec_command", "call_id": "test_action", "arguments": string(args)}})
				} else {
					message("完成", "final_answer")
				}
				send(obj{"type": "response.completed", "response": obj{"id": fmt.Sprintf("resp_%d", order), "status": "completed", "usage": obj{"input_tokens": 10, "output_tokens": 2, "total_tokens": 12}}})
			}))
			defer server.Close()
			defer cancel()
			control := make(chan Input)
			events := make(chan string, 100)
			ids := make(chan string, 3)
			var toolStatus string
			var quota bool
			req := Request{Agent: "codex", Interactive: mode != "exec", Control: control, Dir: dir, Prompt: "本地协议测试", Model: "gpt-5.4", Supplier: Connection{ID: "test", Endpoint: Endpoint{BaseURL: server.URL + "/v1", Protocol: "responses"}}, Log: func(msg string) { t.Log(msg) }, Event: func(k string, v map[string]any) {
				if k == "tool" {
					toolStatus, _ = v["status"].(string)
				}
				if k == "quota" && v["window"] == "primary" && v["usedPercent"] == float64(37) && v["minutes"] == int64(300) && v["resetsAt"] == int64(1900000000) {
					quota = true
				}
				if k == "approval" {
					if mode == "file" && !strings.Contains(v["text"].(string), "新增 "+filepath.Join(home, "trial.txt")) {
						t.Errorf("未列出待新增文件 %v", v)
					}
					ids <- v["nativeRequest"].(string)
				}
				events <- k
			}}

			if mode == "exec" {
				req.Launch.Config = "trial"
				req.Model = ""
			}
			finished := make(chan error, 1)
			go func() {
				res, err := (Runner{TempDir: home}).Run(ctx, req)
				if mode == "resume" && err == nil {
					req.SessionID = res.SessionID
					res, err = (Runner{TempDir: home}).Run(ctx, req)
				}
				if err == nil && mode != "exec" {
					want := int64(12)
					if mode == "question" || mode == "accept" || mode == "decline" || mode == "file" {
						want = 24
					}
					if res.Usage["totalTokens"] != want {
						err = fmt.Errorf("本轮用量 %v，期望 %d", res.Usage, want)
					}
				}
				if err == nil && res.Text != "完成" {
					err = fmt.Errorf("结果 %q", res.Text)
				}
				finished <- err
			}()
			sent := mode == "resume"
			for {
				select {
				case k := <-events:
					t.Log(k)
					if sent {
						continue
					}
					input := Input{Done: make(chan error, 1)}
					if k == "message" && (mode == "steer" || mode == "cancel" || mode == "exec") {
						if mode == "cancel" {
							sent = true
							cancel()
							continue
						}
						if mode == "exec" {
							sent = true
							close(gate)
							continue
						}
						input.Text = "继续"
					} else if k == "approval" {
						input.RequestID = <-ids
						input.Values = map[string]any{"decision": mode, "range": "本页"}
						if mode == "file" {
							input.Values["decision"] = "decline"
						}
					} else {
						continue
					}
					select {
					case control <- input:
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					}
					select {
					case err := <-input.Done:
						if err != nil {
							t.Fatal(err)
						}
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					}
					sent = true
					close(gate)
				case err := <-finished:
					if mode == "accept" && toolStatus != "completed" || (mode == "decline" || mode == "file") && toolStatus != "declined" {
						t.Errorf("未得到预期的工具结果 %s", toolStatus)
					}
					if mode == "resume" && !quota {
						t.Error("未读取供应商报告的额度窗口")
					}
					if !sent || (mode == "cancel") != (err != nil) {
						t.Fatalf("未完成预期交互 %s 请求数 %d 错误 %v", mode, calls.Load(), err)
					}
					return
				}
			}
		})
	}
}

func TestAgentCallCodexWindows(t *testing.T) {
	dir := t.TempDir()
	exe := shellClient(t, dir, "client", `#!/bin/sh
read -r init
echo '{"id":1,"result":{}}'
read -r initialized
read -r thread
echo '{"id":2,"result":{"thread":{"id":"native"}}}'
echo '{"method":"thread/tokenUsage/updated","params":{"threadId":"native","turnId":"old","tokenUsage":{"last":{"totalTokens":8}}}}'
read -r start
echo '{"id":3,"result":{"turn":{"id":"current"}}}'
echo '{"method":"thread/tokenUsage/updated","params":{"turnId":"current","tokenUsage":{"last":{"totalTokens":4,"reasoningOutputTokens":1}}}}'
echo '{"method":"thread/tokenUsage/updated","params":{"turnId":"current","tokenUsage":{"last":{"totalTokens":6,"reasoningOutputTokens":2}}}}'
echo '{"method":"account/rateLimits/updated","params":{"rateLimits":{"primary":{"usedPercent":100,"resetsAt":150},"secondary":{"usedPercent":100,"resetsAt":140}}}}'
echo '{"method":"account/rateLimits/updated","params":{"rateLimits":{"primary":{"usedPercent":1,"resetsAt":180},"secondary":null}}}'
echo '{"method":"turn/completed","params":{"turn":{"id":"current","status":"failed","error":{"codexErrorInfo":"usageLimitExceeded","message":"额度不足"}}}}'
`)
	var windows []string
	req := Request{Agent: "codex", Interactive: true, Dir: dir, Launch: Launch{Executable: exe}, Event: func(k string, data map[string]any) {
		if k == "quota" {
			windows = append(windows, data["window"].(string))
		}
	}}
	result, err := (Runner{TempDir: dir}).Run(t.Context(), req)
	if err == nil || result.Limit != "quota" || result.ResetsAt != 140 || result.Usage["totalTokens"] != 10 || result.Usage["reasoningTokens"] != 3 || strings.Join(windows, ",") != "primary,secondary,primary" {
		t.Fatal(result, windows, err)
	}
}

func TestAgentCallCodexPermissions(t *testing.T) {
	p := gjson.Parse(`{"networkApprovalContext":{"protocol":"https","host":"docs.example"},"cwd":"/work","additionalPermissions":{"fileSystem":{"read":["/input"],"entries":[{"access":"write","path":{"type":"path","path":"/output"}}]}}}`)
	text := commandApproval(p, "fetch")
	for _, want := range []string{"https://docs.example", "fetch", "目录：/work", "读取：/input", "写入：/output"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	files := fileTargets(gjson.Parse(`[{"path":"old","kind":{"type":"update","move_path":"new"}},{"path":"other","kind":{"type":"delete"}}]`))
	if files != "修改 old → new\n删除 other" {
		t.Fatal(files)
	}
}
