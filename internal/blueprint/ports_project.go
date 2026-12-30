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
	}
	if strings.HasPrefix(kind, "event.task.") {
		return "task", "变更前", "变更后"
	}
	return "", "", ""
}

func (p *portBuilder) snapshot() error {
	p.Category = "event"
	p.exec("out", "next", "继续")
	for field, value := range p.node.Config {
		if !hasOption(nodeOptions[p.Kind][field], Text(value)) {
			return fmt.Errorf("请检查%s的筛选条件", p.Name)
		}
	}
	return nil
}

func (p *portBuilder) event(c Catalog) error {
	n := p.node
	if target, before, after := eventSnapshots(n.Kind); target != "" {
		if err := p.snapshot(); err != nil {
			return err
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
	}
}

func (p *portBuilder) project() {
	n := p.node
	switch n.Kind {
	case "project.info":
		p.value("struct:projectInfo")
	case "run.info":
		p.value("struct:runInfo")
	}
}
