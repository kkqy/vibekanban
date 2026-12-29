package blueprint

import (
	"slices"
	"testing"
)

func TestLibraryPresetsOnlyApplyToNewNodes(t *testing.T) {
	nodes := Library()
	for i, n := range nodes {
		if n.Name == "" || n.Menu == nil || n.Menu.Group == "" || i > 0 && nodes[i-1].Kind >= n.Kind {
			t.Fatal("节点目录应按种类排列，每种只出现一次并附带创建信息", n)
		}
		for field, choices := range n.Config {
			if preset, ok := n.Menu.Preset[field]; ok && !hasOption(choices, Text(preset)) {
				t.Fatalf("%s 的预设 %s=%v 不在可选项中", n.Kind, field, preset)
			}
		}
	}
	index := slices.IndexFunc(nodes, func(n Descriptor) bool { return n.Kind == "ui.buttons" })
	if index < 0 {
		t.Fatal("目录中没有自定义按钮")
	}
	example := nodes[index]
	saved, err := Describe(Node{Kind: example.Kind, Config: Values{
		"buttons": []Member{{ID: "review", Name: "单独复核"}},
	}}, Graph{}, Catalog{})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Menu != nil || !slices.ContainsFunc(saved.Ports, func(p Port) bool {
		return p.ID == "button.review" && p.Name == "单独复核"
	}) || slices.ContainsFunc(saved.Ports, func(p Port) bool { return p.ID == "button.first" }) {
		t.Fatal("已保存节点应保留原有按钮和端口", saved)
	}
}

func TestMathDraftDoesNotInheritMenuOptions(t *testing.T) {
	nodes := Library()
	i := slices.IndexFunc(nodes, func(n Descriptor) bool { return n.Kind == "math" })
	if i < 0 || nodes[i].Menu.Preset["op"] != "add" || len(nodes[i].Config["op"]) == 0 {
		t.Fatal("算术节点需要提供运算选项并预选加法")
	}
	// 未填完的节点须保留左值引脚，不能因为新建时预选加法就生成右值和结果。
	d, err := Describe(Node{Kind: "math", Config: Values{"type": "int"}}, Graph{}, Catalog{})
	if err == nil || len(d.Ports) != 1 || d.Ports[0].ID != "left" || d.Config == nil || len(d.Config) != 0 {
		t.Fatal("草稿应返回部分引脚和空选项", d, err)
	}
}
