package blueprint

import (
	"fmt"
	"strings"
)

// eventSnapshots 返回事件对象类型及前后快照的引脚名，空名称表示没有该快照。
func eventSnapshots(kind string) (target, before, after string) {
	switch kind {
	case "event.task.added":
		return "task", "", "新任务"
	case "event.task.deleted":
		return "task", "删除前任务", ""
	case "event.document.created":
		return "document", "", "新文档"
	}
	if strings.HasPrefix(kind, "event.task.") {
		return "task", "变更前", "变更后"
	}
	if strings.HasPrefix(kind, "event.document.") {
		return "document", "变更前", "变更后"
	}
	return "", "", ""
}

func (p *portBuilder) event(c Catalog) error {
	n := p.node
	if target, before, after := eventSnapshots(n.Kind); target != "" {
		p.Category = "event"
		p.exec("out", "next", "继续")
		for field, value := range n.Config {
			if !hasOption(nodeOptions[n.Kind][field], Text(value)) {
				return fmt.Errorf("请检查%s的筛选条件", p.Name)
			}
		}
		p.output("source", "来源", "enum:source")
		if before != "" {
			p.output("before", before, target)
		}
		if after != "" {
			p.output("after", after, target)
		}
		return nil
	}
	family, target, _ := strings.CutLast(n.Kind, ".")
	emit := family == "operation.emit"
	if emit {
		p.standardAction()
	} else {
		p.Category = "event"
		p.exec("out", "next", "继续")
	}
	op, ok := c.Operation(n.Str("operationId"))
	if !ok || op.Target != target {
		return fmt.Errorf("请为「%s」选择对应的操作", p.Name)
	}
	p.Name = op.Name
	if emit {
		p.Name = "触发「" + op.Name + "」"
		p.output("eventId", "事件标识", "text")
	}
	if target != "project" {
		def, _ := c.Type(target)
		if emit {
			p.input(target, "目标"+def.Name, target).Required = true
		} else {
			p.output(target, "目标"+def.Name, target)
		}
	}
	for _, f := range op.Params {
		if emit {
			pin := p.param(f)
			pin.Required = f.Required && pin.Rule["default"] == nil
		} else {
			p.output(f.ID, f.Name, f.Type)
		}
	}
	return nil
}

func (p *portBuilder) call(c Catalog) error {
	switch p.Kind {
	case "call.info":
		p.value("struct:callInfo")
	case "call.progress":
		p.standardAction()
		p.input("percent", "进度（%）", "int").Required = true
		p.input("message", "进度说明", "text")
	case "call.return":
		p.action()
		op, ok := c.Operation(p.node.Str("operationId"))
		if !ok {
			return fmt.Errorf("请选择要返回结果的操作")
		}
		p.Name = "返回「" + op.Name + "」的结果"
		for _, f := range op.Outputs {
			p.input(f.ID, f.Name, f.Type).Required = true
		}
	case "call.error":
		p.action()
		p.input("code", "错误码", "text").Required = true
		p.input("message", "错误说明", "text").Required = true
	case "artifact.publish":
		p.standardAction()
		p.input("path", "相对路径", "text").Required = true
		p.input("name", "文件名", "text")
		p.output("artifact", "产物", "artifact")
	}
	return nil
}

func (p *portBuilder) board() {
	n := p.node
	switch n.Kind {
	case "board.stats":
		p.inputDefault("includeArchived", "包含归档", "bool", false)
		p.value("struct:boardStats")
	case "board.list":
		p.inputDefault("includeArchived", "包含归档", "bool", false)
		p.value("task[]")
	case "task.get":
		p.input("id", "任务编号", "int").Required = true
		p.value("task")
	case "task.create", "task.edit", "task.status", "task.archive", "task.restore", "task.delete":
		p.standardAction()
		if n.Kind != "task.create" {
			p.input("task", "目标任务", "task").Required = true
		}
		output := "任务"
		switch n.Kind {
		case "task.create":
			output = "新任务"
			p.input("title", "标题", "text").Required = true
			p.inputDefault("content", "内容", "text", "")
			p.inputDefault("status", "初始状态", "enum:status", "todo")
		case "task.edit":
			p.input("title", "标题", "text")
			p.input("content", "内容", "text")
		case "task.status":
			p.input("status", "状态", "enum:status").Required = true
		case "task.delete":
			output = "删除前任务"
		}
		p.output("task", output, "task")
	case "task.session.get", "task.session.set", "task.session.remove":
		if n.Kind != "task.session.get" {
			p.standardAction()
		}
		p.input("task", "目标任务", "task").Required = true
		p.input("name", "会话名称", "text").Required = true
		switch n.Kind {
		case "task.session.get":
			p.output("value", "会话", "session")
		case "task.session.set":
			p.input("session", "会话", "session").Required = true
			p.output("session", "会话", "session")
		}
	case "task.history", "task.results":
		p.input("task", "目标任务", "task").Required = true
		if n.Kind == "task.history" {
			p.value("struct:taskRun[]")
		} else {
			p.value("struct:taskResult[]")
		}
	case "task.note":
		p.standardAction()
		p.input("task", "目标任务", "task").Required = true
		p.input("text", "记录内容", "text")
		p.input("files", "关联文件", "text[]")
		p.output("text", "记录内容", "text")
		p.output("files", "关联文件", "text[]")
	case "task.documents", "task.document.link", "task.document.unlink":
		p.document()
	}
}

func (p *portBuilder) document() {
	n := p.node
	switch n.Kind {
	case "document.list":
		p.input("folderId", "目录标识", "text")
		p.value("document[]")
	case "document.search":
		p.input("query", "搜索文本", "text").Required = true
		p.value("document[]")
	case "task.documents":
		p.input("task", "目标任务", "task").Required = true
		p.value("document[]")
	default:
		p.standardAction()
		if n.Kind != "document.create" {
			p.input("document", "目标文档", "document").Required = true
		}
		output := "文档"
		switch n.Kind {
		case "document.create":
			output = "新文档"
		case "document.delete":
			output = "已删除文档"
		}
		p.output("document", output, "document")
		switch n.Kind {
		case "document.read":
			p.output("content", "正文", "text")
			p.output("version", "版本", "int")
		case "document.create":
			p.input("title", "标题", "text").Required = true
			p.inputDefault("content", "正文", "text", "")
			p.inputDefault("folderId", "目录标识", "text", "")
		case "document.edit":
			p.input("baseVersion", "原版本", "int").Advanced = true
			p.input("title", "新标题", "text")
			p.input("content", "新正文", "text")
			p.exec("out", "conflict", "版本冲突")
		case "document.append":
			p.input("content", "追加内容", "text").Required = true
		case "document.move":
			p.input("folderId", "目标目录标识", "text").Required = true
			p.input("beforeId", "排在此文档之前", "text")
		case "task.document.link", "task.document.unlink":
			p.input("task", "目标任务", "task").Required = true
		}
	}
}

func (p *portBuilder) project() {
	n := p.node
	switch n.Kind {
	case "project.info":
		p.value("struct:projectInfo")
	case "run.info":
		p.value("struct:runInfo")
	case "file.list", "file.search.name", "file.search.content":
		p.inputDefault("directory", "目录", "text", ".")
		p.inputDefault("pattern", "文件名模式", "text", "*")
		p.inputDefault("recursive", "包含子目录", "bool", true)
		if n.Kind != "file.list" {
			p.input("query", "搜索文本", "text").Required = true
			p.inputDefault("caseSensitive", "区分大小写", "bool", true)
		}
		p.value("text[]")
	case "file.exists":
		p.input("path", "相对路径", "text").Required = true
		p.value("bool")
	case "file.write", "file.append":
		p.standardAction()
		p.input("path", "相对路径", "text").Required = true
		p.input("text", "内容", "text").Required = true
		p.output("path", "文件路径", "text")
		p.output("bytes", "写入字节数", "int")
	case "git.status":
		p.standardAction()
		p.output("branch", "当前分支", "text")
		p.output("clean", "无变更", "bool")
		p.output("files", "变更文件", "text[]")
		p.output("staged", "已暂存", "text[]")
		p.output("unstaged", "未暂存", "text[]")
		p.output("untracked", "未跟踪", "text[]")
	case "git.diff.working", "git.diff.staged", "git.diff.versions":
		p.standardAction()
		if n.Kind == "git.diff.versions" {
			p.input("from", "起始版本", "text").Required = true
			p.input("to", "结束版本", "text").Required = true
		} else {
			p.input("from", "基准版本", "text")
		}
		p.input("path", "文件路径", "text")
		p.output("diff", "差异", "text")
	case "git.log":
		p.standardAction()
		p.inputDefault("count", "提交数量", "int", float64(10)).Required = true
		p.input("path", "文件路径", "text")
		p.output("entries", "提交记录", "text[]")
		p.output("text", "提交摘要", "text")
	case "project.command":
		p.action()
		p.failure = "执行失败"
		p.exec("out", "next", "通过")
		p.exec("out", "notPassed", "未通过")
		p.output("code", "退出码", "int")
		p.output("stdout", "标准输出", "text")
		p.output("stderr", "错误输出", "text")
	case "file.read":
		p.input("path", "相对路径", "text").Required = true
		p.value("text")
	}
}
