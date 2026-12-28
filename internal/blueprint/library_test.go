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
