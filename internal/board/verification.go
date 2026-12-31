package board

import (
	"encoding/json/v2"
	"errors"
	"slices"

	"github.com/kkqy/vibekanban/docs/design"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules/agents"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
	"github.com/kkqy/vibekanban/internal/modules/command"
)

type VerificationTemplate struct {
	Name       string `json:"name"`
	CommandID  string `json:"commandId"`
	ReviewerID string `json:"reviewerId"`
	Workspace  bool   `json:"workspace"`
	Repairs    int    `json:"repairs"`
}

// 模板生成后就是普通蓝图，测试命令、审查代理和修复次数都可以在画布上调整。
func (b *Board) CreateVerification(pid string, v VerificationTemplate) (Blueprint, error) {
	if err := b.requireModule(command.ID); err != nil {
		return Blueprint{}, err
	}
	if err := b.requireModule(agents.ID); err != nil {
		return Blueprint{}, err
	}
	p, err := b.Project(pid)
	if err != nil {
		return Blueprint{}, err
	}
	if !slices.ContainsFunc(p.Commands, func(c ProjectCommand) bool { return c.ID == v.CommandID }) {
		return Blueprint{}, errors.New("请先在项目设置中添加一条测试命令")
	}
	if v.Repairs < 0 {
		return Blueprint{}, errors.New("修复次数不能为负数")
	}
	if v.ReviewerID != "" {
		if _, err := service.LoadProfile(b.db, v.ReviewerID); err != nil {
			return Blueprint{}, err
		}
	}
	data, err := design.Examples.ReadFile("examples/verified-development.json")
	if err != nil {
		return Blueprint{}, err
	}
	var g bp.Graph
	if err := json.Unmarshal(data, &g); err != nil {
		return Blueprint{}, err
	}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		switch n.ID {
		case "test":
			n.Config["commandId"] = v.CommandID
		case "limit":
			n.Config["value"] = float64(v.Repairs)
		case "review":
			if v.ReviewerID != "" {
				n.Inputs = map[string]object{"agent": {"default": object{"resolve": "profile", "profileId": v.ReviewerID}}}
			}
		}
	}
	if v.Workspace {
		if err := b.requireModule("git"); err != nil {
			return Blueprint{}, err
		}
		// 复用原有修复次数、测试和独立审查，只在通过时增加人工验收。
		for i := range g.Nodes {
			n := &g.Nodes[i]
			if n.At[0] >= 700 {
				n.At[0] += 390
			}
			if n.ID == "done" || n.ID == "stop" {
				n.At[0] += 810
			}
			if n.ID == "fix" || n.ID == "exhausted" {
				n.Config["args"] = append(n.Config["args"].([]any), object{"id": "manual", "name": "人工反馈", "type": "text", "rule": object{"optional": true}})
				n.Config["template"] = append(n.Config["template"].([]any), object{"text": "\n人工反馈\n"}, object{"input": "manual"})
			}
			if n.ID == "reason" {
				n.Config["count"] = float64(8)
			}
		}
		g.Nodes = append(g.Nodes, bp.Node{ID: "workspace", Kind: "git.workspace", At: [2]float64{710, 0}},
			bp.Node{ID: "testResult", Kind: "text.format", Label: "汇总测试结果", At: [2]float64{2710, -460}, Config: object{
				"args": []any{
					object{"id": "code", "name": "退出码", "type": "int", "rule": object{"optional": true}},
					object{"id": "stdout", "name": "标准输出", "type": "text", "rule": object{"optional": true}},
					object{"id": "stderr", "name": "标准错误", "type": "text", "rule": object{"optional": true}},
				},
				"template": []any{object{"text": "测试退出码 "}, object{"input": "code"}, object{"text": "\n"}, object{"input": "stdout"}, object{"text": "\n"}, object{"input": "stderr"}},
			}},
			bp.Node{ID: "manual", Kind: "git.review", At: [2]float64{3110, 0}},
			bp.Node{ID: "merge", Kind: "git.merge", At: [2]float64{3510, 0}})
		for i := range g.Edges {
			e := &g.Edges[i]
			if e.Kind == "exec" && e.To[0] == "develop" {
				e.To[0] = "workspace"
			}
			if e.Kind == "exec" && e.To[0] == "done" {
				e.To[0] = "manual"
			}
			// 修复次数耗尽是兜底提示，不能盖过工作区或合并失败的具体原因。
			if e.From[0] == "exhausted" && e.To[0] == "reason" {
				e.To[1] = "item7"
			}
		}
		edge := func(kind, a, pin, b, input string) {
			g.Edges = append(g.Edges, bp.Edge{Kind: kind, From: bp.Endpoint{a, pin}, To: bp.Endpoint{b, input}})
		}
		edge("data", "begin", "task", "workspace", "task")
		edge("exec", "workspace", "next", "develop", "in")
		edge("data", "review", "report", "manual", "report")
		for _, pin := range []string{"code", "stdout", "stderr"} {
			edge("data", "test", pin, "testResult", pin)
		}
		edge("data", "testResult", "value", "manual", "tests")
		edge("exec", "manual", "revise", "allow", "in")
		edge("data", "manual", "feedback", "fix", "manual")
		edge("data", "manual", "feedback", "exhausted", "manual")
		edge("exec", "manual", "next", "merge", "in")
		edge("data", "manual", "commit", "merge", "commit")
		edge("exec", "merge", "next", "done", "in")
		for i, id := range []string{"workspace", "manual", "merge"} {
			edge("exec", id, "fail", "rollback", "in")
			edge("data", id, "error", "reason", []string{"item4", "item5", "item6"}[i])
		}
	}
	return b.CreateBlueprint(pid, v.Name, false, g)
}
