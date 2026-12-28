package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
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

func shellClient(t *testing.T, dir, name, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("本用例通过临时 shell 命令模拟客户端")
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLaunchCombinesNativeConfigAndSelectedMCP(t *testing.T) {
	home, temp := t.TempDir(), t.TempDir()
	script := `#!/bin/sh
set -e
if [ "$1" = "--version" ]; then echo "2.0.0"; exit; fi
printf '%s\n' "$@"
case "$1" in
  -p) while [ "$1" != "--mcp-config" ]; do shift; done; cat "$2" ;;
  --approval-mode) cat "$GEMINI_CLI_HOME/.gemini/settings.json" ;;
  run) printf '%s\n' "$OPENCODE_CONFIG" "$OPENCODE_CONFIG_CONTENT" ;;
esac
`
	exe := shellClient(t, home, "custom client", script)
	if err := os.Mkdir(filepath.Join(home, ".gemini"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, ".gemini", "settings.json")
	native := `{"mcpServers":{"original":{"command":"client-tool"}},"security":{"flag":true}}`
	if err := os.WriteFile(file, []byte(native), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEMINI_API_KEY", "test")
	ext := Extension{Summary: Summary{Kind: "mcp", Name: "manual"}, Server: Server{Name: "manual", Transport: "stdio", Command: "manual-tool"}}
	for _, test := range []struct {
		provider, config string
		want             []string
	}{
		{"codex", "work", []string{"--profile\nwork\n", "mcp_servers.manual.command"}},
		{"claude", file, []string{"--settings\n" + file + "\n", "--mcp-config"}},
		{"gemini", home, []string{`"original"`, `"flag":true`, "gemini-api-key"}},
		{"opencode", file, []string{"--standalone", file + "\n", `"mcp":{"servers":`}},
	} {
		t.Run(test.provider, func(t *testing.T) {
			req := Request{Agent: test.provider, Dir: home, Launch: Launch{Executable: exe, Config: test.config}, Extensions: []Extension{ext}, Log: func(msg string) { t.Log(msg) }}
			out, err := (Runner{TempDir: temp}).Run(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range append(test.want, "manual-tool") {
				if !strings.Contains(out.Text, want) {
					t.Fatalf("缺少 %q，收到 %s", want, out.Text)
				}
			}
		})
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != native {
		t.Fatal("原始设置被修改", err, string(got))
	}
	if entries, err := os.ReadDir(temp); err != nil || len(entries) > 0 {
		t.Fatal("临时配置未清理", entries, err)
	}
}

func TestOpenCodeKeepsNativeInlineSettings(t *testing.T) {
	dir := t.TempDir()
	exe := shellClient(t, dir, "client", `#!/bin/sh
set -eu
if [ "$1" = "--version" ]; then echo "2.6.7"; exit; fi
test "$OPENCODE_CONFIG" = "$PWD/native.jsonc"
printf '%s\n' "$OPENCODE_CONFIG_CONTENT"
`)
	t.Setenv("OPENCODE_CONFIG", filepath.Join(dir, "native.jsonc"))
	t.Setenv("OPENCODE_CONFIG_CONTENT", `{
		// 由宿主提供
		"model":"native/main","providers":{"native":{"name":"team"}},
		"agents":{"title":{"model":"native/old","temperature":0.3},"worker":{"model":"native/worker"}},
		"mcp":{"servers":{"docs":{"type":"local","command":["native-tool"]}}}
	}`)
	req := Request{Agent: "opencode", Dir: dir, Launch: Launch{Executable: exe}}
	for _, extra := range []bool{false, true} {
		want := []string{"native/main", `"name":"team"`, "native/worker", "native-tool", `"temperature":0.3`, `"effect":"allow"`}
		if extra {
			req.Supplier.ModelOptions.SmallModel = "native/fast"
			req.Extensions = []Extension{{Summary: Summary{Kind: "mcp"}, Server: Server{Name: "board", Transport: "stdio", Command: "board-tool"}}}
			want = append(want, "native/fast", "board-tool")
		} else {
			want = append(want, "native/old")
		}
		out, err := (Runner{TempDir: dir}).Run(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range want {
			if !strings.Contains(out.Text, field) {
				t.Fatalf("合并后缺少 %q，收到 %s", field, out.Text)
			}
		}
	}
}

func TestCLIUsesProjectAndPerCallExtensions(t *testing.T) {
	bin, project, configs := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("VK_PASSWORD", "看板登录密码")
	t.Setenv("VK_API_KEY", "旧版本遗留的密钥")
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
  */opencode) printf '%s\n' "$OPENCODE_CONFIG_CONTENT" > servers.txt ;;
esac
echo '{"ok":true}'
`
	extensions := []Extension{
		{Summary: Summary{Kind: "skill", Name: "交付审查"}, Content: "检查导出的列名"},
		{Summary: Summary{Kind: "mcp", Name: "manual"}, Server: Server{Name: "manual", Transport: "http", URL: "https://example.invalid/mcp"}},
	}
	for _, provider := range []string{"codex", "claude", "gemini", "opencode"} {
		t.Run(provider, func(t *testing.T) {
			shellClient(t, bin, provider, script)
			r := Runner{TempDir: configs}
			out, err := r.Run(t.Context(), Request{Agent: provider, Model: "review-mini", Dir: project, Prompt: "请审查", Extensions: extensions, Log: func(msg string) { t.Log(msg) }})
			if err != nil || out.Text != `{"ok":true}` {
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
				if partial.Text != "已检查两项" || callErr == nil || !strings.Contains(callErr.Error(), "连接中断") {
					t.Fatal("应同时保留原始回复和命令错误", partial, callErr)
				}
			}
			if files, err := os.ReadDir(configs); err != nil || len(files) != 0 {
				t.Fatal("调用临时配置未清理", files, err)
			}
		})
	}
}

func TestSupplierOverridesStayInOneProcess(t *testing.T) {
	dir, temp := t.TempDir(), t.TempDir()
	script := `#!/bin/sh
set -e
if [ "$1" = "--version" ]; then echo "$CLIENT_VERSION"; exit; fi
printf '%s\n' "$@"
case "$1" in
  exec) test "$VK_SUPPLIER_KEY" = "$TEAM_KEY"
      case "$*" in *"model_reasoning_effort=high"*) exit 4 ;; *"model_reasoning_effort=low"*) ;; *) exit 5 ;; esac ;;
  -p) test -z "$CLAUDE_CODE_USE_VERTEX"; test "$CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST" = 1; echo "$ANTHROPIC_BASE_URL"
      test "$ANTHROPIC_DEFAULT_HAIKU_MODEL $ANTHROPIC_DEFAULT_SONNET_MODEL" = "explicit auto-sonnet"
      if [ "$CLAUDE_AUTH" = bearer ]; then
        test "$ANTHROPIC_AUTH_TOKEN" = "$TEAM_KEY" && test -z "$ANTHROPIC_API_KEY" || exit 2
      else
        test "$ANTHROPIC_API_KEY" = "$TEAM_KEY" && test -z "$ANTHROPIC_AUTH_TOKEN" || exit 3
      fi ;;
  --approval-mode) if [ "$TEST_GATEWAY" = yes ]; then test -z "$GEMINI_API_KEY"; else test "$GEMINI_API_KEY" = "$TEAM_KEY"; fi
      test -z "$GOOGLE_GENAI_USE_VERTEXAI"
      echo "$GOOGLE_GEMINI_BASE_URL"; cat "$GEMINI_CLI_HOME/.gemini/settings.json" ;;
  run) test "$VK_SUPPLIER_KEY" = "$TEAM_KEY"; echo "$OPENCODE_CONFIG_CONTENT"
      case "$CLIENT_VERSION $*" in "1."*"--auto"*) exit 6 ;; esac ;;
esac
`
	exe := shellClient(t, dir, "client", script)
	t.Setenv("TEAM_KEY", "example-credential")
	t.Setenv("ANTHROPIC_API_KEY", "native-key")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "native-token")
	t.Setenv("CLAUDE_CODE_USE_VERTEX", "1")
	t.Setenv("GOOGLE_GENAI_USE_VERTEXAI", "true")
	t.Setenv("GEMINI_API_KEY", "native-gemini")
	t.Setenv("VK_SUPPLIER_KEY", "prior-key")
	srv := Extension{Summary: Summary{Kind: "mcp", Name: "docs"}, Server: Server{Name: "docs", Transport: "stdio", Command: "test-tool"}}
	for _, tc := range []struct {
		client, protocol, auth, version string
		want                            []string
	}{
		{"codex", "responses", "", "", []string{"model_provider=vk-team", `wire_api="responses"`, `env_key="VK_SUPPLIER_KEY"`, "mcp_servers.docs.command"}},
		{"claude", "anthropic", "bearer", "", []string{"--mcp-config", "mcp__docs"}},
		{"claude", "anthropic", "api-key", "", []string{"--mcp-config", "mcp__docs"}},
		{"gemini", "gemini", "", "", []string{"gemini-api-key", `"useExternal":false`, "test-tool"}},
		{"gemini", "gemini", "gateway", "", []string{`"selectedType":"gateway"`, `"useExternal":true`, "test-tool"}},
		{"opencode", "openai", "", "1.3.0", []string{`"permission":"allow"`, `"provider":`, "@ai-sdk/openai-compatible", "vk-team/base-model", "test-tool", "{env:VK_SUPPLIER_KEY}"}},
		{"opencode", "responses", "", "opencode v2.6.7", []string{"--standalone", "--auto", `"effect":"allow"`, `"providers":`, `"package":"@opencode/ai/providers/openai"`, "vk-team/base-model", `"mcp":{"servers":`, "test-tool", "{env:VK_SUPPLIER_KEY}"}},
		{"opencode", "anthropic", "bearer", "opencode v2.6.7", []string{`"authToken":"{env:VK_SUPPLIER_KEY}"`, "@opencode/ai/providers/anthropic"}},
		{"opencode", "anthropic", "bearer", "1.3.0", []string{`"authToken":"{env:VK_SUPPLIER_KEY}"`, "@ai-sdk/anthropic"}},
	} {
		t.Run(tc.client+"-"+tc.auth+tc.version, func(t *testing.T) {
			t.Setenv("CLIENT_VERSION", tc.version)
			t.Setenv("CLAUDE_AUTH", tc.auth)
			s := Connection{ID: "TEAM", Name: "团队", KeyEnv: "TEAM_KEY", Endpoint: Endpoint{Protocol: tc.protocol, Auth: tc.auth, BaseURL: "https://team.example/v1", Models: []string{"base-model", "other"}}}
			switch tc.client {
			case "codex":
				s.ModelInfo.ReasoningEffort = "high"
				s.ModelOptions.ReasoningEffort = "low"
			case "claude":
				s.ClaudeModels = map[string]string{"haiku": "auto-haiku", "sonnet": "auto-sonnet"}
				s.ModelOptions.HaikuModel = "explicit"
			case "gemini":
				if tc.auth == "gateway" {
					s.Auth, s.KeyEnv = "", ""
					t.Setenv("TEST_GATEWAY", "yes")
				}
			}
			req := Request{Agent: tc.client, Dir: dir, Supplier: s, Launch: Launch{Executable: exe}, Extensions: []Extension{srv}, Log: func(msg string) { t.Log(msg) }}
			r := Runner{TempDir: temp}
			got, err := r.Run(t.Context(), req)
			if err != nil || strings.Contains(got.Text, os.Getenv("TEAM_KEY")) {
				t.Fatalf("启动失败或密钥出现在参数或配置中 %v", err)
			}
			for _, want := range append(tc.want, s.BaseURL, "--model", "base-model") {
				if !strings.Contains(got.Text, want) {
					t.Fatalf("缺少 %q，实际为 %s", want, got.Text)
				}
			}
		})
	}
	if os.Getenv("VK_SUPPLIER_KEY") != "prior-key" || os.Getenv("ANTHROPIC_AUTH_TOKEN") != "native-token" || os.Getenv("GEMINI_API_KEY") != "native-gemini" {
		t.Fatal("改变了看板进程的原生设置")
	}
	if entries, err := os.ReadDir(temp); err != nil || len(entries) != 0 {
		t.Fatal("临时文件未清理", entries, err)
	}
	t.Setenv("TEAM_KEY", "")
	_, err := (Runner{}).Run(t.Context(), Request{Agent: "codex", Supplier: Connection{ID: "team", KeyEnv: "TEAM_KEY"}, Launch: Launch{Executable: exe}})
	if err == nil || !strings.Contains(err.Error(), "TEAM_KEY") {
		t.Fatal("缺失密钥时应给出变量名", err)
	}
}

func TestSupplierModelLaunch(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = --version ]; then echo "$CLIENT_VERSION"; exit; fi
echo "$@"
case "$1" in
  -p) echo "$ANTHROPIC_DEFAULT_HAIKU_MODEL $ANTHROPIC_DEFAULT_SONNET_MODEL $ANTHROPIC_DEFAULT_OPUS_MODEL"
      echo "$CLAUDE_CODE_MAX_CONTEXT_TOKENS $CLAUDE_CODE_MAX_OUTPUT_TOKENS" ;;
  run) test -z "$OPENAI_API_KEY$VK_SUPPLIER_KEY" || exit 3
      echo "$OPENCODE_CONFIG_CONTENT" ;;
  --approval-mode) echo "$GOOGLE_GEMINI_BASE_URL" ;;
esac
`
	exe := shellClient(t, dir, "read-config", script)
	supplier := Supplier{ID: "TEAM", Name: "团队", BaseURL: "https://team.example/v1", Protocols: []string{"responses", "anthropic", "gemini"},
		Catalog: []Model{
			{ID: "gpt-4o"}, {ID: "gpt-5.3-codex"}, {ID: "claude-haiku-a"}, {ID: "gemini-2.5-pro"},
			{ID: "claude-sonnet-b", ContextWindow: 92000, MaxOutputTokens: 20000},
			{ID: "vendor/fast", ContextWindow: 64000, MaxOutputTokens: 1800},
		},
		Models: []Model{
			{ID: "gpt-5.3-codex", ContextWindow: 192000, MaxOutputTokens: 32000, ReasoningEffort: "high"},
			{ID: "vendor/fast", ContextWindow: 10000},
		},
		Overrides: map[string]Endpoint{"opencode": {Protocol: "responses", ModelOptions: ModelOptions{SmallModel: "vendor/fast"}}},
	}
	t.Setenv("OPENAI_API_KEY", "native-openai")
	t.Setenv("VK_SUPPLIER_KEY", "prior-key")
	for _, tc := range []struct {
		client, model, version string
		want                   []string
	}{
		{"codex", "gpt-5.3-codex", "", []string{"--model gpt-5.3-codex", "model_context_window=192000", "model_reasoning_effort=high"}},
		{"claude", "", "", []string{"--model claude-sonnet-b", "claude-haiku-a claude-sonnet-b claude-sonnet-b", "92000 20000"}},
		{"gemini", "", "", []string{"--model gemini-2.5-pro", "https://team.example\n"}},
		{"opencode", "gpt-5.3-codex", "1.3.0", []string{"--model vk-team/gpt-5.3-codex", `"context":192000`, `"output":32000`, `"reasoning":true`,
			`"small_model":"vk-team/vendor/fast"`, `"vendor/fast":`, `"context":10000`, `"output":1800`}},
		{"opencode", "gpt-5.3-codex", "2.6.0", []string{"--model vk-team/gpt-5.3-codex", `"context":192000`, `"output":32000`, `"reasoning":{"supported":true}`,
			`"title":{"model":"vk-team/vendor/fast"`, `"modelID":"vendor/fast"`, `"context":10000`, `"output":1800`}},
	} {
		t.Run(tc.client+tc.version, func(t *testing.T) {
			t.Setenv("CLIENT_VERSION", tc.version)
			s, err := supplier.ForClient(tc.client, tc.model, ModelOptions{})
			if err != nil {
				t.Fatal(err)
			}
			req := Request{Agent: tc.client, Dir: dir, Launch: Launch{Executable: exe}, Supplier: s, Model: tc.model}
			got, err := (Runner{TempDir: t.TempDir()}).Run(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(got.Text+"\n", want) {
					t.Fatalf("缺少 %q，收到 %s", want, got.Text)
				}
			}
		})
	}
}
