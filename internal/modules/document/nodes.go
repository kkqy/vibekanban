// Package document 定义项目文档、任务关联、文档事件和操作节点。
package document

import (
	_ "embed"

	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

const ID = "document"

//go:embed help.json
var help []byte

//go:embed schema.sql
var schema string

func Module() nm.Module {
	doc := nm.Field{ID: "document", Name: "目标文档", Type: "document", Required: true}
	task := nm.Field{ID: "task", Name: "目标任务", Type: "task", Required: true}
	result := nm.Field{ID: "document", Name: "文档", Type: "document"}
	list := []nm.Field{{ID: "value", Name: "值", Type: "document[]"}}
	source := nm.Field{ID: "source", Name: "来源", Type: "enum:source"}
	changes := []nm.Field{source, {ID: "before", Name: "变更前", Type: "document"}, {ID: "after", Name: "变更后", Type: "document"}}
	nodes := []nm.Node{
		{Kind: "event.operation.document", Name: "文档操作事件", Group: "事件入口", Icon: "bolt", Runtime: "operation"},
		{Kind: "event.document.created", Name: "文档创建", Group: "事件入口", Icon: "bolt", Runtime: "event",
			Outputs: []nm.Field{source, {ID: "after", Name: "新文档", Type: "document"}}},
		{Kind: "event.document.edited", Name: "文档编辑", Group: "事件入口", Icon: "bolt", Runtime: "event", Outputs: changes},
		{Kind: "event.document.moved", Name: "文档移动", Group: "事件入口", Icon: "bolt", Runtime: "event", Outputs: changes},
		{Kind: "event.document.deleted", Name: "文档删除", Group: "事件入口", Icon: "bolt", Runtime: "event", Outputs: changes},
		{Kind: "event.document.restored", Name: "文档恢复", Group: "事件入口", Icon: "bolt", Runtime: "event", Outputs: changes},
		{Kind: "document.list", Name: "获取文档列表", Icon: "list", Runtime: "read", Inputs: []nm.Field{{ID: "folderId", Name: "目录标识", Type: "text"}}, Outputs: list},
		{Kind: "document.search", Name: "搜索文档", Icon: "search", Runtime: "read", Inputs: []nm.Field{{ID: "query", Name: "搜索文本", Type: "text", Required: true}}, Outputs: list},
		{Kind: "task.documents", Name: "获取任务关联文档", Icon: "book", Runtime: "read", Inputs: []nm.Field{task}, Outputs: list},
		{Kind: "document.read", Name: "读取文档", Icon: "file", Runtime: "write", Inputs: []nm.Field{doc},
			Outputs: []nm.Field{result, {ID: "content", Name: "正文", Type: "text"}, {ID: "version", Name: "版本", Type: "int"}}},
		{Kind: "document.create", Name: "创建文档", Icon: "plus", Runtime: "write",
			Inputs:  []nm.Field{{ID: "title", Name: "标题", Type: "text", Required: true}, {ID: "content", Name: "正文", Type: "text", Rule: nm.Values{"default": ""}}, {ID: "folderId", Name: "目录标识", Type: "text", Rule: nm.Values{"default": ""}}},
			Outputs: []nm.Field{{ID: "document", Name: "新文档", Type: "document"}}},
		{Kind: "document.edit", Name: "编辑文档", Icon: "edit", Runtime: "write",
			Inputs: []nm.Field{doc, {ID: "baseVersion", Name: "原版本", Type: "int", Advanced: true}, {ID: "title", Name: "新标题", Type: "text"}, {ID: "content", Name: "新正文", Type: "text"}},
			Exits:  []nm.Exit{{ID: "next", Name: "成功"}, {ID: "conflict", Name: "版本冲突"}, {ID: "fail", Name: "失败"}}, Outputs: []nm.Field{result}},
		{Kind: "document.append", Name: "追加文档", Icon: "edit", Runtime: "write", Inputs: []nm.Field{doc, {ID: "content", Name: "追加内容", Type: "text", Required: true}}, Outputs: []nm.Field{result}},
		{Kind: "document.move", Name: "移动文档", Icon: "folder", Runtime: "write", Inputs: []nm.Field{doc, {ID: "folderId", Name: "目标目录标识", Type: "text", Required: true}, {ID: "beforeId", Name: "排在此文档之前", Type: "text"}}, Outputs: []nm.Field{result}},
		{Kind: "document.delete", Name: "删除文档", Icon: "trash", Runtime: "write", Inputs: []nm.Field{doc}, Outputs: []nm.Field{{ID: "document", Name: "已删除文档", Type: "document"}}},
		{Kind: "task.document.link", Name: "关联任务文档", Icon: "plus", Runtime: "write", Inputs: []nm.Field{doc, task}, Outputs: []nm.Field{result}},
		{Kind: "task.document.unlink", Name: "解除任务文档关联", Icon: "minus", Runtime: "write", Inputs: []nm.Field{doc, task}, Outputs: []nm.Field{result}},
		{Kind: "operation.emit.document", Name: "触发文档操作", Group: "触发操作", Icon: "play", Runtime: "operation"},
	}
	for i := range nodes {
		nodes[i].Editor = nodes[i].Kind
		if nodes[i].Group == "" {
			nodes[i].Group, nodes[i].Style = "文档管理", "action"
		}
	}
	return nm.Module{
		ID: ID, Name: "项目文档", Icon: "file", Description: "管理项目文档、版本和任务关联，在蓝图中读取、修改文档并响应文档事件。", Version: "1.0.0",
		Pages: []nm.Page{{Path: "documents", Name: "项目文档", Icon: "file", Scope: "project"}},
		Nodes: nodes, Help: help, Schema: schema,
		Types: []nm.TypeDef{
			{ID: "document", Name: "文档", Kind: "struct", Fields: []nm.Field{
				{ID: "id", Name: "文档标识", Type: "text"}, {ID: "projectId", Name: "项目标识", Type: "text"},
				{ID: "title", Name: "标题", Type: "text"}, {ID: "folderId", Name: "目录标识", Type: "text"},
				{ID: "version", Name: "版本", Type: "int"}, {ID: "position", Name: "位置", Type: "int"},
				{ID: "favorite", Name: "已收藏", Type: "bool"}, {ID: "createdAt", Name: "创建时间", Type: "text"},
				{ID: "updatedAt", Name: "更新时间", Type: "text"}, {ID: "deletedAt", Name: "删除时间", Type: "text"},
			}},
		},
	}
}
