// Package command 定义项目命令的配置和蓝图节点。
package command

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

const ID = "command"

//go:embed help.json
var help []byte

func Module() nm.Module {
	return nm.Module{
		ID: ID, Name: "项目命令", Icon: "terminal", Version: "1.0.0", Help: help,
		Description: "在项目设置中配置命令，在蓝图中运行测试、构建等任务并按结果分流。",
		Pages:       []nm.Page{{Path: "project-commands", Name: "项目命令", Icon: "terminal", Scope: "project-settings"}},
		Nodes: []nm.Node{{
			Kind: "project.command", Name: "执行项目命令", Group: "开发工具", Editor: "project.command", Runtime: "invoke",
			Exits: []nm.Exit{{ID: "next", Name: "通过"}, {ID: "notPassed", Name: "未通过"}, {ID: "fail", Name: "执行失败"}},
			Outputs: []nm.Field{
				{ID: "code", Name: "退出码", Type: "int"},
				{ID: "stdout", Name: "标准输出", Type: "text"},
				{ID: "stderr", Name: "错误输出", Type: "text"},
			},
			Validate: func(config nm.Values) error {
				if nm.Text(config["commandId"]) == "" {
					return errors.New("请选择项目命令")
				}
				return nil
			},
		}},
	}
}

type Spec struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Program   string   `json:"program"`
	Args      []string `json:"args"`
	Directory string   `json:"directory,omitempty"`
	Timeout   int      `json:"timeout,omitempty"`
}

func Parse(data []byte) ([]Spec, error) {
	var commands []Spec
	if err := json.Unmarshal(data, &commands); err != nil || commands == nil {
		return nil, errors.New("请检查项目命令的参数和超时时间")
	}
	ids := map[string]bool{}
	for i := range commands {
		cmd := &commands[i]
		cmd.Name = strings.TrimSpace(cmd.Name)
		cmd.Program = strings.TrimSpace(cmd.Program)
		if cmd.ID == "" {
			cmd.ID = rand.Text()
		}
		if cmd.Name == "" || cmd.Program == "" || cmd.Timeout < 0 || ids[cmd.ID] {
			return nil, fmt.Errorf("请检查第 %d 条项目命令的名称、程序、标识和超时", i+1)
		}
		ids[cmd.ID] = true
	}
	return commands, nil
}
