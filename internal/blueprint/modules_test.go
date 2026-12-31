package blueprint

import (
	"maps"
	"slices"
	"testing"

	"github.com/kkqy/vibekanban/internal/modules"
)

// 让模块作者在注册时就能发现名称覆盖、数据出口约定或类型声明错误。
func TestModuleDefinitions(t *testing.T) {
	kinds := map[string]bool{}
	for _, d := range Builtins() {
		if kinds[d.ID] {
			t.Errorf("重复的类型 %s", d.ID)
		}
		kinds[d.ID] = true
	}
	var ids []string
	graph := Graph{Format: 1}
	for _, m := range modules.All() {
		if m.ID == "" || slices.Contains(ids, m.ID) {
			t.Errorf("模块标识为空或重复 %q", m.ID)
		}
		ids = append(ids, m.ID)
		for _, n := range m.Nodes {
			if owner, _ := modules.Lookup(n.Kind); owner.ID != m.ID || nodeNames[n.Kind] != "" {
				t.Errorf("节点 %s 与其他模块或核心节点重名", n.Kind)
			}
			switch n.Runtime {
			case "":
				if (n.Execute == nil) == (n.Evaluate == nil) {
					t.Errorf("%s 需要且只能提供一种执行方式", n.Kind)
				}
			case "read", "write", "call", "tool", "invoke", "operation", "event", "workspace", "handoff":
				if n.Execute != nil || n.Evaluate != nil {
					t.Errorf("%s 已交给宿主执行", n.Kind)
				}
			default:
				t.Errorf("%s 的执行方式未知 %s", n.Kind, n.Runtime)
			}
			if (n.Evaluate != nil || n.Runtime == "read") && (len(n.Outputs) != 1 || n.Outputs[0].ID != "value") {
				t.Errorf("%s 数据节点需要唯一的 value 出口", n.Kind)
			}
			config := n.ConfigValues(nil)
			maps.Copy(config, n.Preset)
			switch n.Kind {
			case "mcp.call":
				config["serverId"], config["tool"] = "demo", "search"
			case "project.command":
				config["commandId"] = "test"
			case "event.operation.document", "operation.emit.document":
				config["operationId"] = "doc"
			case "agent.profile":
				config["profileId"] = "demo"
			}
			graph.Nodes = append(graph.Nodes, Node{ID: n.Kind, Kind: n.Kind, Config: config})
		}
	}
	p, issues := Compile(graph, Catalog{Operations: []Operation{{ID: "doc", Name: "整理文档", Target: "document"}}})
	if len(issues) > 0 || !slices.Equal(p.Modules, ids) {
		t.Fatalf("注册的模块与编译结果不符 %v，%v", p.Modules, issues)
	}
}

func TestModuleConfigCompatibility(t *testing.T) {
	graph := Graph{Format: 1, Nodes: []Node{{ID: "log", Kind: "git.log"}}}
	p, issues := Compile(graph, Catalog{})
	_, log := modules.Lookup("git.log")
	if len(issues) != 0 || log.ConfigValues(p.Nodes["log"].Config)["order"] != "date" || graph.Nodes[0].Config != nil {
		t.Fatalf("旧图应沿用原顺序且不改写配置 %v", issues)
	}
	graph.Nodes[0].Config = Values{"order": "unknown"}
	if _, issues = Compile(graph, Catalog{}); len(issues) != 1 || issues[0].NodeID != "log" {
		t.Fatalf("未知排序选项应定位到提交记录节点 %v", issues)
	}
}
