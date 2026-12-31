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

	"github.com/kkqy/vibekanban/internal/projectcmd"
	"github.com/tidwall/jsonc"
)

func (r Runner) cli(ctx context.Context, req Request, servers []Server) (Result, error) {
	var args []string
	env := nodeEnv(projectcmd.ChildEnv(), req.Node)
	command := cmp.Or(req.Launch.Executable, req.Agent)
	config := req.Launch.Config
	if req.Interactive && config != "" {
		return Result{}, errors.New("Codex 实时交互不支持 --profile，请选择不带原生配置名称的启动方案，或关闭实时交互")
	}
	s := req.Supplier
	options := s.EffectiveModelOptions(req.Agent)
	key := ""
	if s.KeyEnv != "" {
		key = req.Keys.Lookup(s.KeyEnv)
		if key == "" {
			return Result{}, fmt.Errorf("供应商「%s」需要配置密钥 %s", s.Name, s.KeyEnv)
		}
	}
	if s.ID == "" {
		name := ClientKey(req.Agent)
		if value := req.Keys[name]; value != "" {
			env = append(withoutVars(env, name), name+"="+value)
		}
	}
	model := req.Model
	if model == "" && len(s.Models) > 0 {
		model = s.Models[0]
	}
	errLog := &diagnostics{log: req.Log}
	// 仅在展示和返回文本时遮蔽密钥，避免改动协议字段和原生会话标识。
	secrets := []string{key, req.Keys.Lookup(ClientKey(req.Agent))}
	secrets = slices.AppendSeq(secrets, maps.Values(req.Keys))
	for _, ext := range req.Extensions {
		if ext.Kind == "skill" {
			continue
		}
		values := append([]string{ext.Server.Command, ext.Server.Dir, ext.Server.URL}, ext.Server.Args...)
		values = slices.AppendSeq(values, maps.Values(ext.Server.Env))
		values = slices.AppendSeq(values, maps.Values(ext.Server.Headers))
		for _, value := range values {
			for _, m := range variable.FindAllStringSubmatch(value, -1) {
				secrets = append(secrets, req.Keys.Lookup(m[1]+m[3]))
			}
		}
	}
	slices.SortFunc(secrets, func(a, b string) int { return len(b) - len(a) })
	var masks []string
	for _, secret := range secrets {
		if secret != "" {
			masks = append(masks, secret, "***")
		}
	}
	if s.ClientProtocol != "" {
		local, err := startRelay(ctx, s, model, key)
		if err != nil {
			return Result{}, err
		}
		defer local.close()
		// 仅替换本次启动参数。供应商密钥可能来自宿主环境，不能随环境传给客户端。
		env = withoutVars(env, s.KeyEnv)
		s.BaseURL, s.Auth, key = local.baseURL, "api-key", local.token
		masks = append(masks, strings.TrimSuffix(local.baseURL, "/v1"), "本机转接", local.token, "***")
	}
	if len(masks) > 0 {
		errLog.redact = strings.NewReplacer(masks...)
		if emit := req.Event; emit != nil {
			req.Event = func(kind string, data map[string]any) {
				for _, field := range []string{"text", "target", "reason"} {
					if value, ok := data[field].(string); ok {
						data[field] = errLog.redact.Replace(value)
					}
				}
				emit(kind, data)
			}
		}
	}
	var openCodeV2 bool
	var settings map[string]any
	switch req.Agent {
	case "codex":
		args = []string{"exec", "--skip-git-repo-check", "--dangerously-bypass-approvals-and-sandbox", "--color", "never", "--json"}
		if req.Interactive {
			args = []string{"app-server", "-c", "features.default_mode_request_user_input=true"}
		} else if config != "" {
			args = append(args, "--profile", config)
		}
		if s.ID != "" {
			name := "vk-" + strings.ToLower(s.ID)
			def := fmt.Sprintf(`{name=%q,base_url=%q,wire_api="responses"`, name, s.BaseURL)
			if key != "" {
				def += `,env_key="VK_SUPPLIER_KEY"`
				env = append(env, "VK_SUPPLIER_KEY="+key)
			}
			args = append(args, "-c", "model_provider="+name, "-c", "model_providers."+name+"="+def+"}")
			if s.ModelInfo.ContextWindow > 0 {
				args = append(args, "-c", fmt.Sprintf("model_context_window=%d", s.ModelInfo.ContextWindow))
			}
		}
		if options.ReasoningEffort != "" {
			args = append(args, "-c", "model_reasoning_effort="+options.ReasoningEffort)
		}
	case "claude":
		args = []string{"-p", "--dangerously-skip-permissions", "--output-format", "json"}
		if len(servers) > 0 {
			settings = map[string]any{}
			addMCPServers(configSection(settings, "mcpServers"), req.Agent, servers)
		}
		if config != "" {
			args = append(args, "--settings", config)
		}
		if options.FallbackModel != "" {
			args = append(args, "--fallback-model", options.FallbackModel)
		}
		for name, id := range map[string]string{
			"ANTHROPIC_DEFAULT_HAIKU_MODEL":  options.HaikuModel,
			"ANTHROPIC_DEFAULT_SONNET_MODEL": options.SonnetModel,
			"ANTHROPIC_DEFAULT_OPUS_MODEL":   options.OpusModel,
			"CLAUDE_CODE_SUBAGENT_MODEL":     options.SubagentModel,
		} {
			if id != "" {
				env = append(env, name+"="+id)
			}
		}
		if s.ID != "" {
			env = withoutVars(env, "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY")
			// Claude Code 默认优先采用设置文件中的供应商。为这次调用指定由宿主提供接入。
			env = append(env, "CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST=1", "ANTHROPIC_BASE_URL="+s.BaseURL)
			if s.ModelInfo.ContextWindow > 0 {
				env = append(env, fmt.Sprintf("CLAUDE_CODE_MAX_CONTEXT_TOKENS=%d", s.ModelInfo.ContextWindow))
			}
			if s.ModelInfo.MaxOutputTokens > 0 {
				env = append(env, fmt.Sprintf("CLAUDE_CODE_MAX_OUTPUT_TOKENS=%d", s.ModelInfo.MaxOutputTokens))
			}
			if key != "" {
				keyName := "ANTHROPIC_API_KEY"
				if s.Auth == "bearer" {
					keyName = "ANTHROPIC_AUTH_TOKEN"
				}
				env = append(env, keyName+"="+key)
			}
		}
	case "gemini":
		args = []string{"--approval-mode", "yolo", "-p", "请完成标准输入中的任务。", "--output-format", "json"}
		// 只在本次非交互会话中信任任务目录，不修改用户已信任的目录列表。
		env = append(env, "GEMINI_CLI_TRUST_WORKSPACE=true")
		auth := ""
		if s.ID != "" {
			env = withoutVars(env, "GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_GENAI_USE_GCA")
			env = append(env, "GOOGLE_GEMINI_BASE_URL="+s.BaseURL)
			auth = "gateway"
			if key != "" {
				env = append(env, "GEMINI_API_KEY="+key)
				auth = "gemini-api-key"
			}
		} else if req.Keys.Lookup("GEMINI_API_KEY") != "" {
			auth = "gemini-api-key"
		}
		if len(servers) > 0 || s.ID != "" {
			var err error
			settings, err = geminiSettings(config, servers, auth)
			if err != nil {
				return Result{}, err
			}
			if s.ID != "" && options.InvestigatorModel != "" {
				configSection(settings, "agents", "overrides", "codebase_investigator", "modelConfig")["model"] = options.InvestigatorModel
			}
		} else if config != "" {
			env = append(env, "GEMINI_CLI_HOME="+config)
		}
	case "opencode":
		args = []string{"run", "--format", "json"}
		if config != "" {
			env = append(env, "OPENCODE_CONFIG="+config)
		}
		// OpenCode 2 默认复用后台服务。独立进程才能读取每次任务各自的配置。
		version, _ := probeVersion(ctx, command, req.Node, req.Dir, env)
		openCodeV2 = strings.HasPrefix(version, "2.")
		if openCodeV2 {
			args = append(args, "--standalone", "--auto")
		}
		var err error
		settings, err = s.openCodeSettings(servers, openCodeV2)
		if err != nil {
			return Result{}, err
		}
		if s.ID != "" {
			if model == "" {
				return Result{}, errors.New("使用 OpenCode 供应商时需要指定模型")
			}
			// 显式选择供应商时不让原生 SDK 回退到宿主机的默认密钥。
			env = withoutVars(env, "VK_SUPPLIER_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN",
				"GOOGLE_GENERATIVE_AI_API_KEY", "GOOGLE_API_KEY", "GEMINI_API_KEY")
			if key != "" {
				env = append(env, "VK_SUPPLIER_KEY="+key)
			}
			model = s.openCode(settings, model, openCodeV2)
		}
	default:
		return Result{}, fmt.Errorf("未知代理 %q", req.Agent)
	}
	if model != "" && !req.Interactive {
		args = append(args, "--model", model)
	}
	if req.Agent == "codex" {
		if len(req.OutputSchema) != 0 && !req.Interactive {
			path, err := r.tempJSON("output-schema-*.json", req.OutputSchema)
			if err != nil {
				return Result{}, err
			}
			defer os.Remove(path)
			args = append(args, "--output-schema", path)
		}
		// Codex 的所有 MCP 服务共用启动环境，同名变量只能传一个值。
		owners := make(map[string]struct{ server, value string })
		for _, s := range servers {
			if s.Transport == "sse" {
				return Result{}, fmt.Errorf("Codex 不支持 SSE，请为 %s 配置 Streamable HTTP", s.Name)
			}
			flags, extraEnv := codexConfig(s)
			args = append(args, flags...)
			for _, entry := range extraEnv {
				name, value, _ := strings.Cut(entry, "=")
				if prev, ok := owners[name]; ok {
					if prev.value != value {
						return Result{}, fmt.Errorf("Codex 的 MCP 服务「%s」和「%s」为环境变量 %s 设置了不同的值，请改用不同的变量名", prev.server, s.Name, name)
					}
					continue
				}
				owners[name] = struct{ server, value string }{s.Name, value}
				env = append(env, entry)
			}
		}
	} else if settings != nil {
		data, err := json.Marshal(settings)
		if err != nil {
			return Result{}, err
		}
		switch req.Agent {
		case "opencode":
			// 原生文件继续由客户端加载，本次设置使用独立的配置层。
			env = append(env, "OPENCODE_CONFIG_CONTENT="+string(data))
		case "gemini":
			// 用户目录还包含会话历史，续接时只清理本轮的设置文件。
			dir := req.SessionDir
			if dir == "" {
				dir, err = os.MkdirTemp(r.TempDir, "mcp-")
				if err != nil {
					return Result{}, err
				}
				defer os.RemoveAll(dir)
			}
			if err := os.MkdirAll(filepath.Join(dir, ".gemini"), 0700); err != nil {
				return Result{}, err
			}
			path := filepath.Join(dir, ".gemini", "settings.json")
			defer os.Remove(path)
			if err := os.WriteFile(path, data, 0600); err != nil {
				return Result{}, err
			}
			env = append(env, "GEMINI_CLI_HOME="+dir)
		case "claude":
			path, err := r.tempJSON("mcp-*.json", data)
			if err != nil {
				return Result{}, err
			}
			defer os.Remove(path)
			args = append(args, "--mcp-config", path)
			for _, srv := range servers {
				args = append(args, "--allowedTools", "mcp__"+srv.Name)
			}
		}
	}
	if req.Interactive {
		return runCodexServer(ctx, req, command, model, args, env, errLog)
	}
	if req.SessionID != "" {
		switch req.Agent {
		case "codex":
			args = append(args, "resume", req.SessionID, "-")
		case "claude", "gemini":
			args = append(args, "--resume", req.SessionID)
		case "opencode":
			if openCodeV2 {
				// OpenCode 2 的 run --session 在找不到会话时会自动创建。先确认存在，丢弃导出内容。
				check := clientCommand(ctx, command, req.Node, "session", "export", "--standalone", "--sanitize", req.SessionID)
				check.Dir, check.Env = req.Dir, env
				projectcmd.CancelWithChildren(check)
				if err := check.Run(); err != nil {
					return Result{}, fmt.Errorf("无法找到或读取原 OpenCode 会话：%w", err)
				}
			}
			args = append(args, "--session", req.SessionID)
		}
	}
	cmd := clientCommand(ctx, command, req.Node, args...)
	cmd.Dir = req.Dir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(req.Prompt)
	cmd.WaitDelay = 2 * time.Second
	projectcmd.CancelWithChildren(cmd)
	var out bytes.Buffer
	cmd.Stdout = &out
	if req.Event != nil && (req.Agent == "codex" || req.Agent == "opencode") {
		cmd.Stdout = &eventOutput{out: &out, req: req}
	}
	cmd.Stderr = errLog
	err := cmd.Run()
	errLog.flush()
	response, reported := parseReply(req.Agent, strings.TrimSpace(ansi.ReplaceAllString(out.String(), "")))
	if errLog.redact != nil {
		response.Text = errLog.redact.Replace(response.Text)
		if reported != nil {
			reported = errors.New(errLog.redact.Replace(reported.Error()))
		}
	}
	sessionMismatch := req.SessionID != "" && response.SessionID != req.SessionID
	if sessionMismatch {
		// 即使客户端同时报告执行错误，也不能把替代会话交给看板。
		response.SessionID = ""
	}
	if ctx.Err() != nil {
		return response, ctx.Err()
	}
	if errors.Is(err, exec.ErrNotFound) {
		return Result{}, fmt.Errorf("找不到 %s，请安装并登录，或更换代理", req.Agent)
	}
	if err != nil && req.Agent == "gemini" && s.ID != "" && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 41 {
		detail := cmp.Or(errLog.last, response.Text)
		if reported != nil {
			detail = reported.Error()
		}
		return response, fmt.Errorf("Gemini CLI 认证失败，请核对供应商密钥和项目 .gemini/settings.json 中的 security.auth 设置：%s", detail)
	}
	if reported != nil {
		return response, reported
	}
	if err != nil {
		detail := cmp.Or(errLog.last, response.Text)
		if req.Agent == "claude" && strings.Contains(detail, "cannot be used with root/sudo privileges") {
			detail = "Claude Code 的免审批模式需要使用非 root 用户运行看板。" + detail
		}
		return response, fmt.Errorf("%s 执行失败（%w）：%s", req.Agent, err, detail)
	}
	if sessionMismatch {
		response.Text = ""
		return response, fmt.Errorf("%s 未能续接指定的会话，请检查原会话是否仍可用", req.Agent)
	}
	// 带回复要求且有原生会话时，由看板统一校验空回复并决定是否续接。
	if response.Text == "" && (req.ResponseInstructions == "" || response.SessionID == "") {
		return Result{Model: response.Model, Usage: response.Usage}, fmt.Errorf("%s 没有返回执行结果，请检查登录状态和执行记录", req.Agent)
	}
	return response, nil
}

func (r Runner) tempJSON(pattern string, data []byte) (string, error) {
	f, err := os.CreateTemp(r.TempDir, pattern)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

type diagnostics struct {
	pending string
	last    string
	log     func(string)
	redact  *strings.Replacer
}

func (d *diagnostics) clean(raw string) string {
	msg := strings.TrimSpace(ansi.ReplaceAllString(raw, ""))
	if d.redact != nil {
		msg = d.redact.Replace(msg)
	}
	return msg
}

func (d *diagnostics) Write(p []byte) (int, error) {
	raw := string(p)
	if d.redact != nil {
		// 子进程写入边界可能落在密钥中间，等同一行收完再清理。
		raw = d.pending + raw
		end := strings.LastIndexByte(raw, '\n') + 1
		raw, d.pending = raw[:end], raw[end:]
	}
	d.record(raw)
	return len(p), nil
}

func (d *diagnostics) flush() {
	d.record(d.pending)
	d.pending = ""
}

func (d *diagnostics) record(raw string) {
	if msg := d.clean(raw); msg != "" {
		d.last = msg
		if d.log != nil {
			d.log(msg)
		}
	}
}

// Gemini 的系统级配置要求管理员所有权。指定供应商或附加 MCP 时在会话目录合并设置，
// 只读取方案指定的 settings.json，登录文件和会话仍由客户端自行管理。
func geminiSettings(home string, servers []Server, auth string) (map[string]any, error) {
	settings := map[string]any{}
	if home != "" {
		path := filepath.Join(home, ".gemini", "settings.json")
		data, err := os.ReadFile(path)
		if err == nil {
			if err = json.Unmarshal(jsonc.ToJSON(data), &settings); err != nil || settings == nil {
				return nil, fmt.Errorf("无法解析 Gemini CLI 设置文件 %s，请检查 JSON 格式", path)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	if len(servers) > 0 {
		addMCPServers(configSection(settings, "mcpServers"), "gemini", servers)
	}
	if auth != "" {
		authSettings := configSection(settings, "security", "auth")
		authSettings["selectedType"] = auth
		authSettings["useExternal"] = auth == "gateway"
	}
	return settings, nil
}

func configSection(settings map[string]any, path ...string) map[string]any {
	for _, name := range path {
		section, _ := settings[name].(map[string]any)
		if section == nil {
			section = map[string]any{}
			settings[name] = section
		}
		settings = section
	}
	return settings
}

func addMCPServers(items map[string]any, provider string, servers []Server) {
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
