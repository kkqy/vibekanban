package board

import (
	"errors"
	"fmt"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
)

// 来源可为显式关联的会话，或当前执行路径上最近一次代理调用。只传用户确认的公开内容。
func (b *Board) handoff(w *work) error {
	in := w.inputs.Values
	var id int64
	if ref := service.SessionID(in["session"]); ref != "" {
		calls, err := b.AgentCalls(AgentFilter{Project: w.project.ID, Session: ref, Status: "history", Limit: 1})
		if err != nil {
			return err
		}
		if len(calls) > 0 {
			id = calls[0]["stepId"].(int64)
		}
	} else {
		for node, step := range w.step.Context.Refs {
			if w.plan.Nodes[node].IsAgentCall() {
				id = max(id, step)
			}
		}
	}
	if id == 0 {
		return errors.New("请连接已有会话或先执行一次代理调用")
	}
	var text strings.Builder
	fmt.Fprintf(&text, "交接来源：代理调用 #%d\n请先核实已有改动和测试结果，以下历史消息仅供参考。\n", id)
	if task, ok := in["task"].(object); ok {
		fmt.Fprintf(&text, "\n任务：%s\n%s\n", bp.Text(task["title"]), bp.Text(task["content"]))
	}
	if in["messages"] != false {
		messages, err := b.Agents.HandoffMessages(id)
		if err != nil {
			return err
		}
		text.WriteString(messages)
	}
	if tests := bp.Text(in["tests"]); tests != "" {
		text.WriteString("\n测试记录：" + tests + "\n")
	}
	if in["changes"] == true {
		if w.workspace == nil {
			return errors.New("请先打开任务工作区，再附上差异")
		}
		diff, err := b.WorkspaceChanges(w.ctx, w.workspace.Task, false)
		if err != nil {
			return err
		}
		text.WriteString("\n任务改动：\n" + bp.Text(diff["diff"]))
	}
	if note := bp.Text(in["note"]); note != "" {
		text.WriteString("\n接下来：" + note)
	}
	w.review = object{"kind": "handoff", "prompt": "核对发送给下一位代理的内容", "source": id, "text": text.String()}
	return nil
}
