package agent

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
)

// Supplier 只保存密钥名称。同一供应商可以为不同客户端提供不同的接口与模型。
type Supplier struct {
	ID      string              `json:"id"`
	Name    string              `json:"name"`
	KeyEnv  string              `json:"keyEnv,omitempty"`
	Clients map[string]Endpoint `json:"clients"`
}

type Endpoint struct {
	Protocol string   `json:"protocol"`
	BaseURL  string   `json:"baseUrl"`
	Models   []string `json:"models"`
	Auth     string   `json:"auth,omitempty"`
}

func Protocols(client string) []string {
	switch client {
	case "codex":
		return []string{"responses"}
	case "claude":
		return []string{"anthropic"}
	case "gemini":
		return []string{"gemini"}
	case "opencode":
		return []string{"openai", "responses", "anthropic", "gemini"}
	}
	return nil
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)

// Keys 只在单次启动或解析扩展时读取，不改写看板进程的环境。
type Keys map[string]string

func (k Keys) Lookup(name string) string {
	if name == "" || !clientVariable(name) {
		return ""
	}
	if value := k[name]; value != "" {
		return value
	}
	return os.Getenv(name)
}

func ValidKeyName(name string) bool {
	return envName.MatchString(name) && clientVariable(name)
}

func (s *Supplier) Validate() error {
	s.Name = strings.TrimSpace(s.Name)
	s.KeyEnv = strings.TrimSpace(s.KeyEnv)
	if s.Name == "" || len(s.Clients) == 0 {
		return errors.New("请填写供应商名称并选择至少一个客户端")
	}
	if s.KeyEnv != "" && !ValidKeyName(s.KeyEnv) {
		return errors.New("请填写客户端可用的密钥名称，例如 TEAM_API_KEY")
	}
	for client, ep := range s.Clients {
		if !slices.Contains(Protocols(client), ep.Protocol) {
			return fmt.Errorf("%s 不支持所选协议", client)
		}
		ep.BaseURL = strings.TrimRight(strings.TrimSpace(ep.BaseURL), "/")
		u, err := url.Parse(ep.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return fmt.Errorf("请为 %s 填写 HTTP 或 HTTPS 接口根地址，凭据使用密钥名称引用", client)
		}
		if ep.Auth != "" && !(client == "claude" && (ep.Auth == "bearer" || ep.Auth == "api-key")) {
			return fmt.Errorf("%s 不支持所选认证方式", client)
		}
		models := []string{}
		for _, model := range ep.Models {
			if m := strings.TrimSpace(model); m != "" && !slices.Contains(models, m) {
				models = append(models, m)
			}
		}
		if len(models) == 0 && client == "opencode" {
			return errors.New("请为 OpenCode 指定至少一个模型")
		}
		ep.Models = models
		s.Clients[client] = ep
	}
	return nil
}

func (s Supplier) MissingKey(keys Keys) bool {
	return s.KeyEnv != "" && keys.Lookup(s.KeyEnv) == ""
}

// Connection 是单次启动所用的配置。密钥只在组装子进程环境时解析。
type Connection struct {
	ID     string
	Name   string
	KeyEnv string
	Endpoint
}

func (s Supplier) ForClient(client string) (Connection, error) {
	ep, ok := s.Clients[client]
	if !ok {
		return Connection{}, fmt.Errorf("供应商「%s」未启用 %s，请在代理中心调整", s.Name, client)
	}
	return Connection{ID: s.ID, Name: s.Name, KeyEnv: s.KeyEnv, Endpoint: ep}, nil
}

// 当前方案只影响这次启动，不修改看板进程环境或其他并行调用。
func withoutVars(env []string, names ...string) []string {
	return slices.DeleteFunc(env, func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(names, name)
	})
}

func (s Connection) openCode(config map[string]any, model string, v2 bool) string {
	id := "vk-" + strings.ToLower(s.ID)
	options := map[string]any{"baseURL": s.BaseURL}
	if s.KeyEnv != "" {
		options["apiKey"] = "{env:VK_SUPPLIER_KEY}"
	}
	if v2 {
		pkg := map[string]string{"openai": "openai-compatible", "responses": "openai-compatible/responses", "anthropic": "anthropic", "gemini": "google"}[s.Protocol]
		entry := map[string]any{"name": s.Name, "package": "@opencode/ai/providers/" + pkg, "settings": options,
			"models": map[string]any{model: map[string]string{"modelID": model}}}
		config["providers"] = map[string]any{id: entry}
	} else {
		pkg := map[string]string{"openai": "openai-compatible", "responses": "openai", "anthropic": "anthropic", "gemini": "google"}[s.Protocol]
		entry := map[string]any{"name": s.Name, "npm": "@ai-sdk/" + pkg, "options": options,
			"models": map[string]any{model: map[string]string{"name": model}}}
		config["provider"] = map[string]any{id: entry}
	}
	return id + "/" + model
}
