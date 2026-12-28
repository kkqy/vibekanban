package agent

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/tidwall/jsonc"
	"gopkg.in/yaml.v3"
)

// 扩展列表和导入预览只发送摘要，连接参数、令牌和技能正文保存在服务端。
type Summary struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Source      string   `json:"source"`
	Clients     []string `json:"clients,omitempty"`
	Transport   string   `json:"transport,omitempty"`
}

type Extension struct {
	Summary
	Server  Server `json:"server,omitzero"`
	Content string `json:"content,omitempty"`
	Dir     string `json:"dir,omitempty"`
}

type Server struct {
	keys      Keys
	Name      string            `json:"name,omitempty"`
	Transport string            `json:"transport"`
	Command   string            `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	Dir       string            `json:"dir,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	URL       string            `json:"url,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
}

type ImportFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

func ParseFile(file ImportFile) ([]Extension, error) {
	body := strings.TrimSpace(strings.TrimPrefix(file.Content, "\ufeff"))
	if strings.HasPrefix(body, "---") || strings.EqualFold(filepath.Base(file.Name), "SKILL.md") {
		body = strings.ReplaceAll(body, "\r\n", "\n")
		rest, ok := strings.CutPrefix(body, "---\n")
		header, content, found := strings.Cut(rest, "\n---")
		var info struct{ Name, Description string }
		if !ok || !found || yaml.Unmarshal([]byte(header), &info) != nil || strings.TrimSpace(info.Name) == "" || strings.TrimSpace(content) == "" {
			return nil, errors.New("SKILL.md 需要包含名称的 YAML 文件头和技能正文")
		}
		return []Extension{{
			Summary: Summary{ID: "skill:" + info.Name, Kind: "skill", Name: info.Name, Description: info.Description, Source: file.Name},
			Content: strings.TrimSpace(content),
		}}, nil
	}

	// 将 Codex 的 TOML 和其他客户端的 JSON/JSONC 转成同一种配置，再按传输方式处理。
	var root map[string]json.RawMessage
	data := jsonc.ToJSON([]byte(body))
	if strings.HasSuffix(file.Name, ".toml") || !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		var doc map[string]any
		if _, err := toml.Decode(body, &doc); err != nil {
			return nil, fmt.Errorf("TOML 格式错误：%w", err)
		}
		var err error
		data, err = json.Marshal(doc)
		if err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("JSON 格式错误：%w", err)
	}
	var entries map[string]json.RawMessage
	for _, key := range []string{"mcpServers", "mcp_servers", "servers", "mcp"} {
		if raw, ok := root[key]; ok {
			if err := json.Unmarshal(raw, &entries); err != nil {
				return nil, fmt.Errorf("%s 应为服务名称和配置的映射", key)
			}
			if key == "mcp" && entries["servers"] != nil {
				var nested map[string]json.RawMessage
				if err := json.Unmarshal(entries["servers"], &nested); err != nil {
					return nil, fmt.Errorf("mcp.servers 格式错误：%w", err)
				}
				entries = nested
			}
			break
		}
	}
	result, err := parseServers(file.Name, entries)
	if err != nil {
		return nil, err
	}
	// Claude Code 将每个项目的本地 MCP 服务单独保存在 projects 下。
	if raw := root["projects"]; raw != nil {
		var projects map[string]struct {
			MCPServers map[string]json.RawMessage
		}
		if err := json.Unmarshal(raw, &projects); err != nil {
			return nil, fmt.Errorf("读取项目配置失败：%w", err)
		}
		for _, path := range slices.Sorted(maps.Keys(projects)) {
			local, err := parseServers(file.Name+" · "+path, projects[path].MCPServers)
			if err != nil {
				return nil, err
			}
			result = append(result, local...)
		}
	}
	return result, nil
}

func parseServers(source string, entries map[string]json.RawMessage) ([]Extension, error) {
	var result []Extension
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		var cfg struct {
			Type        string
			Command     json.RawMessage
			Args        []string
			Cwd         string
			Env         map[string]string
			EnvVars     []json.RawMessage `json:"env_vars"`
			Environment map[string]string
			URL         string
			HTTPURL     string
			Headers     map[string]string
			HTTPHeaders map[string]string `json:"http_headers"`
			EnvHeaders  map[string]string `json:"env_http_headers"`
			Bearer      string            `json:"bearer_token_env_var"`
		}
		if err := json.Unmarshal(entries[name], &cfg); err != nil {
			return nil, fmt.Errorf("无法读取 MCP %s：%w", name, err)
		}
		s := Server{Name: name, Args: cfg.Args, Dir: cfg.Cwd, Env: cfg.Env, Headers: cfg.Headers}
		if cfg.Command != nil {
			s.Transport = "stdio"
			if err := json.Unmarshal(cfg.Command, &s.Command); err != nil {
				var cmd []string
				if json.Unmarshal(cfg.Command, &cmd) != nil || len(cmd) == 0 {
					return nil, fmt.Errorf("MCP %s 的 command 需要命令或命令数组", name)
				}
				s.Command, s.Args = cmd[0], cmd[1:]
			}
			if s.Env == nil {
				s.Env = cfg.Environment
			}
			// Codex 的 env_vars 只记录名称，换用其他代理时仍由看板在执行时取值。
			for _, raw := range cfg.EnvVars {
				var v struct{ Name, Source string }
				if json.Unmarshal(raw, &v.Name) != nil {
					if err := json.Unmarshal(raw, &v); err != nil || v.Name == "" {
						return nil, fmt.Errorf("MCP %s 的 env_vars 需要变量名或带 name 的对象", name)
					}
				}
				if v.Source == "remote" {
					continue
				}
				if s.Env == nil {
					s.Env = make(map[string]string)
				}
				if _, ok := s.Env[v.Name]; !ok {
					s.Env[v.Name] = "${" + v.Name + "}"
				}
			}
		} else {
			s.Transport, s.URL = "http", cmp.Or(cfg.HTTPURL, cfg.URL)
			if cfg.Type == "sse" || (cfg.Type == "" && cfg.HTTPURL == "" && strings.Contains(strings.ToLower(source), "gemini")) {
				s.Transport = "sse"
			}
			if s.Headers == nil {
				s.Headers = make(map[string]string)
			}
			maps.Copy(s.Headers, cfg.HTTPHeaders)
			for key, env := range cfg.EnvHeaders {
				s.Headers[key] = "${" + env + "}"
			}
			if cfg.Bearer != "" {
				s.Headers["Authorization"] = "Bearer ${" + cfg.Bearer + "}"
			}
		}
		if strings.TrimSpace(name) == "" || s.Command == "" && s.URL == "" {
			return nil, fmt.Errorf("MCP %q 缺少服务名、命令或地址", name)
		}
		result = append(result, Extension{
			Summary: Summary{ID: "mcp:" + name, Kind: "mcp", Name: name, Transport: s.Transport, Description: map[string]string{
				"http": "Streamable HTTP", "sse": "SSE", "stdio": "标准输入输出",
			}[s.Transport], Source: source},
			Server: s,
		})
	}
	return result, nil
}

// Discover 仅读取常用配置和技能目录。浏览器上传的文件不会被当作服务器路径。
func Discover(root string) ([]Extension, []string) {
	var items []Extension
	var problems []string
	for _, name := range []string{
		".codex/config.toml", ".claude.json", ".mcp.json", ".cursor/mcp.json",
		".gemini/settings.json", ".config/opencode/opencode.json", ".config/opencode/opencode.jsonc",
		"config.toml", "mcp.json", "opencode.json", "opencode.jsonc", "claude_desktop_config.json",
		".config/Claude/claude_desktop_config.json", "Library/Application Support/Claude/claude_desktop_config.json",
		"AppData/Roaming/Claude/claude_desktop_config.json", ".vscode/mcp.json",
	} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		entries, err := ParseFile(ImportFile{Name: name, Content: string(data)})
		if err != nil {
			problems = append(problems, name+"："+err.Error())
		}
		items = append(items, entries...)
	}
	for _, dir := range []string{
		".agents/skills", ".codex/skills", ".claude/skills", ".gemini/skills", ".cursor/skills",
		".config/opencode/skills", ".opencode/skills", "skills",
	} {
		base := filepath.Join(root, dir)
		entries, err := os.ReadDir(base)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, err.Error())
		}
		for _, entry := range entries {
			name := filepath.Join(dir, entry.Name(), "SKILL.md")
			path := filepath.Join(root, name)
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			skills, err := ParseFile(ImportFile{Name: name, Content: string(data)})
			if err != nil {
				problems = append(problems, name+"："+err.Error())
				continue
			}
			skills[0].Dir = filepath.Dir(path)
			items = append(items, skills[0])
		}
	}
	return items, problems
}
