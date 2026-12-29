package board

import (
	"testing"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestCorrectionFailureKeepsSessionAndUsage(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "补问", `{"format":1,
	"nodes":[{"id":"event","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
	{"id":"start","kind":"agent.call"},
	{"id":"ask","kind":"session.continue","inputs":{"prompt":{"default":"继续"}}}],
	"edges":[{"kind":"exec","from":["event","next"],"to":["start","in"]},
	{"kind":"exec","from":["start","fail"],"to":["ask","in"]},
	{"kind":"data","from":["start","session"],"to":["ask","session"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	first := runner.next(t)
	first.reply <- agent.Result{Text: "格式错误", SessionID: first.nativeID, Model: "实际模型",
		Usage: map[string]int64{"inputTokens": 10, "outputTokens": 2, "totalTokens": 12}}
	next := runner.next(t)
	next.reply <- agent.Result{Text: "仍然错误", SessionID: first.nativeID,
		Usage: map[string]int64{"inputTokens": 20, "outputTokens": 1, "totalTokens": 21}}
	runner.next(t).fail()
	ask := runner.next(t)
	if ask.SessionID != first.nativeID || ask.SessionDir != first.SessionDir {
		t.Fatal("修正报错后失败出口应能继续原会话", ask.Request)
	}
	ask.summary("继续完成")
	waitRun(t, b, id, "completed")
	step := must(b.RunDetail(id))["steps"].([]Step)[1]
	detail := bp.Decode[object](must(b.StepDetail(id, step.ID)))
	reported := detail["call"].(object)["reported"].(object)
	usage := reported["usage"].(object)
	if step.Error == nil || step.Error.Code != "agent_failed" || reported["calls"] != float64(3) ||
		reported["durationMs"] == nil || reported["model"] != "实际模型" ||
		usage["totalTokens"] != float64(33) || usage["inputTokens"] != float64(30) || usage["outputTokens"] != float64(3) {
		t.Fatal(detail)
	}
	clients := must(b.Monitor(p.ID, "", 0)).Usage
	if len(clients) != 1 || clients[0].Calls != 4 || clients[0].UsageCalls != 2 || clients[0].TotalTokens == nil || *clients[0].TotalTokens != 33 {
		t.Fatal(clients)
	}
}

// 后续分支可以处理受阻，但运行监控仍须保留当时的原因，不能把缺少报告显示成零消耗。
func TestMonitorSeparatesLiveCallsAndHandledFailures(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	other := must(b.SaveProject("", object{"name": "客户管理", "path": t.TempDir()}))
	m := must(b.ChangeTask(p.ID, 0, object{"title": "导出"}, false))
	a := runner.next(t)
	next := must(b.ChangeTask(other.ID, 0, object{"title": "上架"}, false))
	awaitStep(t, b, next.Events[0].RunIDs[0], "work", "ready")
	wait := must(b.Monitor("", "", 0))
	if wait.Counts["running"] != 1 || wait.Counts["queued"] != 1 || wait.Total != 2 || len(wait.Usage) != 0 {
		t.Fatal(wait)
	}
	a.respond(`{"status":"blocked","reason":"缺少测试数据","summary":"","outputs":null}`)
	waitRun(t, b, m.Events[0].RunIDs[0], "completed")
	second := runner.next(t)
	scoped := must(b.Monitor(p.ID, "blocked", 0))
	if scoped.Counts["running"] != 0 || scoped.Total != 1 || len(scoped.Steps) != 1 ||
		scoped.Steps[0].TaskTitle != "导出" || scoped.Steps[0].Reason == "" || scoped.Steps[0].NodeID != "work" ||
		len(scoped.Usage) != 1 || scoped.Usage[0].Calls != 1 || scoped.Usage[0].TotalTokens != nil {
		t.Fatal(scoped)
	}
	second.fail()
	waitRun(t, b, next.Events[0].RunIDs[0], "completed")
	failures := must(b.Monitor("", "failed", 0))
	if failures.Counts["blocked"] != 1 || failures.Total != 1 || failures.Steps[0].ProjectID != other.ID {
		t.Fatal(failures)
	}
}

func TestStoppedCorrectionKeepsUsageWithoutAdvancing(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	task := must(b.ChangeTask(p.ID, 0, object{"title": "检查订单"}, false))
	first := runner.next(t)
	first.reply <- agent.Result{Text: "需要重新回答", SessionID: first.nativeID, Usage: map[string]int64{"totalTokens": 24}}
	runner.next(t)
	id := task.Events[0].RunIDs[0]
	must(b.Stop(id))
	for {
		changed := b.Changed()
		report := must(b.Monitor(p.ID, "", 0))
		if len(report.Usage) > 0 {
			got := report.Usage[0]
			if got.Calls != 2 || got.UsageCalls != 1 || got.TotalTokens == nil || *got.TotalTokens != 24 || must(b.Task(task.Task.ID)).Status != "doing" || must(runByID(b.db, id)).Status != "stopped" {
				t.Fatal(report)
			}
			break
		}
		select {
		case <-changed:
		case <-time.After(3 * time.Second):
			t.Fatal("停止后未保留首轮用量")
		}
	}
}
