// Package filesystem 定义蓝图中的项目文件读写和搜索节点。
package filesystem

import (
	_ "embed"

	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

const ID = "filesystem"

//go:embed help.json
var help []byte

func Module() nm.Module {
	path := nm.Field{ID: "path", Name: "相对路径", Type: "text", Required: true}
	list := []nm.Field{
		{ID: "directory", Name: "目录", Type: "text", Rule: nm.Values{"default": "."}},
		{ID: "pattern", Name: "文件名模式", Type: "text", Rule: nm.Values{"default": "*"}},
		{ID: "recursive", Name: "包含子目录", Type: "bool", Rule: nm.Values{"default": true}},
	}
	search := append(list,
		nm.Field{ID: "query", Name: "搜索文本", Type: "text", Required: true},
		nm.Field{ID: "caseSensitive", Name: "区分大小写", Type: "bool", Rule: nm.Values{"default": true}},
	)
	files := []nm.Field{{ID: "value", Name: "值", Type: "text[]"}}
	write := []nm.Field{path, {ID: "text", Name: "内容", Type: "text", Required: true}}
	written := []nm.Field{{ID: "path", Name: "文件路径", Type: "text"}, {ID: "bytes", Name: "写入字节数", Type: "int"}}
	return nm.Module{
		ID: ID, Name: "文件系统", Icon: "folder", Version: "1.0.0", Help: help,
		Description: "在蓝图中读取、搜索和写入项目文件。停用后仍可手动浏览和编辑项目文件。",
		Nodes: []nm.Node{
			{Kind: "file.read", Name: "读取文件", Icon: "file", Group: "项目和文件", Runtime: "read",
				Inputs: []nm.Field{path}, Outputs: []nm.Field{{ID: "value", Name: "值", Type: "text"}}},
			{Kind: "file.list", Name: "获取项目文件列表", Icon: "folder", Group: "项目和文件", Runtime: "read",
				Inputs: list, Outputs: files},
			{Kind: "file.exists", Name: "文件是否存在", Icon: "check", Group: "项目和文件", Runtime: "read",
				Inputs: []nm.Field{path}, Outputs: []nm.Field{{ID: "value", Name: "值", Type: "bool"}}},
			{Kind: "file.search.name", Name: "搜索文件名", Icon: "search", Group: "项目和文件", Runtime: "read",
				Inputs: search, Outputs: files},
			{Kind: "file.search.content", Name: "搜索文件内容", Icon: "search", Group: "项目和文件", Runtime: "read",
				Inputs: search, Outputs: files},
			{Kind: "file.write", Name: "写入文件", Icon: "save", Group: "开发工具", Runtime: "invoke",
				Inputs: write, Outputs: written},
			{Kind: "file.append", Name: "追加文件", Icon: "edit", Group: "开发工具", Runtime: "invoke",
				Inputs: write, Outputs: written},
		},
	}
}
