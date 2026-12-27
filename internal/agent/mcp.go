package agent

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var variable = regexp.MustCompile(`\$\{([a-zA-Z_][a-zA-Z_0-9]*)(:-[^}]*)?\}|\{env:([a-zA-Z_][a-zA-Z_0-9]*)\}`)

// 在启动时填入服务端环境变量，更新密钥无需重新导入。
func (s Server) resolve() (Server, error) {
	var missing string
	expand := func(value string) string {
		return variable.ReplaceAllStringFunc(value, func(match string) string {
			m := variable.FindStringSubmatch(match)
			name := m[1] + m[3]
			if name != "VK_PASSWORD" && name != "VK_USERNAME" && name != "VK_API_KEY" {
				if value, ok := os.LookupEnv(name); ok && value != "" {
					return value
				}
			}
			if m[2] == "" {
				missing = name
			}
			return strings.TrimPrefix(m[2], ":-")
		})
	}
	s.Command, s.Dir, s.URL = expand(s.Command), expand(s.Dir), expand(s.URL)
	s.Args = slices.Clone(s.Args)
	for i, arg := range s.Args {
		s.Args[i] = expand(arg)
	}
	s.Env, s.Headers = maps.Clone(s.Env), maps.Clone(s.Headers)
	for _, values := range []map[string]string{s.Env, s.Headers} {
		for k, v := range values {
			values[k] = expand(v)
		}
	}
	if missing != "" {
		return s, fmt.Errorf("请配置环境变量 %s", missing)
	}
	return s, nil
}

type headers map[string]string

func (h headers) RoundTrip(r *http.Request) (*http.Response, error) {
	req := r.Clone(r.Context())
	for name, value := range h {
		req.Header.Set(name, value)
	}
	return http.DefaultTransport.RoundTrip(req)
}

func (s Server) connect(ctx context.Context, dir string) (*mcp.ClientSession, error) {
	var transport mcp.Transport
	if s.Transport == "stdio" {
		cmd := exec.CommandContext(ctx, s.Command, s.Args...)
		cmd.Dir = dir
		if s.Dir != "" {
			cmd.Dir = s.Dir
		}
		cmd.Env = ChildEnv()
		for name, value := range s.Env {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
		transport = &mcp.CommandTransport{Command: cmd}
	} else {
		client := &http.Client{Transport: headers(s.Headers)}
		if s.Transport == "sse" {
			transport = &mcp.SSEClientTransport{Endpoint: s.URL, HTTPClient: client}
		} else {
			transport = &mcp.StreamableClientTransport{Endpoint: s.URL, HTTPClient: client}
		}
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "vibekanban", Version: "1"}, nil)
	return client.Connect(ctx, transport, nil)
}

func (s Server) Test(ctx context.Context, dir string) ([]string, error) {
	s, err := s.resolve()
	if err != nil {
		return nil, err
	}
	session, err := s.connect(ctx, dir)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	var names []string
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		names = append(names, tool.Name)
	}
	return names, nil
}

type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Input       any    `json:"inputSchema"`
	Output      any    `json:"outputSchema,omitempty"`
}

func (s Server) Tools(ctx context.Context, dir string) ([]Tool, error) {
	resolved, err := s.resolve()
	if err != nil {
		return nil, err
	}
	session, err := resolved.connect(ctx, dir)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	tools := []Tool{}
	for t, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		tools = append(tools, Tool{t.Name, t.Description, t.InputSchema, t.OutputSchema})
	}
	return tools, nil
}

func (s Server) Call(ctx context.Context, dir, name string, args map[string]any) (any, any, error) {
	resolved, err := s.resolve()
	if err != nil {
		return nil, nil, err
	}
	session, err := resolved.connect(ctx, dir)
	if err != nil {
		return nil, nil, err
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return nil, nil, err
	}
	if result.IsError {
		return result, nil, fmt.Errorf("MCP 工具 %s 返回错误", name)
	}
	return result, result.StructuredContent, nil
}
