package blueprint

import (
	"fmt"
	"strings"
)

func (p *portBuilder) event(c Catalog) error {
	n := p.node
	switch n.Kind {
	case "event.task", "event.document":
		p.Category = "event"
		p.exec("out", "next", "继续")
		target := strings.TrimPrefix(n.Kind, "event.")
		event := n.Str("event")
		if Events[event] == "" || !strings.HasPrefix(event, target+".") {
			return fmt.Errorf("请选择%s", p.Name)
		}
		p.Name = Events[event]
		if src := n.Str("source"); src != "" && c.Check("enum:source", src) != nil {
			return fmt.Errorf("请检查事件来源")
		}
		if target == "task" {
			for _, field := range []string{"status", "beforeStatus"} {
				if filter := n.Str(field); filter != "" && c.Check("enum:status", filter) != nil {
					return fmt.Errorf("请检查任务事件过滤条件")
				}
			}
		}
		p.output("source", "来源", "enum:source")
		p.output("before", "变更前", target)
		p.output("after", "变更后", target)
	case "event.operation", "operation.emit":
		emit := n.Kind == "operation.emit"
		if emit {
			p.standardAction()
		} else {
			p.Category = "event"
			p.exec("out", "next", "继续")
		}
		op, ok := c.Operation(n.Str("operationId"))
		if !ok {
			return fmt.Errorf("请选择当前项目的操作")
		}
		p.Name = op.Name
		if emit {
			p.Name = "触发「" + op.Name + "」"
			p.output("eventId", "事件标识", "text")
		}
		if op.Target == "task" || op.Target == "document" {
			target, _ := c.Type(op.Target)
			if emit {
				p.input(op.Target, "目标"+target.Name, op.Target)
			} else {
				p.output(op.Target, "目标"+target.Name, op.Target)
			}
		}
		for _, f := range op.Params {
			if emit {
				p.param(f)
			} else {
				p.output(f.ID, f.Name, f.Type)
			}
		}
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
		p.input("id", "任务编号", "int")
		p.value("task")
	case "task.create", "task.edit", "task.archive", "task.restore", "task.delete":
		p.standardAction()
		if n.Kind != "task.create" {
			p.input("task", "目标任务", "task")
		}
		if n.Kind == "task.create" || n.Kind == "task.edit" {
			p.input("title", "标题", "text")
			if n.Kind == "task.create" {
				p.inputDefault("content", "内容", "text", "")
				p.inputDefault("status", "状态", "enum:status", "todo")
			} else {
				p.input("content", "内容", "text")
				p.input("status", "状态", "enum:status")
			}
		}
		p.output("task", "任务", "task")
	case "task.session.get", "task.session.set", "task.session.remove":
		if n.Kind != "task.session.get" {
			p.standardAction()
		}
		p.input("task", "目标任务", "task")
		p.input("name", "会话名称", "text")
		switch n.Kind {
		case "task.session.get":
			p.output("value", "会话", "session")
		case "task.session.set":
			p.input("session", "会话", "session")
			p.output("session", "会话", "session")
		}
	case "task.history", "task.results":
		p.input("task", "目标任务", "task")
		if n.Kind == "task.history" {
			p.value("struct:taskRun[]")
		} else {
			p.value("struct:taskResult[]")
		}
	case "task.note":
		p.standardAction()
		p.input("task", "目标任务", "task")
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
		p.input("query", "搜索文本", "text")
		p.value("document[]")
	case "task.documents":
		p.input("task", "目标任务", "task")
		p.value("document[]")
	default:
		p.standardAction()
		if n.Kind != "document.create" {
			p.input("document", "目标文档", "document")
		}
		p.output("document", "文档", "document")
		switch n.Kind {
		case "document.read":
			p.output("content", "正文", "text")
			p.output("version", "版本", "int")
		case "document.create":
			p.input("title", "标题", "text")
			p.inputDefault("content", "正文", "text", "")
			p.inputDefault("folderId", "目录标识", "text", "")
		case "document.edit":
			p.input("baseVersion", "原版本", "int")
			p.input("title", "新标题", "text")
			p.input("content", "新正文", "text")
			p.exec("out", "conflict", "版本冲突")
		case "document.append":
			p.input("content", "追加内容", "text")
		case "document.move":
			p.input("folderId", "目标目录标识", "text")
			p.input("beforeId", "排在此文档之前", "text")
		case "task.document.link", "task.document.unlink":
			p.input("task", "目标任务", "task")
		}
	}
}

func (p *portBuilder) project() {
	n := p.node
	switch n.Kind {
	case "project.name", "project.path", "project.description":
		p.value("text")
	case "run.info":
		p.value("struct:runInfo")
	case "file.list", "file.search":
		p.inputDefault("directory", "目录", "text", ".")
		p.inputDefault("pattern", "文件名模式", "text", "*")
		p.inputDefault("recursive", "包含子目录", "bool", true)
		if n.Kind == "file.search" {
			p.input("query", "搜索文本", "text")
			p.inputDefault("caseSensitive", "区分大小写", "bool", true)
		}
		p.value("text[]")
	case "file.exists":
		p.input("path", "相对路径", "text")
		p.value("bool")
	case "file.write", "file.append":
		p.standardAction()
		p.input("path", "相对路径", "text")
		p.input("text", "内容", "text")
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
	case "git.diff":
		p.standardAction()
		p.input("from", "起始版本", "text")
		p.input("to", "结束版本", "text")
		p.inputDefault("staged", "仅暂存区", "bool", false)
		p.input("path", "文件路径", "text")
		p.output("diff", "差异", "text")
	case "git.log":
		p.standardAction()
		p.inputDefault("count", "提交数量", "int", float64(10))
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
		p.input("path", "相对路径", "text")
		p.value("text")
	}
}
