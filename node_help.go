package main

import (
	"encoding/json/v2"
	"slices"
	"sync"

	"github.com/kkqy/vibekanban/docs/design"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type nodeArticle struct {
	Summary  string   `json:"summary"`
	Usage    []string `json:"usage"`
	Example  string   `json:"example"`
	Notes    []string `json:"notes,omitempty"`
	Keywords []string `json:"keywords"`
	Related  []string `json:"related"`
}

type nodeHelpEntry struct {
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	Group    string    `json:"group"`
	Category string    `json:"category"`
	Ports    []bp.Port `json:"ports"`
	nodeArticle
}

// 手册只维护用法和示例。名称、分组、引脚及排列顺序由节点库提供。
var nodeHelp = sync.OnceValues(func() ([]nodeHelpEntry, error) {
	files, err := design.NodeHelp.ReadDir("node-help")
	if err != nil {
		return nil, err
	}
	articles := map[string]nodeArticle{}
	for _, file := range files {
		data, err := design.NodeHelp.ReadFile("node-help/" + file.Name())
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &articles); err != nil {
			return nil, err
		}
	}

	library := bp.Library()
	entries := make([]nodeHelpEntry, len(library))
	for _, d := range library {
		// 在画布外打开手册也能按运算名称搜索，无需再请求节点库。
		article := articles[d.Kind]
		for _, op := range d.Config["op"] {
			if !slices.Contains(article.Keywords, op.Label) {
				article.Keywords = append(article.Keywords, op.Label)
			}
		}
		entries[d.Menu.Order] = nodeHelpEntry{
			Kind: d.Kind, Name: d.Name, Group: d.Menu.Group, Category: d.Category,
			Ports: d.Ports, nodeArticle: article,
		}
	}
	// 组合由画布折叠生成，没有可在节点库直接添加的预设。
	return append(entries, nodeHelpEntry{
		Kind: "composite", Name: "组合节点", Group: "画布组合", Category: "composite",
		Ports: []bp.Port{}, nodeArticle: articles["composite"],
	}), nil
})
