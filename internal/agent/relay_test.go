package agent

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRelayIsolation(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.RequestURI() != "/custom/v1/messages" || r.Header.Get("anthropic-version") != "2023-06-01" {
			t.Errorf("错误的上游请求 %s", r.URL)
		}
		var msg struct {
			Model string `json:"model"`
		}
		if err := json.UnmarshalRead(r.Body, &msg); err != nil || msg.Model != "selected" || r.Header.Get("X-Extra") != "" {
			t.Errorf("不应采用客户端提供的模型或额外请求头 %v %v", msg, err)
		}
		switch {
		case r.Header.Get("x-api-key") == "key-a" && r.Header.Get("Authorization") == "":
			http.Redirect(w, r, "/unexpected", http.StatusTemporaryRedirect)
		case r.Header.Get("Authorization") == "Bearer key-b" && r.Header.Get("x-api-key") == "":
			http.Error(w, "不应回传的上游错误正文", http.StatusForbidden)
		default:
			t.Error("供应商认证方式错误")
		}
	}))
	defer upstream.Close()

	start := func(auth, key string) *relay {
		t.Helper()
		s := Connection{BaseURL: upstream.URL + "/custom/v1", Protocol: "anthropic", ClientProtocol: "responses", Auth: auth}
		local, err := startRelay(t.Context(), s, "selected", key)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(local.close)
		return local
	}
	a, b := start("api-key", "key-a"), start("bearer", "key-b")
	if a.token == b.token || a.baseURL == b.baseURL || !strings.HasPrefix(a.baseURL, "http://127.0.0.1:") {
		t.Fatal("并行调用应各自分配回环端口和临时凭据")
	}
	var wg sync.WaitGroup
	for _, tc := range []struct {
		local       *relay
		token, path string
		want        int
	}{
		{a, "", "/responses", 401}, {a, b.token, "/responses", 401},
		{a, a.token, "/responses/compact", 404},
		{a, a.token, "/responses?redirect=elsewhere", 502},
		{b, b.token, "/responses", 403},
	} {
		wg.Go(func() {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, tc.local.baseURL+tc.path, strings.NewReader(`{"model":"other","input":"你好"}`))
			if err != nil {
				t.Error(err)
				return
			}
			req.Header.Set("Authorization", "Bearer "+tc.token)
			req.Header.Set("X-Extra", "只留在本机")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			body, err := io.ReadAll(res.Body)
			res.Body.Close()
			if err != nil || res.StatusCode != tc.want || strings.Contains(string(body), "上游错误正文") {
				t.Errorf("%s 返回 %d %s %v", tc.path, res.StatusCode, body, err)
			}
		})
	}
	wg.Wait()
	if calls.Load() != 2 {
		t.Fatal("只有两个经授权的生成请求可到达供应商，不能跟随重定向")
	}
}

func TestRelayGeminiUpstream(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RequestURI() != "/v1beta/models/team%2Fmodel:generateContent" || r.Header.Get("x-goog-api-key") != "test-key" || r.Header.Get("Accept") != "application/json" {
			t.Errorf("Gemini 生成请求的模型、认证或响应格式错误 %s", r.URL)
		}
		fmt.Fprint(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"测试成功"}]},"finishReason":"STOP"}]}`)
	}))
	defer upstream.Close()
	s := Connection{BaseURL: upstream.URL + "/v1beta", Protocol: "gemini", ClientProtocol: "anthropic",
		ModelOptions: ModelOptions{FallbackModel: "team/model"}}
	local, err := startRelay(t.Context(), s, "primary", "test-key")
	if err != nil {
		t.Fatal(err)
	}
	defer local.close()
	input := `{"model":"team/model","messages":[{"role":"user","content":"测试"}],"max_tokens":40}`
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, local.baseURL+"/v1/messages", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("x-api-key", local.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/json" || !strings.Contains(string(body), "测试成功") {
		t.Fatalf("非流式回复错误 %s %v", body, err)
	}
}

func TestRelayCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		var body struct {
			Model string `json:"model"`
		}
		if err := json.UnmarshalRead(r.Body, &body); err != nil || body.Model != "vendor/name:fast" {
			t.Errorf("缺少 Gemini 调查代理指定的模型 %v %v", body, err)
		}
		if r.URL.RequestURI() != "/v1/responses" || r.Header.Get("Authorization") != "" || r.Header.Get("Accept") != "text/event-stream" {
			t.Error("无密钥网关应收到流式请求，不能携带本机凭据")
		}
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			t.Error("取消后未中止供应商请求")
		}
	}))
	defer upstream.Close()
	s := Connection{BaseURL: upstream.URL + "/v1", Protocol: "responses", ClientProtocol: "gemini",
		ModelOptions: ModelOptions{InvestigatorModel: "vendor/name:fast"}}
	local, err := startRelay(ctx, s, "selected", "")
	if err != nil {
		t.Fatal(err)
	}
	defer local.close()
	input := `{"contents":[{"role":"user","parts":[{"text":"你好"}]}]}`
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, local.baseURL+"/v1beta/models/vendor/name:fast:streamGenerateContent?alt=sse", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("x-goog-api-key", local.token)
	if res, err := http.DefaultClient.Do(req); err == nil {
		res.Body.Close()
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("未完成上游请求")
	}
	if res, err := http.Get(local.baseURL); err == nil {
		res.Body.Close()
		t.Fatal("取消后本机转接仍在监听")
	}
}

func TestRelayCLI(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("本用例通过 shell 和 curl 模拟 Claude Code")
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Model    string `json:"model"`
			Stream   bool   `json:"stream"`
			Messages []any  `json:"messages"`
		}
		if err := json.UnmarshalRead(r.Body, &input); err != nil || input.Model != "chosen" || !input.Stream || len(input.Messages) != 1 {
			t.Errorf("转接请求错误 %+v %v", input, err)
		}
		if r.URL.RequestURI() != "/custom/chat/completions" || r.Header.Get("Authorization") != "Bearer upstream-only" || r.Header.Get("x-api-key") != "" {
			t.Error("网关应收到固定路径和供应商凭据")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: "+`{"id":"test","model":"chosen","choices":[{"index":0,"delta":{"role":"assistant","content":"已完成"},"finish_reason":null}]}`+"\n\n")
		fmt.Fprint(w, "data: "+`{"id":"test","model":"chosen","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}))
	defer upstream.Close()
	script := `#!/bin/sh
set -eu
test -z "${RELAY_UPSTREAM_KEY:-}"
test -n "$ANTHROPIC_API_KEY"
test "$ANTHROPIC_API_KEY" != upstream-only
echo "$ANTHROPIC_BASE_URL" > address
echo "$ANTHROPIC_BASE_URL $ANTHROPIC_API_KEY" >&2
reply=$(curl -fsS --noproxy '*' -H "x-api-key: $ANTHROPIC_API_KEY" -H 'Content-Type: application/json' \
  -d '{"model":"other","messages":[{"role":"user","content":"你好"}],"max_tokens":64,"stream":true}' "$ANTHROPIC_BASE_URL/v1/messages?beta=true")
case "$reply" in
  *已完成*message_stop*) echo '{"type":"result","session_id":"native","result":"已完成"}' ;;
  *) exit 1 ;;
esac
`
	dir := t.TempDir()
	exe := shellClient(t, dir, "client", script)
	t.Setenv("RELAY_UPSTREAM_KEY", "upstream-only")
	s := Connection{ID: "team", KeyEnv: "RELAY_UPSTREAM_KEY", BaseURL: upstream.URL + "/custom", Protocol: "openai", ClientProtocol: "anthropic", Models: []string{"fallback"}}
	s.ModelOptions = ModelOptions{SubagentModel: "task", SonnetModel: "regular"}
	var logs strings.Builder
	req := Request{Agent: "claude", Dir: dir, Launch: Launch{Executable: exe}, Supplier: s, Model: "chosen", Log: func(msg string) { logs.WriteString(msg) }}
	result, err := (Runner{TempDir: dir}).Run(t.Context(), req)
	if err != nil || result.Text != "已完成" || result.SessionID != "native" || logs.String() != "本机转接 ***" {
		t.Fatalf("客户端没有正确收到转接回复或日志含临时配置 %+v %v", result, err)
	}
	address, err := os.ReadFile(filepath.Join(dir, "address"))
	if err != nil {
		t.Fatal(err)
	}
	if res, err := http.Get(strings.TrimSpace(string(address))); err == nil {
		res.Body.Close()
		t.Fatal("客户端已退出，本机转接仍在监听")
	}
}
