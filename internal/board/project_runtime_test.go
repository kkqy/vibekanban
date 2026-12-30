package board

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
)

const simpleAgentGraph = `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"call","kind":"agent.call"}],
 "edges":[{"kind":"exec","from":["e","next"],"to":["call","in"]}]}`

func TestProjectConcurrencySkipsFullProjects(t *testing.T) {
	b, runner := openBoard(t, 3)
	p := must(b.SaveProject("", object{"name": "串行", "concurrency": 1}))
	other := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "串行调用", simpleAgentGraph)
	independent, _ := operationGraph(t, b, other.ID, "独立调用", simpleAgentGraph)
	first := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	a := runner.next(t)
	second := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	awaitStep(t, b, second, "call", "ready")
	third := must(b.Trigger(independent.ID, TriggerInput{})).RunIDs[0]
	c := runner.next(t)
	if c.Dir != other.Path || b.ActiveAgents() != 2 {
		t.Fatal("串行项目占用了另一个项目的名额")
	}
	must(b.SaveProject(p.ID, object{"concurrency": 0}))
	d := runner.next(t)
	if d.Dir != p.Path || b.ActiveAgents() != 3 {
		t.Fatal("恢复继承系统并发后没有唤醒队列")
	}
	for _, call := range []invocation{a, c, d} {
		call.summary("完成")
	}
	for _, id := range []string{first, second, third} {
		waitRun(t, b, id, "completed")
	}
}

func TestBreakpointHoldsQueuedSessionAndChangingDirectoryInvalidatesIt(t *testing.T) {
	b, runner := openBoard(t, 2)
	p := sampleProject(t, b)
	card := must(b.ChangeTask(p.ID, 0, object{"title": "讨论", "status": "done"}, false)).Task
	op, _ := operationGraph(t, b, p.ID, "并行续接", strings.ReplaceAll(`{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"start","kind":"agent.call"},
 {"id":"link","kind":"task.session.set","inputs":{"task":{"default":{"resolve":"task","taskId":CARD}},"name":{"default":"讨论"}}},
 {"id":"fork","kind":"fork","config":{"outputs":["a","b","c"]}},
 {"id":"one","kind":"session.continue","inputs":{"prompt":{"default":"一"}}},
 {"id":"two","kind":"session.continue","inputs":{"prompt":{"default":"二"}}},
 {"id":"confirm","kind":"ui.confirm"},
 {"id":"pause","kind":"debug.break","config":{"type":"bool"},"inputs":{"value":{"default":false}}}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["start","in"]},
 {"kind":"exec","from":["start","next"],"to":["link","in"]},
 {"kind":"data","from":["start","session"],"to":["link","session"]},
 {"kind":"exec","from":["link","next"],"to":["fork","in"]},
 {"kind":"exec","from":["fork","a"],"to":["one","in"]},
 {"kind":"exec","from":["fork","b"],"to":["two","in"]},
 {"kind":"data","from":["start","session"],"to":["one","session"]},
 {"kind":"data","from":["start","session"],"to":["two","session"]},
 {"kind":"exec","from":["fork","c"],"to":["confirm","in"]},
 {"kind":"exec","from":["confirm","confirm"],"to":["pause","in"]}]}`, "CARD", encode(card.ID)))
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	runner.next(t).summary("开始")
	first := runner.next(t)
	waiting := "two"
	if first.Prompt == "二" {
		waiting = "one"
	}
	awaitStep(t, b, id, waiting, "evaluating")
	awaitStep(t, b, id, "confirm", "waiting")
	question := func() string { return bp.Text(must(b.Requests("", 0, id, true))[0]["id"]) }
	must(b.Answer(question(), Answer{Action: "submit", Indices: []int{0}}))
	waitRun(t, b, id, "waiting")
	newDir := t.TempDir()
	if _, err := b.SaveProject(p.ID, object{"path": newDir}); !errors.Is(err, ErrConflict) {
		t.Fatal("断点暂停时允许更换目录", err)
	}
	must(b.SaveProject(p.ID, object{"concurrency": 1}))
	other, _ := operationGraph(t, b, p.ID, "独立调用", simpleAgentGraph)
	testID := must(b.Trigger(other.ID, TriggerInput{})).RunIDs[0]
	first.summary("已回答")
	next := runner.next(t)
	if next.SessionID != "" {
		t.Fatal("断点暂停时启动了排队的续接")
	}
	next.summary("独立调用结束")
	waitRun(t, b, testID, "completed")
	must(b.Answer(question(), Answer{Action: "submit"}))
	last := runner.next(t)
	if last.SessionID != first.SessionID || last.Prompt == first.Prompt {
		t.Fatal(last.Request)
	}
	last.summary("结束")
	waitRun(t, b, id, "completed")
	key := object{"task": object{"id": card.ID}, "name": "讨论"}
	ref := must(service.TaskSession(b.db, p.ID, key))
	must(service.ReadSession(b.db, p.ID, ref))
	must(b.SaveProject(p.ID, object{"path": newDir}))
	if _, err := service.ReadSession(b.db, p.ID, ref); err == nil || !strings.Contains(err.Error(), "目录") || must(service.TaskSession(b.db, p.ID, key)) != nil {
		t.Fatal("更换目录后仍可续接旧会话", err)
	}
}

func TestProjectDirectoryAliasConflict(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	alias := filepath.Join(t.TempDir(), "别名")
	if err := os.Symlink(p.Path, alias); err != nil {
		t.Skip(err)
	}
	input := object{"path": alias}
	if must(b.PreviewProject(input)).ExistingID != p.ID {
		t.Fatal("别名没有识别出已有项目")
	}
	other := must(b.SaveProject("", object{"name": "另一项目"}))
	if _, err := b.SaveProject(other.ID, input); !errors.Is(err, ErrProjectConflict) {
		t.Fatal(err)
	}
}

func TestRetryFailedBranchRejectsTimer(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "等待延时", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"fork","kind":"fork","config":{"outputs":["a","b"]}},
 {"id":"work","kind":"agent.call"},
 {"id":"delay","kind":"delay","inputs":{"seconds":{"default":60}}}],
 "edges":[{"kind":"exec","from":["e","next"],"to":["fork","in"]},
 {"kind":"exec","from":["fork","a"],"to":["work","in"]},
 {"kind":"exec","from":["fork","b"],"to":["delay","in"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	runner.next(t).fail()
	awaitStep(t, b, id, "work", "failed")
	awaitStep(t, b, id, "delay", "waiting")
	if _, err := b.Retry(id, "branch"); !errors.Is(err, ErrConflict) {
		t.Fatal("延时期间不应允许重试失败分支", err)
	}
}

func TestProjectCommandTimeoutClosesChildOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("此用例依赖 Unix shell")
	}
	for _, script := range []string{"sleep 5 & echo started; wait", "sleep 5 & echo started"} {
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		start := time.Now()
		out, err := executeCommand(ctx, t.TempDir(), ProjectCommand{Program: "sh", Args: []string{"-c", script}})
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || out["stdout"] != "started\n" || time.Since(start) > 3*time.Second {
			t.Fatal("命令超时后子进程仍占用输出管道", script, out, err)
		}
	}
}
