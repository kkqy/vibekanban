package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/board"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
)

func TestSettingsMigrationAndPrivateKeys(t *testing.T) {
	dataDir := t.TempDir()
	projects, imports := t.TempDir(), t.TempDir()
	t.Setenv("VK_PROJECTS_DIR", projects)
	t.Setenv("VK_IMPORT_DIR", imports)
	t.Setenv("VK_CONCURRENCY", "7")
	t.Setenv("VK_TIMEOUT", "9m")
	t.Setenv("VK_DEFAULT_AGENT", "claude")
	t.Setenv("TEAM_TOKEN", "")
	c := openAPIClient(t, dataDir)
	initial := board.Settings{ProjectsDir: projects, ImportDir: imports, Concurrency: 7, Timeout: "9m", DefaultAgent: "claude"}
	if got := request[board.Settings](c, "GET", "settings", nil, 200); got != initial {
		t.Fatal(got)
	}
	s := board.Settings{ProjectsDir: t.TempDir(), ImportDir: t.TempDir(), Concurrency: 2, Timeout: "45m", DefaultAgent: "gemini"}
	request[board.Settings](c, "PUT", "settings", s, 200)
	invalid := s
	invalid.Timeout = "0s"
	request[any](c, "PUT", "settings", invalid, 422)
	if request[board.Settings](c, "GET", "settings", nil, 200) != s {
		t.Fatal("无效时限覆盖了已有设置")
	}
	dirs := request[board.DirectoryList](c, "GET", "project-directories", nil, 200)
	if dirs.Path != s.ProjectsDir {
		t.Fatal(dirs)
	}
	sup := agent.Supplier{Name: "团队", KeyEnv: "TEAM_TOKEN", Clients: map[string]agent.Endpoint{"claude": {Protocol: "anthropic", BaseURL: "https://example.test"}}}
	if !request[service.SupplierInfo](c, "POST", "suppliers", sup, 201).MissingKey {
		t.Fatal("未标识缺少密钥")
	}
	const value = "only-in-the-key-file"
	data := map[string]string{"value": value}
	request[any](c, "PUT", "settings/keys/VK_PASSWORD", data, 422)
	path := "settings/keys/TEAM_TOKEN"
	body := request[json.RawMessage](c, "PUT", path, data, 200)
	for _, url := range []string{"settings/keys", "settings", "suppliers", "providers"} {
		body = append(body, request[json.RawMessage](c, "GET", url, nil, 200)...)
	}
	if bytes.Contains(body, []byte(value)) || os.Getenv("TEAM_TOKEN") != "" {
		t.Fatal("密钥出现在接口响应或进程环境中")
	}
	if err := c.board.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dataDir, "credentials.json")
	st, err := os.Stat(file)
	if err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
		t.Fatalf("密钥文件权限不正确 %v %v", st, err)
	}
	for _, name := range []string{"settings.json", "board.db"} {
		raw, err := os.ReadFile(filepath.Join(dataDir, name))
		if err != nil || bytes.Contains(raw, []byte(value)) {
			t.Fatalf("不应在 %s 保存密钥 %v", name, err)
		}
	}
	t.Setenv("VK_CONCURRENCY", "1")
	c = openAPIClient(t, dataDir)
	defer c.board.Close()
	if loaded := request[board.Settings](c, "GET", "settings", nil, 200); loaded != s {
		t.Fatal(loaded)
	}
	if request[[]service.SupplierInfo](c, "GET", "suppliers", nil, 200)[0].MissingKey {
		t.Fatal("重启后未加载已保存的密钥")
	}
	t.Setenv("TEAM_TOKEN", "from-environment")
	cleared := request[service.KeyStatus](c, "DELETE", path, nil, 200)
	if cleared.Saved || !cleared.Environment {
		t.Fatal(cleared)
	}
	if raw, err := os.ReadFile(file); err != nil || bytes.Contains(raw, []byte(value)) {
		t.Fatal("原密钥未清除")
	}
}

func TestClientInstallationLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("模拟 npm 使用 shell 脚本")
	}
	bin := t.TempDir()
	script := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nset -e\n"+body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	script("node", "echo v24.1.0")
	script("claude", "echo 2.1.0")
	script("npm", `
if [ "$1" = "--version" ]; then echo 11.0.0; exit; fi
for spec do :; done
case "$spec" in
  @openai/codex@latest) version=1.0.0 ;;
  @openai/codex@2.0.0) version=2.0.0 ;;
  @openai/codex@3.0.0) echo '等候取消'; exec /bin/sleep 60 ;;
  *) exit 5 ;;
esac
/bin/mkdir -p node_modules/.bin node_modules/@openai/codex
printf '{"version":"%s"}' "$version" > node_modules/@openai/codex/package.json
printf '#!/bin/sh\n[ "%s" = "1.0.0" ] || exit 1\necho "%s"\n' "$version" "$version" > node_modules/.bin/codex
/bin/cat >> node_modules/.bin/codex <<'SCRIPT'
if [ "$1" = exec ]; then
    echo '{"type":"thread.started","thread_id":"local"}'
    printf '%s\n' '{"type":"item.completed","item":{"type":"agent_message","text":"{\"status\":\"completed\",\"reason\":\"\",\"summary\":\"安装生效\",\"outputs\":null}"}}'
    echo '{"type":"turn.completed"}'
fi
SCRIPT
/bin/chmod +x node_modules/.bin/codex
`)
	t.Setenv("PATH", bin)
	t.Setenv("VK_CLI", "codex,claude")
	c := newAPIClient(t)
	wait := func(status string) {
		t.Helper()
		deadline := time.After(6 * time.Second)
		for {
			ch := c.board.Changed()
			job := c.board.Agents.Installation("codex")
			if job == nil {
				t.Fatal("缺少安装任务")
			}
			if job.Status == status && (status != "running" || strings.Contains(strings.Join(job.Logs, "\n"), "等候取消")) {
				return
			}
			select {
			case <-ch:
			case <-deadline:
				t.Fatalf("等待 %s 超时，任务 %+v", status, job)
			}
		}
	}
	if c.board.Agents.Installation("codex") != nil || c.board.Agents.Installation("claude") != nil {
		t.Fatal("旧版 VK_CLI 不应再触发安装")
	}
	settings := request[bp.Values](c, "GET", "settings", nil, 200)
	settings["preinstall"] = []string{"codex"}
	saved := request[bp.Values](c, "PUT", "settings", settings, 200)
	if _, present := saved["preinstall"]; present || c.board.Agents.Installation("codex") != nil {
		t.Fatal("保存旧版设置不应保留自动安装选项或触发安装")
	}
	endpoint := "providers/codex/install"
	request[any](c, "POST", endpoint, map[string]string{"action": "install"}, 202)
	wait("completed")
	update := func(version string) map[string]string {
		return map[string]string{"action": "update", "version": version}
	}
	request[any](c, "POST", "providers/other/install", update("1.0.0"), 404)
	request[any](c, "POST", endpoint, update("file:other"), 422)
	request[any](c, "POST", endpoint, update("2.0.0"), 202)
	wait("failed")
	request[any](c, "POST", endpoint, update("3.0.0"), 202)
	wait("running")
	request[any](c, "POST", endpoint, update("1.0.0"), 409)
	request[any](c, "POST", endpoint+"/cancel", nil, 202)
	wait("canceled")
	providers := func() []agent.Agent { return request[[]agent.Agent](c, "GET", "providers", nil, 200) }
	a := providers()[0]
	if !a.Available || a.Managed == nil || a.Managed.Version != "1.0.0" || a.Executable != a.Managed.Executable {
		t.Fatalf("失败和取消后原版本应保持可用 %+v", a)
	}
	// 进程 PATH 中没有 codex。验证已安装程序能被新项目的调用立即使用。
	path := c.project("安装后的项目")
	op := request[bp.Operation](c, "POST", path+"operations", bp.Operation{Name: "调用", Target: "project"}, 201)
	c.addGraph(path, "验证调用", true, []bp.Node{entry("start", op), {ID: "call", Kind: "agent.call", Inputs: map[string]bp.Values{"prompt": {"default": "验证"}}}}, link("start", "call"))
	dispatch := request[board.Dispatch](c, "POST", "operations/"+op.ID+"/trigger", bp.Values{"args": bp.Values{}}, 202)
	c.wait(dispatch.RunIDs[0], "completed")
	script("codex", "echo 9.0.0")
	if providers()[0].Executable != a.Executable {
		t.Fatal("应优先使用看板安装的版本")
	}
	set := agent.LaunchSet{ActiveID: "pick", Items: []agent.Launch{{ID: "pick", Name: "指定路径", Executable: filepath.Join(bin, "codex")}}}
	request[any](c, "PUT", "providers/codex/launches", set, 200)
	if providers()[0].Executable != set.Items[0].Executable {
		t.Fatal("未遵从启动方案")
	}
	request[any](c, "POST", endpoint, map[string]string{"action": "uninstall"}, 202)
	wait("completed")
	if a := providers()[0]; !a.Available || a.Managed != nil {
		t.Fatal("卸载应只删除托管副本")
	}
	request[any](c, "POST", endpoint, map[string]string{"action": "uninstall"}, 422)
}
