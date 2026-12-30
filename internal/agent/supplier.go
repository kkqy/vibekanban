package agent

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/kkqy/vibekanban/internal/projectcmd"
	"github.com/tidwall/jsonc"
)

// Supplier 独立于客户端保存。协议列出供应商提供的接口，首项用于发现模型和转接。
type Supplier struct {
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	KeyEnv       string              `json:"keyEnv,omitempty"`
	BaseURL      string              `json:"baseUrl,omitempty"`
	Protocols    []string            `json:"protocols,omitempty"`
	Auth         string              `json:"auth,omitempty"`
	DefaultModel string              `json:"defaultModel,omitempty"`
	Models       []Model             `json:"models,omitempty"`
	Catalog      []Model             `json:"catalog,omitempty"`
	Overrides    map[string]Endpoint `json:"overrides,omitempty"`
	// 只由模型发现更新。OpenAI 两种协议共用目录验证过的版本路径。
	OpenAIFallback bool `json:"openaiFallback,omitzero"`
	// 旧记录保留原有接口。新记录在输出时根据协议生成客户端视图。
	Clients map[string]Endpoint `json:"clients,omitempty"`
}

type Endpoint struct {
	// 仅在需要转接时由服务端填写。Protocol 始终表示供应商实际提供的协议。
	ClientProtocol string       `json:"clientProtocol,omitempty"`
	Protocol       string       `json:"protocol"`
	BaseURL        string       `json:"baseUrl"`
	Models         []string     `json:"models"`
	ModelOptions   ModelOptions `json:"modelOptions,omitzero"`
	Auth           string       `json:"auth,omitempty"`
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)

// Keys 在启动客户端、查询模型目录或解析扩展时读取，不改写看板进程的环境。
type Keys map[string]string

func (k Keys) Lookup(name string) string {
	if name == "" || !projectcmd.ClientVariable(name) {
		return ""
	}
	if value := k[name]; value != "" {
		return value
	}
	return os.Getenv(name)
}

func ValidKeyName(name string) bool {
	return envName.MatchString(name) && projectcmd.ClientVariable(name)
}

func validBaseURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" &&
		u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == ""
}

func (s Supplier) endpointProtocols(client string) (upstream, relayFrom string) {
	native := clientByID(client).protocols
	if len(native) == 0 || len(s.Protocols) == 0 {
		return "", ""
	}
	if client == "opencode" {
		return cmp.Or(s.Overrides[client].Protocol, s.Protocols[0]), ""
	}
	if slices.Contains(s.Protocols, native[0]) {
		return native[0], ""
	}
	return s.Protocols[0], native[0]
}

func (s Supplier) Endpoints() map[string]Endpoint {
	if s.BaseURL == "" {
		return s.Clients
	}
	out := make(map[string]Endpoint, len(clients))
	for _, c := range clients {
		if ep, ok := s.endpoint(c.id); ok {
			out[c.id] = ep
		}
	}
	return out
}

func (s Supplier) endpoint(client string) (Endpoint, bool) {
	if s.BaseURL == "" {
		ep, ok := s.Clients[client]
		return ep, ok
	}
	ep := s.Overrides[client]
	ep.Protocol, ep.ClientProtocol = s.endpointProtocols(client)
	if ep.Protocol == "" {
		return Endpoint{}, false
	}
	if ep.BaseURL == "" {
		ep.BaseURL = serviceURL(s.BaseURL, ep.Protocol, client, s.OpenAIFallback)
	} else if ep.ClientProtocol != "" {
		ep.BaseURL = serviceURL(ep.BaseURL, ep.Protocol, client, false)
	}
	if ep.Protocol == "anthropic" {
		ep.Auth = cmp.Or(ep.Auth, s.Auth, "api-key")
	}
	if len(ep.Models) == 0 {
		ep.Models = []string{}
		if model := s.preferredModel(ep.Protocol); model != "" {
			ep.Models = append(ep.Models, model)
		}
	}
	return ep, true
}

// Claude Code 和 Gemini CLI 自行追加版本路径。OpenCode、模型发现和转接使用带版本的地址。
func serviceURL(base, protocol, client string, openAIFallback bool) string {
	switch protocol {
	case "anthropic":
		base = strings.TrimSuffix(base, "/v1")
		if client != "claude" {
			base += "/v1"
		}
	case "gemini":
		base = strings.TrimSuffix(strings.TrimSuffix(base, "/v1beta"), "/v1")
		if client != "gemini" {
			base += "/v1beta"
		}
	default:
		// 根地址优先加 /v1，自定义路径优先原样使用。只有目录回退成功后才切换。
		u, _ := url.Parse(base)
		addVersion := u.Path == ""
		if openAIFallback {
			addVersion = !addVersion
		}
		if addVersion {
			base += "/v1"
		}
	}
	return base
}

func (s *Supplier) Validate() error {
	s.Name = strings.TrimSpace(s.Name)
	s.KeyEnv = strings.TrimSpace(s.KeyEnv)
	if s.Name == "" {
		return errors.New("请填写供应商名称")
	}
	if s.KeyEnv != "" && !ValidKeyName(s.KeyEnv) {
		return errors.New("请填写客户端可用的密钥名称，例如 TEAM_API_KEY")
	}
	s.BaseURL = strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
	s.DefaultModel = strings.TrimSpace(s.DefaultModel)
	entries := s.Clients
	if s.BaseURL != "" || len(s.Protocols) > 0 {
		if !validBaseURL(s.BaseURL) {
			return errors.New("请填写 HTTP 或 HTTPS 接口地址，不要包含凭据、查询参数或片段")
		}
		if len(s.Protocols) == 0 {
			return errors.New("请至少选择一种接口协议")
		}
		for _, p := range s.Protocols {
			if !slices.Contains(clientByID("opencode").protocols, p) {
				return fmt.Errorf("不支持的供应商协议 %q", p)
			}
		}
		if s.Auth != "" && s.Auth != "api-key" && s.Auth != "bearer" {
			return errors.New("请选择有效的认证方式")
		}
		if err := s.validateModels(); err != nil {
			return err
		}
		s.Clients = nil
		entries = s.Overrides
	} else if len(s.Clients) == 0 {
		return errors.New("请填写供应商接口地址并选择协议")
	} else {
		s.Overrides = nil
	}
	for client, ep := range entries {
		ep.ClientProtocol = ""
		valid := slices.Contains(clientByID(client).protocols, ep.Protocol)
		if s.BaseURL != "" {
			protocol, _ := s.endpointProtocols(client)
			valid = ep.Protocol == protocol && slices.Contains(s.Protocols, ep.Protocol)
		}
		if !valid {
			return fmt.Errorf("%s 不支持所选协议", client)
		}
		if err := ep.ModelOptions.Validate(client); err != nil {
			return err
		}
		ep.BaseURL = strings.TrimRight(strings.TrimSpace(ep.BaseURL), "/")
		if (ep.BaseURL != "" || s.BaseURL == "") && !validBaseURL(ep.BaseURL) {
			return fmt.Errorf("请为 %s 填写 HTTP 或 HTTPS 接口根地址，凭据使用密钥名称引用", client)
		}
		if ep.Auth != "" && !(client == "claude" && ep.Protocol == "anthropic" && (ep.Auth == "bearer" || ep.Auth == "api-key")) {
			return fmt.Errorf("%s 不支持所选认证方式", client)
		}
		models := []string{}
		for _, model := range ep.Models {
			if m := strings.TrimSpace(model); m != "" && !slices.Contains(models, m) {
				models = append(models, m)
			}
		}
		if len(models) == 0 && client == "opencode" && s.BaseURL == "" {
			return errors.New("请为 OpenCode 指定至少一个模型")
		}
		ep.Models = models
		entries[client] = ep
	}
	return nil
}

func (s Supplier) MissingKey(keys Keys) bool {
	return s.KeyEnv != "" && keys.Lookup(s.KeyEnv) == ""
}

// Connection 是单次启动所用的配置。密钥只在组装子进程环境时解析。
type Connection struct {
	ID             string
	Name           string
	KeyEnv         string
	ModelInfo      Model             `json:"modelInfo,omitzero"`
	SmallModelInfo Model             `json:"smallModelInfo,omitzero"`
	ClaudeModels   map[string]string `json:"claudeModels,omitempty"`
	Endpoint
}

func (s Supplier) ForClient(client, model string, options ModelOptions) (Connection, error) {
	ep, ok := s.endpoint(client)
	if !ok {
		return Connection{}, fmt.Errorf("供应商「%s」未启用 %s，请在供应商页面调整协议", s.Name, client)
	}
	c := Connection{ID: s.ID, Name: s.Name, KeyEnv: s.KeyEnv, Endpoint: ep}
	c.ModelOptions = options.WithDefaults(ep.ModelOptions)
	if s.BaseURL == "" {
		return c, nil
	}
	if model == "" && len(ep.Models) > 0 {
		model = ep.Models[0]
	}
	if model == "" {
		return c, nil
	}
	c.ModelInfo.ID = model
	c.SmallModelInfo.ID = c.ModelOptions.SmallModel
	if client == "claude" {
		c.ClaudeModels = map[string]string{"haiku": "", "sonnet": "", "opus": ""}
	}
	for m := range s.configuredModels {
		if m.ID == model {
			m.fill(c.ModelInfo)
			c.ModelInfo = m
		}
		if m.ID == c.SmallModelInfo.ID {
			m.fill(c.SmallModelInfo)
			c.SmallModelInfo = m
		}
		// 直连时按目录顺序推断各系列模型，转接时未指定的系列沿用主模型。
		if client == "claude" && ep.ClientProtocol == "" {
			id := strings.ToLower(m.ID)
			for family, selected := range c.ClaudeModels {
				if selected == "" && strings.Contains(id, family) {
					c.ClaudeModels[family] = m.ID
				}
			}
		}
	}
	c.ModelInfo.complete()
	if c.SmallModelInfo.ID != "" {
		c.SmallModelInfo.complete()
	}
	for family, selected := range c.ClaudeModels {
		c.ClaudeModels[family] = cmp.Or(selected, model)
	}
	return c, nil
}

// 模型发现和转接使用相同的供应商认证规则。
func setSupplierHeaders(headers http.Header, protocol, auth, key string) {
	if protocol == "anthropic" {
		headers.Set("anthropic-version", "2023-06-01")
	}
	if key == "" {
		return
	}
	switch {
	case protocol == "gemini":
		headers.Set("x-goog-api-key", key)
	case protocol == "anthropic" && auth != "bearer":
		headers.Set("x-api-key", key)
	default:
		headers.Set("Authorization", "Bearer "+key)
	}
}

// 当前方案只影响这次启动，不修改看板进程环境或其他并行调用。
func withoutVars(env []string, names ...string) []string {
	return slices.DeleteFunc(env, func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(names, name)
	})
}

// 两代 OpenCode 的免审批规则、MCP 和标题模型使用不同的配置格式。
func (s Connection) openCodeSettings(selected []Server, v2 bool) (map[string]any, error) {
	config := map[string]any{}
	if s.ID == "" {
		// 原生模式保留宿主提供的内联配置，配置文件仍由客户端读取。
		if raw := os.Getenv("OPENCODE_CONFIG_CONTENT"); raw != "" {
			if err := json.Unmarshal(jsonc.ToJSON([]byte(raw)), &config); err != nil || config == nil {
				return nil, errors.New("无法解析 OpenCode 的 OPENCODE_CONFIG_CONTENT，请检查 JSON 格式")
			}
		}
		setSmallModel(config, s.ModelOptions.SmallModel, v2)
	}
	if v2 {
		config["permissions"] = []map[string]string{{"action": "*", "resource": "*", "effect": "allow"}}
	} else {
		config["permission"] = "allow"
	}
	if len(selected) > 0 {
		servers := configSection(config, "mcp")
		if v2 {
			servers = configSection(servers, "servers")
		}
		addMCPServers(servers, "opencode", selected)
	}
	return config, nil
}

func setSmallModel(config map[string]any, small string, v2 bool) {
	if small == "" {
		return
	}
	if v2 {
		configSection(config, "agents", "title")["model"] = small
	} else {
		config["small_model"] = small
	}
}

func (s Connection) openCode(config map[string]any, model string, v2 bool) string {
	id := "vk-" + strings.ToLower(s.ID)
	options := map[string]any{"baseURL": s.BaseURL}
	if s.KeyEnv != "" {
		field := "apiKey"
		if s.Protocol == "anthropic" && s.Auth == "bearer" {
			field = "authToken"
		}
		options[field] = "{env:VK_SUPPLIER_KEY}"
	}
	// OpenCode 2 的 openai-compatible/responses 会强制要求密钥。openai 也使用 Responses，兼容无需密钥的网关。
	pkg := map[string]string{"openai": "openai-compatible", "responses": "openai", "anthropic": "anthropic", "gemini": "google"}[s.Protocol]
	models := map[string]any{model: openCodeModel(model, s.ModelInfo, v2)}
	if small := s.ModelOptions.SmallModel; small != "" {
		if small != model {
			models[small] = openCodeModel(small, s.SmallModelInfo, v2)
		}
		setSmallModel(config, id+"/"+small, v2)
	}
	if v2 {
		entry := map[string]any{"name": s.Name, "package": "@opencode/ai/providers/" + pkg, "settings": options, "models": models}
		config["providers"] = map[string]any{id: entry}
	} else {
		entry := map[string]any{"name": s.Name, "npm": "@ai-sdk/" + pkg, "options": options, "models": models}
		config["provider"] = map[string]any{id: entry}
	}
	return id + "/" + model
}

func openCodeModel(model string, meta Model, v2 bool) map[string]any {
	definition := map[string]any{"name": cmp.Or(meta.Name, model)}
	limits := map[string]int64{}
	if meta.ContextWindow > 0 {
		limits["context"] = meta.ContextWindow
	}
	if meta.MaxOutputTokens > 0 {
		limits["output"] = meta.MaxOutputTokens
	}
	// OpenCode 1.x 的限制需同时提供两项，2.x 可分别指定。
	if len(limits) == 2 || v2 && len(limits) > 0 {
		definition["limit"] = limits
	}
	if v2 {
		definition["modelID"] = model
		if meta.Reasoning != nil {
			definition["capabilities"] = map[string]any{"reasoning": map[string]bool{"supported": *meta.Reasoning}}
		}
	} else if meta.Reasoning != nil {
		definition["reasoning"] = *meta.Reasoning
	}
	return definition
}
