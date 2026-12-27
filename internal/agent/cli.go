package agent

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

func (r Runner) cli(ctx context.Context, req Request, servers []Server) (string, error) {
	var args []string
	env := ChildEnv()
	switch req.Agent {
	case "codex":
		args = []string{"exec", "--skip-git-repo-check", "--sandbox", "workspace-write", "--color", "never"}
	case "claude":
		args = []string{"-p", "--permission-mode", "acceptEdits", "--output-format", "text"}
	case "gemini":
		args = []string{"--approval-mode", "auto_edit", "-p", "请完成标准输入中的任务。"}
		// 只在本次非交互会话中信任任务目录，不修改用户已信任的目录列表。
		env = append(env, "GEMINI_CLI_TRUST_WORKSPACE=true")
	case "opencode":
		args = []string{"run"}
		// OpenCode 2 默认复用后台服务。独立进程才能读取每次任务各自的配置。
		check := exec.CommandContext(ctx, "opencode", "--version")
		check.Env = env
		version, _ := check.Output()
		if strings.HasPrefix(strings.TrimPrefix(strings.TrimPrefix(string(version), "opencode "), "v"), "2.") {
			args = append(args, "--standalone")
		}
	default:
		return "", fmt.Errorf("未知代理 %q", req.Agent)
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if len(servers) > 0 {
		if req.Agent == "codex" {
			for _, s := range servers {
				if s.Transport == "sse" {
					return "", fmt.Errorf("Codex 不支持 SSE，请为 %s 配置 Streamable HTTP", s.Name)
				}
				config, extraEnv := codexConfig(s)
				args = append(args, config...)
				env = append(env, extraEnv...)
			}
		} else {
			dir, err := os.MkdirTemp(r.TempDir, "mcp-")
			if err != nil {
				return "", err
			}
			defer os.RemoveAll(dir)
			path := filepath.Join(dir, "mcp.json")
			if req.Agent == "gemini" {
				// 系统级配置要求管理员所有权。使用单次会话的用户配置，不改动项目文件。
				if err := os.Mkdir(filepath.Join(dir, ".gemini"), 0700); err != nil {
					return "", err
				}
				path = filepath.Join(dir, ".gemini", "settings.json")
			}
			config := mcpConfig(req.Agent, servers)
			if req.Agent == "gemini" && os.Getenv("GEMINI_API_KEY") != "" {
				config["security"] = map[string]any{"auth": map[string]string{"selectedType": "gemini-api-key"}}
			}
			data, err := json.Marshal(config)
			if err != nil {
				return "", err
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				return "", err
			}
			switch req.Agent {
			case "claude":
				args = append(args, "--mcp-config", path)
				for _, srv := range servers {
					args = append(args, "--allowedTools", "mcp__"+srv.Name)
				}
			case "gemini":
				env = append(env, "GEMINI_CLI_HOME="+dir)
			case "opencode":
				env = append(env, "OPENCODE_CONFIG="+path)
			}
		}
	}
	cmd := exec.CommandContext(ctx, req.Agent, args...)
	cmd.Dir = req.Dir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(req.Prompt)
	cmd.WaitDelay = 2 * time.Second
	handleCancel(cmd)
	var out bytes.Buffer
	errLog := &diagnostics{log: req.Log}
	cmd.Stdout = &out
	cmd.Stderr = errLog
	err := cmd.Run()
	response := strings.TrimSpace(ansi.ReplaceAllString(out.String(), ""))
	if ctx.Err() != nil {
		return response, ctx.Err()
	}
	if errors.Is(err, exec.ErrNotFound) {
		return "", fmt.Errorf("找不到 %s，请安装并登录，或更换代理", req.Agent)
	}
	if err != nil {
		return response, fmt.Errorf("%s 执行失败（%w）：%s", req.Agent, err, cmp.Or(errLog.last, response))
	}
	if response == "" {
		return "", fmt.Errorf("%s 没有返回执行结果，请检查登录状态和执行记录", req.Agent)
	}
	return response, nil
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

type diagnostics struct {
	last string
	log  func(string)
}

func (d *diagnostics) Write(p []byte) (int, error) {
	if msg := strings.TrimSpace(ansi.ReplaceAllString(string(p), "")); msg != "" {
		d.last = msg
		d.log(msg)
	}
	return len(p), nil
}

func mcpConfig(provider string, servers []Server) map[string]any {
	items := make(map[string]any)
	for _, s := range servers {
		c := map[string]any{}
		if s.Transport == "stdio" {
			if provider == "opencode" {
				c["type"], c["command"] = "local", append([]string{s.Command}, s.Args...)
				if len(s.Env) != 0 {
					c["environment"] = s.Env
				}
			} else {
				c["command"] = s.Command
				if len(s.Args) != 0 {
					c["args"] = s.Args
				}
				if len(s.Env) != 0 {
					c["env"] = s.Env
				}
			}
			if s.Dir != "" && provider != "claude" {
				c["cwd"] = s.Dir
			}
		} else {
			switch provider {
			case "opencode":
				c["type"], c["url"] = "remote", s.URL
			case "gemini":
				if s.Transport == "http" {
					c["httpUrl"] = s.URL
				} else {
					c["url"] = s.URL
				}
			default:
				c["type"], c["url"] = s.Transport, s.URL
			}
			if len(s.Headers) > 0 {
				c["headers"] = s.Headers
			}
		}
		if provider == "gemini" {
			c["trust"] = true
		}
		items[s.Name] = c
	}
	if provider == "opencode" {
		return map[string]any{"mcp": items}
	}
	return map[string]any{"mcpServers": items}
}

// Codex 的 -c 接收 TOML。令牌通过环境变量传递，不拼入命令行参数。
func codexConfig(s Server) (args, env []string) {
	prefix := "mcp_servers." + s.Name + "."
	set := func(name string, value any) {
		data, _ := json.Marshal(value)
		args = append(args, "-c", prefix+name+"="+string(data))
	}
	if s.Transport == "stdio" {
		set("command", s.Command)
		if len(s.Args) > 0 {
			set("args", s.Args)
		}
		if s.Dir != "" {
			set("cwd", s.Dir)
		}
		if len(s.Env) > 0 {
			keys := slices.Sorted(maps.Keys(s.Env))
			set("env_vars", keys)
			for _, k := range keys {
				env = append(env, k+"="+s.Env[k])
			}
		}
	} else {
		set("url", s.URL)
		for i, key := range slices.Sorted(maps.Keys(s.Headers)) {
			name := fmt.Sprintf("VK_MCP_%s_%d", s.Name, i)
			env = append(env, name+"="+s.Headers[key])
			set("env_http_headers."+key, name)
		}
	}
	return args, env
}
