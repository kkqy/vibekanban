package agent

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Agent 是看板可选的执行器。命令存在只表示已安装，登录状态由各自的 CLI 管理。
type Agent struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Model     string `json:"model,omitempty"`
}

type Runner struct {
	APIBase string
	APIKey  string
	Model   string
	TempDir string
}

func (r Runner) Agents() []Agent {
	items := []Agent{
		{ID: "codex", Name: "Codex"},
		{ID: "claude", Name: "Claude Code"},
		{ID: "gemini", Name: "Gemini CLI"},
		{ID: "opencode", Name: "OpenCode"},
	}
	for i, a := range items {
		_, err := exec.LookPath(a.ID)
		items[i].Available = err == nil
	}
	return append(items, Agent{
		ID: "api", Name: "内置代理", Model: r.Model,
		Available: r.Model != "" && (r.APIBase != "" || r.APIKey != ""),
	})
}

type Turn struct {
	Prompt string `json:"prompt"`
	Reply  string `json:"reply"`
}

type Report struct {
	Model string             `json:"model,omitempty"`
	Usage map[string]float64 `json:"usage,omitempty"`
	Tools []map[string]any   `json:"tools,omitempty"`
}

type Request struct {
	History    []Turn
	Report     *Report
	Agent      string
	Model      string
	Dir        string
	Prompt     string
	Extensions []Extension
	Log        func(string)
}

func (r Runner) Run(ctx context.Context, req Request) (string, error) {
	var servers []Server
	var prompt strings.Builder
	prompt.WriteString(req.Prompt)
	for _, ext := range req.Extensions {
		if ext.Kind == "skill" {
			fmt.Fprintf(&prompt, "\n\n请遵循以下技能 %s", ext.Name)
			if ext.Dir != "" {
				fmt.Fprintf(&prompt, "（资源目录 %s）", ext.Dir)
			}
			fmt.Fprintf(&prompt, "：\n%s\n", ext.Content)
		} else {
			srv, err := ext.Server.resolve()
			if err != nil {
				return "", fmt.Errorf("MCP %s：%w", ext.Name, err)
			}
			servers = append(servers, srv)
			fmt.Fprintf(&prompt, "\n已启用 MCP 服务 %s，可按需调用。", ext.Name)
		}
	}
	req.Prompt = prompt.String()
	if req.Agent == "api" {
		req.Model = cmp.Or(req.Model, r.Model)
		return r.chat(ctx, req, servers)
	}
	return r.cli(ctx, req, servers)
}

// 看板的访问凭据只用于 HTTP 鉴权。
func ChildEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if name != "VK_PASSWORD" && name != "VK_USERNAME" && name != "VK_API_KEY" {
			env = append(env, entry)
		}
	}
	return env
}
