package main

import (
	"slices"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/board"
)

func TestModuleCatalogByInstance(t *testing.T) {
	a, b := newAPIClient(t), newAPIClient(t)
	graph := a.addGraph(a.project("模块"), "历史", false, []bp.Node{{ID: "log", Kind: "git.log"}})
	git := request[board.ModuleView](a, "PUT", "modules/git", bp.Values{"enabled": false}, 200)
	if git.Enabled || git.Problem == "" || len(git.Blueprints) != 1 || git.Blueprints[0].ID != graph.ID {
		t.Fatalf("停用模块后仍应列出引用它的蓝图 %+v", git)
	}
	// 两个看板共用节点目录缓存，可用性只取各自的设置。
	for _, c := range []apiClient{a, b, a} {
		list := request[[]board.ModuleView](c, "GET", "modules", nil, 200)
		i := slices.IndexFunc(list, func(m board.ModuleView) bool { return m.ID == "git" })
		if i < 0 || list[i].Enabled != (c.board == b.board) {
			t.Fatal("模块开关未按看板隔离")
		}
		nodes := request[[]bp.Descriptor](c, "GET", "nodes", nil, 200)
		k := slices.IndexFunc(nodes, func(d bp.Descriptor) bool { return d.Kind == "git.log" })
		if k < 0 || nodes[k].ModuleID != "git" || nodes[k].Problem != list[i].Problem || len(nodes[k].ConfigFields) == 0 {
			t.Fatal("提交记录节点缺少模块信息或状态不一致")
		}
	}
	types := request[[]bp.Values](a, "GET", "types", nil, 200)
	if !slices.ContainsFunc(types, func(d bp.Values) bool {
		return d["id"] == "git.commit" && d["moduleId"] == "git" && d["moduleName"] == "Git"
	}) {
		t.Fatal("停用模块不应导致类型丢失")
	}
}
