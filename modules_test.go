package main

import (
	"net/http/httptest"
	"slices"
	"strings"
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

func TestAgentModulePagesAndRoutes(t *testing.T) {
	c := newAPIClient(t)
	pages := func() []board.ModulePage { return request[[]board.ModulePage](c, "GET", "modules/pages", nil, 200) }
	toggle := func(enabled bool) board.ModuleView {
		return request[board.ModuleView](c, "PUT", "modules/agent", bp.Values{"enabled": enabled}, 200)
	}
	before := request[bp.Values](c, "POST", "profiles", bp.Values{"name": "保留配置", "value": bp.Values{"provider": "codex", "model": "", "instructions": "", "skillIds": []string{}, "mcpIds": []string{}}}, 201)
	m := toggle(false)
	if len(m.Pages) != 2 || len(m.Nodes) != 9 || slices.ContainsFunc(pages(), func(p board.ModulePage) bool { return p.ModuleID == "agent" }) {
		t.Fatal("停用后应保留模块目录、隐藏管理入口", m)
	}
	for _, p := range []string{"profiles", "suppliers", "providers/codex/install", "extensions/mock/tools"} {
		if got := request[bp.Values](c, "POST", p, bp.Values{}, 409); got["code"] != "module_disabled" {
			t.Fatal(p, got)
		}
	}
	for _, p := range []string{"import", "mcp/test"} {
		r := httptest.NewRequest("POST", "http://localhost/api/"+p, nil)
		r.RemoteAddr = "127.0.0.1:10001"
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		if w.Code != 409 {
			t.Fatalf("旧接口 %s 未检查模块开关 %d", p, w.Code)
		}
	}
	project := c.project("无代理项目")
	pr := request[board.Project](c, "GET", strings.TrimSuffix(project, "/"), nil, 200)
	if pr.DefaultProfileID != "" {
		t.Fatal("停用期间不应自动创建默认配置")
	}
	for _, h := range request[[]board.Blueprint](c, "GET", project+"blueprints", nil, 200) {
		if h.Problem == "" {
			t.Fatal("代理模板应暂停接收事件", h)
		}
	}
	toggle(true)
	if !slices.ContainsFunc(pages(), func(p board.ModulePage) bool { return p.ModuleID == "agent" && p.Path == "agents" }) {
		t.Fatal("未恢复代理中心")
	}
	profiles := request[[]bp.Values](c, "GET", "profiles", nil, 200)
	if len(profiles) != 1 || profiles[0]["id"] != before["id"] {
		t.Fatal("重新启用后应保留原配置", profiles)
	}
}
