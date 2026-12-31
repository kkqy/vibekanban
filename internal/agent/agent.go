package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// 顺序同时决定未指定默认客户端时的查找顺序。
type clientSpec struct {
	id, name, pkg, key string
	protocols          []string
}

var clients = []clientSpec{
	{"codex", "Codex", "@openai/codex", "CODEX_API_KEY", []string{"responses"}},
	{"claude", "Claude Code", "@anthropic-ai/claude-code", "ANTHROPIC_API_KEY", []string{"anthropic"}},
	{"gemini", "Gemini CLI", "@google/gemini-cli", "GEMINI_API_KEY", []string{"gemini"}},
	{"opencode", "OpenCode", "opencode-ai", "OPENAI_API_KEY", []string{"openai", "responses", "anthropic", "gemini"}},
}

func clientByID(id string) clientSpec {
	for _, c := range clients {
		if c.id == id {
			return c
		}
	}
	return clientSpec{}
}

func ClientPackage(id string) string { return clientByID(id).pkg }
func ClientKey(id string) string     { return clientByID(id).key }
func Protocols(id string) []string   { return slices.Clone(clientByID(id).protocols) }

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

// Agents 只列出支持的客户端。选定启动方案后再查找可执行程序。
func (Runner) Agents() []Agent {
	items := make([]Agent, len(clients))
	for i, c := range clients {
		items[i] = Agent{ID: c.id, Name: c.name}
	}
	return items
}

// Result 中模型和令牌用量只取自客户端报告，缺失时不回填配置值。
type Result struct {
	Limit     string
	ResetsAt  int64
	Text      string
	SessionID string
	Model     string
	Usage     map[string]int64
}

type Input struct {
	Text      string
	RequestID string
	Values    map[string]any
	Done      chan error
}

type Request struct {
	Interactive          bool
	Control              chan Input
	Keys                 Keys   `json:"-"`
	Node                 string `json:"-"`
	SessionID            string
	SessionDir           string
	Supplier             Connection
	Launch               Launch
	Agent                string
	Model                string
	Dir                  string
	Prompt               string
	ResponseInstructions string
	OutputSchema         []byte
	Extensions           []Extension
	Log                  func(string)
	Event                func(kind string, data map[string]any)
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
	if req.ResponseInstructions != "" {
		prompt.WriteString("\n\n")
		prompt.WriteString(req.ResponseInstructions)
	}
	req.Prompt = prompt.String()
	return r.cli(ctx, req, servers)
}
