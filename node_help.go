package main

import (
	"encoding/json/v2"
	"sync"

	"github.com/kkqy/vibekanban/docs/design"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules"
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
	ModuleID string    `json:"moduleId,omitempty"`
	Icon     string    `json:"icon,omitempty"`
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	Group    string    `json:"group"`
	Category string    `json:"category"`
	Ports    []bp.Port `json:"ports"`
	nodeArticle
}

type nodeDirectory struct {
	nodes []bp.Descriptor
	help  []nodeHelpEntry
}

func nodeHelpSources() (map[string][]byte, error) {
	sources := map[string][]byte{}
	files, err := design.NodeHelp.ReadDir("node-help")
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		data, err := design.NodeHelp.ReadFile("node-help/" + file.Name())
		if err != nil {
			return nil, err
		}
		sources[file.Name()] = data
	}
	for _, m := range modules.All() {
		sources["模块 "+m.ID] = m.Help
	}
	return sources, nil
}

// 节点库和手册共享一份名称、引脚与搜索词，打开编辑器时无需下载手册正文。
var nodeCatalog = sync.OnceValues(func() (nodeDirectory, error) {
	sources, err := nodeHelpSources()
	if err != nil {
		return nodeDirectory{}, err
	}
	articles := map[string]nodeArticle{}
	for _, data := range sources {
		if err := json.Unmarshal(data, &articles); err != nil {
			return nodeDirectory{}, err
		}
	}

	library := bp.Library()
	entries := make([]nodeHelpEntry, len(library))
	for _, d := range library {
		d.Menu.Keywords = articles[d.Kind].Keywords
		entries[d.Menu.Order] = nodeHelpEntry{
			ModuleID: d.ModuleID, Icon: d.Icon, Kind: d.Kind, Name: d.Name, Group: d.Menu.Group, Category: d.Category,
			Ports: d.Ports, nodeArticle: articles[d.Kind],
		}
	}
	// 组合由画布折叠生成，没有可在节点库直接添加的预设。
	entries = append(entries, nodeHelpEntry{
		Kind: "composite", Name: "组合节点", Group: "画布组合", Category: "composite",
		Ports: []bp.Port{}, nodeArticle: articles["composite"],
	})
	return nodeDirectory{nodes: library, help: entries}, nil
})
