package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestImportAcrossClients(t *testing.T) {
	t.Setenv("DOC_TOKEN", "test-key")
	files := []ImportFile{
		{"config.toml", `[mcp_servers.docs]
url = "https://example.invalid/mcp"
bearer_token_env_var = "DOC_TOKEN"`},
		{"opencode.jsonc", `{ // 兼容带注释的配置
			"mcp": {"servers":{"docs":{"type":"remote","url":"https://example.invalid/mcp",
			"headers":{"Authorization":"Bearer {env:DOC_TOKEN}"},}}}}`},
		{".gemini/settings.json", `{"mcpServers":{"docs":{"httpUrl":"https://example.invalid/mcp","headers":{"Authorization":"Bearer ${DOC_TOKEN}"}}}}`},
	}
	for _, file := range files {
		list, err := ParseFile(file)
		if err != nil || len(list) != 1 {
			t.Fatalf("%s：%v %v", file.Name, list, err)
		}
		s, err := list[0].Server.resolve()
		if err != nil || s.Transport != "http" || s.Headers["Authorization"] != "Bearer test-key" {
			t.Fatalf("转换失败 %s：%v %v", file.Name, s, err)
		}
		args, env := codexConfig(s)
		if strings.Contains(strings.Join(args, " "), "test-key") || !strings.Contains(strings.Join(env, " "), "Bearer test-key") {
			t.Fatal("HTTP 令牌没有通过环境变量交给 Codex")
		}
	}
	servers, err := ParseFile(ImportFile{"opencode.json", `{"mcp":{"fs":{"type":"local","command":["node","tool.js"],"environment":{"FOLDER":"docs"}}}}`})
	if err != nil || len(servers) != 1 {
		t.Fatal(err)
	}
	config := mcpConfig("claude", []Server{servers[0].Server})
	data, _ := json.Marshal(config)
	out, err := ParseFile(ImportFile{".mcp.json", string(data)})
	if err != nil || len(out) != 1 {
		t.Fatal(err)
	}
	s := out[0].Server
	if s.Command != "node" || !slices.Equal(s.Args, []string{"tool.js"}) || s.Env["FOLDER"] != "docs" {
		t.Fatalf("丢失本地服务参数：%+v", s)
	}
}

func TestCodexStdioEnvironment(t *testing.T) {
	exts, err := ParseFile(ImportFile{"config.toml", `[mcp_servers.docs]
command = "docs-tool"
env_vars = ["DOC_TOKEN", {name="DOC_PATH", source="local"}, {name="REMOTE_TOKEN", source="remote"}]`})
	if err != nil || len(exts) != 1 {
		t.Fatal(err)
	}
	t.Setenv("DOC_TOKEN", "新令牌")
	t.Setenv("DOC_PATH", "资料")
	s, err := exts[0].Server.resolve()
	if err != nil || s.Env["DOC_TOKEN"] != "新令牌" || s.Env["DOC_PATH"] != "资料" || len(s.Env) != 2 {
		t.Fatalf("导入的本机变量引用未正确还原：%+v %v", s.Env, err)
	}
	if exts[0].Server.Env["DOC_TOKEN"] != "${DOC_TOKEN}" {
		t.Fatal("运行时填入的密钥不应覆盖原始变量引用")
	}
}

func TestClaudeProjectServers(t *testing.T) {
	list, err := ParseFile(ImportFile{".claude.json", `{
		"mcpServers":{"docs":{"command":"global-docs"}},
		"projects":{"/project":{"mcpServers":{"docs":{"command":"project-docs"}}}}
	}`})
	if err != nil || len(list) != 2 {
		t.Fatalf("未读到全局和项目配置：%+v %v", list, err)
	}
	if list[0].Source == list[1].Source || list[1].Server.Command != "project-docs" {
		t.Fatal("同名 MCP 服务应能按来源区分")
	}
}

func TestBuiltinAgentUsesSkillAndCallsMCP(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	srv := mcp.NewServer(&mcp.Implementation{Name: "qa", Version: "1"}, nil)
	mcp.AddTool(srv, &mcp.Tool{Name: "read_scope", Description: "读取验收范围"},
		func(ctx context.Context, req *mcp.CallToolRequest, params struct{}) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "仅检查导入功能"}}}, nil, nil
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "read_removed", Description: "读取不存在的条目"},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "条目已移除"}}}, nil, nil
		})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{JSONResponse: true})
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer demo" {
			http.Error(w, "需要密钥", 401)
			return
		}
		handler.ServeHTTP(w, r)
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []message
			Tools    []tool
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if len(body.Messages) < 4 || body.Messages[1].Role != "user" || body.Messages[1].Content != "先检查来源" || body.Messages[2].Role != "assistant" || body.Messages[2].Content != "来源已确认" {
			t.Errorf("显式续接内容错误 %+v", body.Messages)
			return
		}
		if !strings.Contains(body.Messages[3].Content, "附上验收范围") {
			t.Error("提示词没有包含已选技能")
		}
		last := body.Messages[len(body.Messages)-1]
		response := message{Role: "assistant"}
		switch last.CallID {
		case "":
			idx := slices.IndexFunc(body.Tools, func(t tool) bool { return strings.Contains(t.Function.Description, "read_scope") })
			if idx < 0 {
				t.Error("工具未注册")
				return
			}
			call := toolCall{ID: "m", Type: "function"}
			call.Function.Name, call.Function.Arguments = body.Tools[idx].Function.Name, "{}"
			response.Calls = []toolCall{call}
		case "m":
			if !strings.Contains(last.Content, "仅检查导入功能") {
				t.Errorf("MCP 工具结果丢失：%s", last.Content)
			}
			idx := slices.IndexFunc(body.Tools, func(t tool) bool { return strings.Contains(t.Function.Description, "read_removed") })
			if idx < 0 {
				t.Error("未注册第二个工具")
				return
			}
			call := toolCall{ID: "bad", Type: "function"}
			call.Function.Name, call.Function.Arguments = body.Tools[idx].Function.Name, "{}"
			response.Calls = []toolCall{call}
		case "bad":
			if !strings.Contains(last.Content, "条目已移除") {
				t.Errorf("工具返回的错误详情丢失 %s", last.Content)
			}
			call := toolCall{ID: "w", Type: "function"}
			call.Function.Name, call.Function.Arguments = "write_file", `{"path":"out/scope.txt","content":"导入"}`
			response.Calls = []toolCall{call}
		case "w":
			response.Content = "验收完成"
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]message{{"message": response}}})
	})
	httpServer := httptest.NewServer(mux)
	defer httpServer.Close()
	config := fmt.Sprintf(`{"mcpServers":{"qa":{"type":"http","url":"%s/mcp","headers":{"Authorization":"Bearer demo"}}}}`, httpServer.URL)
	exts, err := ParseFile(ImportFile{".mcp.json", config})
	if err != nil {
		t.Fatal(err)
	}
	skills, err := ParseFile(ImportFile{"SKILL.md", "---\r\nname: scope\r\ndescription: 核对\r\n---\r\n附上验收范围"})
	if err != nil {
		t.Fatal(err)
	}
	runner := Runner{APIBase: httpServer.URL + "/v1", Model: "qa"}
	var report Report
	result, err := runner.Run(ctx, Request{Agent: "api", Dir: dir, History: []Turn{{Prompt: "先检查来源", Reply: "来源已确认"}}, Report: &report, Prompt: "生成验收清单", Extensions: append(exts, skills...), Log: func(msg string) { t.Log(msg) }})
	if err != nil || result != "验收完成" {
		t.Fatalf("执行失败：%s %v", result, err)
	}
	if len(report.Tools) != 3 || report.Tools[0]["success"] != true || report.Tools[1]["success"] != false || report.Tools[2]["success"] != true {
		t.Errorf("工具结果记录错误 %v", report.Tools)
	}
	data, err := os.ReadFile(filepath.Join(dir, "out", "scope.txt"))
	if err != nil || string(data) != "导入" {
		t.Fatalf("未生成预期产物：%s %v", data, err)
	}
}

func TestCLIUsesProjectAndPerCallExtensions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("本用例使用临时 shell 命令模拟四种命令行代理")
	}
	bin, project, configs := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("VK_PASSWORD", "看板登录密码")
	t.Setenv("VK_API_KEY", "内置代理密钥")
	t.Setenv("GEMINI_API_KEY", "临时测试密钥")
	script := `#!/bin/sh
set -e
if [ "$1" = "--version" ]; then echo "2.0.0"; exit; fi
test -z "$VK_PASSWORD" 2>/dev/null || exit 1
test -z "$VK_API_KEY" 2>/dev/null || exit 1
printf '%s\n' "$@" > options.txt
cat > prompt.txt
if grep -q '部分结果' prompt.txt; then echo '已检查两项'; echo '连接中断' >&2; exit 1; fi
case "$0" in
  */codex) printf '%s\n' "$@" > servers.txt ;;
  */claude) while [ "$1" != "--mcp-config" ]; do shift; done; cat "$2" > servers.txt ;;
  */gemini) cat "$GEMINI_CLI_HOME/.gemini/settings.json" > servers.txt ;;
  */opencode) cat "$OPENCODE_CONFIG" > servers.txt ;;
esac
echo '{"ok":true}'
`
	extensions := []Extension{
		{Summary: Summary{Kind: "skill", Name: "交付审查"}, Content: "检查导出的列名"},
		{Summary: Summary{Kind: "mcp", Name: "manual"}, Server: Server{Name: "manual", Transport: "http", URL: "https://example.invalid/mcp"}},
	}
	for _, provider := range []string{"codex", "claude", "gemini", "opencode"} {
		t.Run(provider, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(bin, provider), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			r := Runner{TempDir: configs}
			out, err := r.Run(t.Context(), Request{Agent: provider, Model: "review-mini", Dir: project, Prompt: "请审查", Extensions: extensions, Log: func(msg string) { t.Log(msg) }})
			if err != nil || out != `{"ok":true}` {
				t.Fatal(err, out)
			}
			read := func(name string) string {
				t.Helper()
				v, err := os.ReadFile(filepath.Join(project, name+".txt"))
				if err != nil {
					t.Fatal(err)
				}
				return string(v)
			}
			args := read("options")
			if !strings.Contains(args, "--model\nreview-mini\n") || provider == "opencode" && !strings.Contains(args, "--standalone") {
				t.Fatal(args)
			}
			if prompt := read("prompt"); !strings.Contains(prompt, "检查导出的列名") || !strings.Contains(prompt, "请审查") {
				t.Fatal(prompt)
			}
			if data := read("servers"); !strings.Contains(data, "manual") || !strings.Contains(data, "https://example.invalid/mcp") {
				t.Fatal(data)
			}
			if provider == "codex" {
				partial, callErr := r.Run(t.Context(), Request{Agent: provider, Dir: project, Prompt: "部分结果", Log: func(string) {}})
				if partial != "已检查两项" || callErr == nil || !strings.Contains(callErr.Error(), "连接中断") {
					t.Fatal("应同时保留原始回复和命令错误", partial, callErr)
				}
			}
			if files, err := os.ReadDir(configs); err != nil || len(files) != 0 {
				t.Fatal("调用临时配置未清理", files, err)
			}
		})
	}
}
