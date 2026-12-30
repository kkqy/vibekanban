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
	return b.CreateBlueprint(pid, v.Name, false, g)
}
