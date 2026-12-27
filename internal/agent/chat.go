package agent

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type message struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	Calls     []toolCall `json:"tool_calls,omitempty"`
	CallID    string     `json:"tool_call_id,omitempty"`
	Reasoning string     `json:"reasoning_content,omitempty"`
}

type function struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  any    `json:"parameters"`
}

type tool struct {
	Type     string   `json:"type"`
	Function function `json:"function"`
}

func (r Runner) chat(ctx context.Context, req Request, servers []Server) (string, error) {
	root, err := os.OpenRoot(req.Dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	var tools []tool
	for _, f := range []function{
		{Name: "list_files", Description: "列出工作区目录下的文件，根目录为 ."},
		{Name: "read_file", Description: "读取工作区的文本文件，也可以读取已选技能资源目录内的文本文件"},
		{Name: "write_file", Description: "将完整文本保存到工作区的相对路径，自动创建目录并覆盖同名文件"},
	} {
		props := map[string]any{"path": map[string]string{"type": "string"}}
		required := []string{"path"}
		if f.Name == "write_file" {
			props["content"] = map[string]string{"type": "string"}
			required = append(required, "content")
		}
		f.Parameters = map[string]any{"type": "object", "properties": props, "required": required}
		tools = append(tools, tool{Type: "function", Function: f})
	}

	type remoteTool struct {
		session *mcp.ClientSession
		name    string
	}
	remote := make(map[string]remoteTool)
	for i, server := range servers {
		req.Log("正在连接 MCP · " + server.Name)
		session, err := server.connect(ctx, req.Dir)
		if err != nil {
			return "", fmt.Errorf("连接 MCP %s 失败：%w", server.Name, err)
		}
		defer session.Close()
		for t, err := range session.Tools(ctx, nil) {
			if err != nil {
				return "", fmt.Errorf("读取 MCP %s 的工具失败：%w", server.Name, err)
			}
			alias := fmt.Sprintf("mcp_%d_%d", i, len(remote))
			remote[alias] = remoteTool{session: session, name: t.Name}
			tools = append(tools, tool{Type: "function", Function: function{
				Name: alias, Description: server.Name + " / " + t.Name + "：" + t.Description, Parameters: t.InputSchema,
			}})
		}
	}

	messages := []message{
		{Role: "system", Content: "你是看板的执行代理。请按要求完成工作，需要创建交付文件时使用文件工具。所有工作区路径均相对当前项目目录。除非指定其他格式，使用中文说明成果和验证结果。"},
	}
	for _, turn := range req.History {
		messages = append(messages, message{Role: "user", Content: turn.Prompt}, message{Role: "assistant", Content: turn.Reply})
	}
	messages = append(messages, message{Role: "user", Content: req.Prompt})
	for round := 1; ; round++ {
		req.Log(fmt.Sprintf("等待模型回复 · 第 %d 轮", round))
		answer, err := r.complete(ctx, req.Model, messages, tools, req.Report)
		if err != nil {
			return "", err
		}
		if len(answer.Calls) == 0 {
			if strings.TrimSpace(answer.Content) == "" {
				return "", errors.New("模型未返回结果，请检查模型配置")
			}
			return strings.TrimSpace(answer.Content), nil
		}
		messages = append(messages, answer)
		for _, call := range answer.Calls {
			fn := call.Function
			var result string
			var err error
			if remote, ok := remote[fn.Name]; ok {
				req.Log("调用 MCP 工具 · " + remote.name)
				var res *mcp.CallToolResult
				res, err = remote.session.CallTool(ctx, &mcp.CallToolParams{Name: remote.name, Arguments: json.RawMessage(fn.Arguments)})
				if err == nil {
					data, _ := json.Marshal(res)
					result = string(data)
					if res.IsError {
						err = fmt.Errorf("MCP 工具 %s 返回错误", remote.name)
					}
				}
			} else {
				var args struct{ Path, Content string }
				err = json.Unmarshal([]byte(fn.Arguments), &args)
				if err == nil {
					req.Log(fn.Name + " · " + args.Path)
					result, err = fileTool(root, req.Extensions, fn.Name, args.Path, args.Content)
				}
			}
			if err != nil {
				msg := "工具调用失败：" + err.Error()
				req.Log(msg)
				if result == "" {
					result = msg
				}
			}
			if req.Report != nil {
				name := fn.Name
				if remote, ok := remote[fn.Name]; ok {
					name = remote.name
				}
				req.Report.Tools = append(req.Report.Tools, map[string]any{"name": name, "success": err == nil})
			}
			messages = append(messages, message{Role: "tool", CallID: call.ID, Content: result})
		}
	}
}

func (r Runner) complete(ctx context.Context, model string, messages []message, tools []tool, report *Report) (message, error) {
	body, err := json.Marshal(map[string]any{"model": model, "messages": messages, "tools": tools})
	if err != nil {
		return message{}, err
	}
	url := strings.TrimRight(cmp.Or(r.APIBase, "https://api.openai.com/v1"), "/") + "/chat/completions"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return message{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	if r.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+r.APIKey)
	}
	resp, err := http.DefaultClient.Do(request)
	if err != nil {
		return message{}, err
	}
	defer resp.Body.Close()
	var reply struct {
		Model string
		Usage map[string]any

		Choices []struct {
			Message message
			Finish  string `json:"finish_reason"`
		}
		Error struct{ Message string }
	}
	err = json.NewDecoder(resp.Body).Decode(&reply)
	if resp.StatusCode/100 != 2 || reply.Error.Message != "" {
		return message{}, fmt.Errorf("模型接口 %s：%s", resp.Status, reply.Error.Message)
	}
	if err != nil {
		return message{}, fmt.Errorf("模型接口没有返回有效的 JSON：%w", err)
	}
	if len(reply.Choices) == 0 {
		return message{}, errors.New("接口返回空结果，请检查是否兼容 Chat Completions")
	}
	if reply.Choices[0].Finish == "length" {
		return message{}, errors.New("模型回复超过长度限制，请缩小任务范围")
	}
	if report != nil {
		report.Model = reply.Model
		for k, value := range reply.Usage {
			if n, ok := value.(float64); ok {
				if report.Usage == nil {
					report.Usage = map[string]float64{}
				}
				report.Usage[k] += n
			}
		}
	}
	return reply.Choices[0].Message, nil
}

func fileTool(root *os.Root, extensions []Extension, name, path, content string) (string, error) {
	if filepath.IsAbs(path) && name != "write_file" {
		for _, ext := range extensions {
			if ext.Dir == "" {
				continue
			}
			rel, err := filepath.Rel(ext.Dir, path)
			if err == nil && filepath.IsLocal(rel) {
				skill, err := os.OpenRoot(ext.Dir)
				if err != nil {
					return "", err
				}
				defer skill.Close()
				root, path = skill, rel
				break
			}
		}
	}
	switch name {
	case "list_files":
		dir, err := root.Open(path)
		if err != nil {
			return "", err
		}
		defer dir.Close()
		entries, err := dir.ReadDir(-1)
		var names []string
		for _, entry := range entries {
			if entry.Name() == ".git" {
				continue
			}
			name := entry.Name()
			if entry.IsDir() {
				name += "/"
			}
			names = append(names, name)
		}
		return strings.Join(names, "\n"), err
	case "read_file":
		data, err := root.ReadFile(path)
		return string(data), err
	case "write_file":
		if err := root.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return "", err
		}
		return "已保存 " + path, root.WriteFile(path, []byte(content), 0644)
	default:
		return "", fmt.Errorf("未找到工具 %s", name)
	}
}
