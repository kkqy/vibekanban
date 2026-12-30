// Package modules 汇集随程序编译的蓝图模块。注册信息只读，各实例分别管理启用状态和配置。
package modules

import (
	"github.com/kkqy/vibekanban/internal/modules/agents"
	"github.com/kkqy/vibekanban/internal/modules/command"
	"github.com/kkqy/vibekanban/internal/modules/document"
	"github.com/kkqy/vibekanban/internal/modules/filesystem"
	"github.com/kkqy/vibekanban/internal/modules/git"
	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

var builtins = []nm.Module{
	git.Module(),
	agents.Module(),
	filesystem.Module(),
	command.Module(),
	document.Module(),
}

func All() []nm.Module { return builtins }

type entry struct {
	owner *nm.Module
	node  *nm.Node
}

var byKind = func() map[string]entry {
	index := map[string]entry{}
	for i := range builtins {
		m := &builtins[i]
		for j := range m.Nodes {
			n := &m.Nodes[j]
			index[n.Kind] = entry{m, n}
		}
	}
	return index
}()

func Lookup(kind string) (*nm.Module, *nm.Node) {
	e := byKind[kind]
	return e.owner, e.node
}
