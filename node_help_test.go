package main

import (
	"encoding/json/v2"
	"maps"
	"slices"
	"testing"

	"github.com/kkqy/vibekanban/docs/design"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestNodeHelpCoversLibrary(t *testing.T) {
	// 文档拆成多个主题文件，新增、改名或删除节点时都需要同步检查。
	files, err := design.NodeHelp.ReadDir("node-help")
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string]string{}
	for _, file := range files {
		data, err := design.NodeHelp.ReadFile("node-help/" + file.Name())
		if err != nil {
			t.Fatal(err)
		}
		var articles map[string]nodeArticle
		if err := json.Unmarshal(data, &articles, json.RejectUnknownMembers(true)); err != nil {
			t.Fatal(file.Name(), err)
		}
		for kind := range articles {
			if previous, ok := sources[kind]; ok {
				t.Errorf("%s 同时出现在 %s 和 %s", kind, previous, file.Name())
			}
			sources[kind] = file.Name()
		}
	}

	client := newAPIClient(t)
	entries := request[[]nodeHelpEntry](client, "GET", "nodes/help", nil, 200)
	library := request[[]bp.Descriptor](client, "GET", "nodes", nil, 200)
	if len(entries) != len(library)+1 || entries[len(library)].Kind != "composite" {
		t.Fatal("节点手册应包含整个节点库及组合节点")
	}
	for _, d := range library {
		e := entries[d.Menu.Order]
		if e.Kind != d.Kind || e.Group != d.Menu.Group || e.Name != d.Name || len(e.Ports) == 0 {
			t.Errorf("%s 缺少对应的节点信息或示例引脚", d.Kind)
		}
		if !slices.Equal(d.Menu.Keywords, e.Keywords) {
			t.Errorf("%s 的节点搜索词与手册不一致", d.Kind)
		}
	}
	for _, e := range entries {
		if e.Summary == "" || len(e.Usage) == 0 || e.Example == "" || len(e.Keywords) == 0 || len(e.Related) == 0 {
			t.Errorf("%s 缺少说明、用法、示例、搜索词或关联节点", e.Kind)
		}
		for _, kind := range e.Related {
			if kind == e.Kind || sources[kind] == "" {
				t.Errorf("%s 关联节点 %s 无效", e.Kind, kind)
			}
		}
	}
	for _, e := range entries {
		delete(sources, e.Kind)
	}
	if len(sources) > 0 {
		t.Errorf("手册包含已不存在的节点 %v", slices.Sorted(maps.Keys(sources)))
	}
}
