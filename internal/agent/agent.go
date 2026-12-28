package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Agent 是看板可选的执行器。命令存在只表示已安装，登录状态由各自的 CLI 管理。
type Agent struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	Available         bool       `json:"available"`
	Executable        string     `json:"executable,omitempty"`
	Managed           *Installed `json:"managed,omitempty"`
	Problem           string     `json:"problem,omitempty"`
	DefaultSupplierID string     `json:"defaultSupplierId,omitempty"`
	Launches          LaunchSet  `json:"-"`
}

type Runner struct {
	TempDir string
}

func (r Runner) Agents() []Agent {
	items := make([]Agent, len(clients))
	for i, c := range clients {
		path, err := exec.LookPath(c.id)
		items[i] = Agent{ID: c.id, Name: c.name, Executable: path, Available: err == nil}
	}
	return items
}

// Result 只把本轮回复和客户端的原生会话标识交给编排层。
type Result struct {
	Text      string
	SessionID string
}

type Request struct {
	Keys       Keys   `json:"-"`
	Node       string `json:"-"`
	SessionID  string
	SessionDir string
	Supplier   Connection
	Launch     Launch
	Agent      string
	Model      string
	Dir        string
	Prompt     string
	Extensions []Extension
	Log        func(string)
}

func (r Runner) Run(ctx context.Context, req Request) (Result, error) {
	var servers []Server
	var prompt strings.Builder
	prompt.WriteString(req.Prompt)
	for _, ext := range req.Extensions {
		if ext.Kind == "skill" {
			if req.SessionID != "" {
				continue
			}
			fmt.Fprintf(&prompt, "\n\n请遵循以下技能 %s", ext.Name)
			if ext.Dir != "" {
				fmt.Fprintf(&prompt, "（资源目录 %s）", ext.Dir)
			}
			fmt.Fprintf(&prompt, "：\n%s\n", ext.Content)
		} else {
			srv, err := ext.Server.WithKeys(req.Keys).resolve()
			if err != nil {
				return Result{}, fmt.Errorf("MCP %s：%w", ext.Name, err)
			}
			servers = append(servers, srv)
			if req.SessionID == "" {
				fmt.Fprintf(&prompt, "\n已启用 MCP 服务 %s，可按需调用。", ext.Name)
			}
		}
	}
	req.Prompt = prompt.String()
	return r.cli(ctx, req, servers)
}

// 看板的访问凭据及旧版内置代理密钥不参与客户端配置。
func clientVariable(name string) bool {
	return name != "VK_PASSWORD" && name != "VK_USERNAME" && name != "VK_API_KEY"
}

func ChildEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if clientVariable(name) {
			env = append(env, entry)
		}
	}
	return env
}
