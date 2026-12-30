package board

import (
	"testing"

	"github.com/kkqy/vibekanban/internal/modules/agents"
)

// 调用已经开始时停用模块，原执行里的后续节点仍应使用本轮的会话和执行记录。
func TestAgentModulePauseKeepsContinuation(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op, h := operationGraph(t, b, p.ID, "继续工作", `{"format":1,"nodes":[
    {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
    {"id":"first","kind":"agent.call"},
    {"id":"next","kind":"session.continue"}],
   "edges":[
    {"kind":"exec","from":["e","next"],"to":["first","in"]},
    {"kind":"exec","from":["first","next"],"to":["next","in"]},
    {"kind":"data","from":["first","session"],"to":["next","session"]}]}`)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	first := runner.next(t)
	must(b.SaveModule(agents.ID, false, nil))
	if v := must(b.Revision(h.ID, 1)).Blueprint; !v.Enabled || v.Problem == "" {
		t.Fatal("蓝图应暂停接收事件并保留启用状态", v)
	}
	if got := must(b.Trigger(op.ID, TriggerInput{})); len(got.RunIDs) != 0 {
		t.Fatal("停用后仍有新执行", got)
	}
	first.summary("草稿")
	next := runner.next(t)
	if next.SessionID != first.nativeID || next.SessionDir != first.SessionDir {
		t.Fatal("停用模块不应影响原会话")
	}
	next.summary("完成")
	waitRun(t, b, run, "completed")
	must(b.SaveModule(agents.ID, true, nil))
	resumed := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	if runner.next(t).SessionID != "" {
		t.Fatal("重新启用后新事件应开启独立会话")
	}
	must(b.Stop(resumed))
}
