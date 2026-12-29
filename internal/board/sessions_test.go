package board

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/kkqy/vibekanban/docs/design"
	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestNamedSessionsResumeAfterRestartAndShareSlots(t *testing.T) {
	b, runner := openBoard(t, 2)
	p := sampleProject(t, b)
	op := must(b.SaveOperation(p.ID, "", exampleCatalog().Operations[3], false))
	raw := string(must(design.Examples.ReadFile("examples/task-session.json")))
	var g bp.Graph
	if err := json.Unmarshal([]byte(strings.ReplaceAll(raw, `"discuss"`, encode(op.ID))), &g); err != nil {
		t.Fatal(err)
	}
	must(b.CreateBlueprint(p.ID, "需求讨论", true, g))
	first := must(b.ChangeTask(p.ID, 0, object{"title": "订单", "status": "done"}, false)).Task.ID
	second := must(b.ChangeTask(p.ID, 0, object{"title": "客户", "status": "done"}, false)).Task.ID
	ask := func(tid int64, text string) string {
		return must(b.Trigger(op.ID, TriggerInput{TaskID: tid, Args: object{"message": text}})).RunIDs[0]
	}
	profile := must(profile(b.db, p.DefaultProfileID))
	profile.Value["instructions"] = "只讨论需求"
	must(b.SaveProfile(profile.ID, profile))
	launch := agent.Launch{ID: "design", Name: "讨论", Model: "first-model"}
	must(b.SaveLaunches("claude", agent.LaunchSet{ActiveID: launch.ID, Items: []agent.Launch{launch}}))
	initial := ask(first, "如何拆解")
	start := runner.next(t)
	if start.SessionID != "" || !strings.Contains(start.Prompt, "只讨论需求") || !strings.Contains(start.Prompt, "订单") {
		t.Fatal(start.Request)
	}
	start.summary("任务拆解")
	waitRun(t, b, initial, "completed")
	links := must(b.TaskDetail(first, true))["sessions"].([]object)
	if len(links) != 1 || links[0]["name"] != "需求讨论" || links[0]["provider"] != "claude" || links[0]["updatedAt"] == "" {
		t.Fatal("任务详情应显示关联的会话", links)
	}
	ref := object{"session": object{"id": links[0]["id"]}}
	must(b.SaveLaunches("claude", agent.LaunchSet{Items: []agent.Launch{}}))
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b = must(Open(t.Context(), b.dataDir, runner))
	defer b.Close()
	resume := ask(first, "补充说明")
	one := runner.next(t)
	if one.SessionID == "" || one.SessionID == sessionID(ref) || one.SessionDir != start.SessionDir || one.Launch != launch || one.Model != launch.Model || one.Prompt != "补充说明" {
		t.Fatal("重启后丢失会话或重复附加首轮上下文", one.Request)
	}
	// 确认第二次调用已经排队，再发起另一张卡片的独立调用，无须等待第一轮回复。
	queued := ask(first, "不要执行")
	waitQueued := func(id string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			changed := b.Changed()
			b.mu.Lock()
			parked := false
			for _, a := range b.active {
				if a.runID == id && a.wait != nil {
					parked = true
				}
			}
			b.mu.Unlock()
			if parked {
				return
			}
			select {
			case <-changed:
			case <-deadline:
				t.Fatal("同一会话没有排队")
			}
		}
	}
	waitQueued(queued)
	next := ask(first, "继续推进")
	waitQueued(next)
	must(b.Stop(queued))
	other := ask(second, "独立任务")
	two := runner.next(t)
	if two.SessionID != "" || two.Model != "" || two.SessionDir == one.SessionDir || !strings.Contains(two.Prompt, "客户") || b.ActiveAgents() != 2 {
		t.Fatal("不同任务同名会话应可独立执行", two.Request)
	}
	// 缩减并发后，续接也要等其他占用名额的调用结束。
	settings := b.Settings()
	settings.Concurrency = 1
	must(b.SaveSettings(settings))
	one.respond("请确认是否继续")
	correction := runner.next(t)
	if correction.SessionID != one.SessionID || correction.SessionDir != one.SessionDir || correction.Launch != launch ||
		correction.ResponseInstructions == "" || correction.ResponseInstructions != one.ResponseInstructions || len(correction.OutputSchema) != 0 ||
		b.ActiveAgents() != 2 || len(must(b.Requests(p.ID, first, resume, false))) != 0 {
		t.Fatal("续接纠偏期间应保持会话锁和并发名额，不发起交互", correction.Request)
	}
	correction.summary("已补充")
	waitRun(t, b, resume, "completed")
	b.mu.Lock()
	for _, call := range b.active {
		if call.runID == next && call.wait == nil {
			t.Error("会话续接超出了新的并发上限")
		}
	}
	b.mu.Unlock()
	two.summary("客户")
	three := runner.next(t)
	if three.SessionID != one.SessionID || three.Prompt != "继续推进" {
		t.Fatal("原会话排队或取消失败", three.Request)
	}
	three.summary("完成")
	for _, id := range []string{resume, next, other} {
		waitRun(t, b, id, "completed")
	}
	waitRun(t, b, queued, "stopped")
	// 移除关联后，已有会话引用仍然有效，原任务再次进入示例图时则创建新会话。
	unlink, _ := operationGraph(t, b, p.ID, "结束讨论", strings.ReplaceAll(`{"format":1,"nodes":[
	 {"id":"event","kind":"event.operation","config":{"operationId":"OPERATION"}},
	 {"id":"remove","kind":"task.session.remove","inputs":{"task":{"default":{"resolve":"task","taskId":CARD}},"name":{"default":"需求讨论"}}}],
	 "edges":[{"kind":"exec","from":["event","next"],"to":["remove","in"]}]}`, "CARD", encode(first)))
	waitRun(t, b, must(b.Trigger(unlink.ID, TriggerInput{})).RunIDs[0], "completed")
	s := must(readSession(b.db, p.ID, ref))
	if s.NativeID != one.SessionID || len(must(b.TaskDetail(first, true))["sessions"].([]object)) != 0 {
		t.Fatal("移除关联不应删除会话")
	}
	restart := ask(first, "重新开始")
	fresh := runner.next(t)
	if fresh.SessionID != "" || fresh.SessionDir == one.SessionDir {
		t.Fatal("移除后仍自动复用", fresh.Request)
	}
	fresh.summary("已重新开始")
	waitRun(t, b, restart, "completed")
}

func TestSessionSurvivesOutputFailureAndVariableReset(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op, graph := operationGraph(t, b, p.ID, "补问", `{"format":1,
	 "variables":[{"id":"s","name":"待补问","type":"session","initial":null}],
	 "nodes":[
	 {"id":"event","kind":"event.operation","config":{"operationId":"OPERATION"}},
	 {"id":"start","kind":"agent.call","config":{"outputs":[{"id":"ok","name":"通过","type":"bool"}]}},
	 {"id":"save","kind":"variable.set","config":{"variableId":"s"}},
	 {"id":"load","kind":"variable.get","config":{"variableId":"s"}},
	 {"id":"list","kind":"array.make","config":{"itemType":"session","count":1}},
	 {"id":"pick","kind":"array.at","config":{"itemType":"session"}},
	 {"id":"ask","kind":"session.continue","inputs":{"prompt":{"default":"请以 JSON 回复"}}}],
	 "edges":[{"kind":"exec","from":["event","next"],"to":["start","in"]},
	 {"kind":"exec","from":["start","fail"],"to":["save","in"]},
	 {"kind":"exec","from":["save","next"],"to":["ask","in"]},
	 {"kind":"data","from":["start","session"],"to":["save","value"]},
	 {"kind":"data","from":["load","value"],"to":["list","item0"]},
	 {"kind":"data","from":["list","value"],"to":["pick","items"]},
	 {"kind":"data","from":["pick","value"],"to":["ask","session"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	start := runner.next(t)
	start.respond("已通过")
	for range 2 {
		correction := runner.next(t)
		if correction.SessionID != start.nativeID || correction.SessionDir != start.SessionDir {
			t.Fatal("纠偏必须在原会话内进行", correction.Request)
		}
		correction.respond("已通过")
	}
	ask := runner.next(t)
	ref := must(b.Variables(graph.ID))[0].Value
	if ask.SessionID != start.nativeID || ask.SessionDir != start.SessionDir || ref == nil {
		t.Fatal("具名输出校验失败后，应能从变量和数组取回原会话", ask.Request)
	}
	step := must(b.RunDetail(id))["steps"].([]Step)[1]
	detail := bp.Decode[object](must(b.StepDetail(id, step.ID)))
	reported := detail["call"].(object)["reported"].(object)
	if step.Error == nil || step.Error.Code != "output_format" || !strings.Contains(step.Error.Message, "自动修正 2 次") ||
		reported["status"] != "failed" || reported["corrections"] != float64(2) ||
		detail["outputs"].(object)["raw"] != "已通过" || len(detail["logs"].([]any)) != 2 {
		t.Fatal(detail)
	}
	if must(b.SetVariable(graph.ID, "s", nil, nil, true)).Value != nil {
		t.Fatal("恢复初始值后会话变量应为空")
	}
	ask.summary("已通过")
	waitRun(t, b, id, "completed")
	if must(readSession(b.db, p.ID, object{"session": ref})).NativeID != ask.SessionID {
		t.Fatal("重置变量不应删除原会话")
	}
}

func TestUpgradeV4KeepsLegacyTextPinsInactive(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "旧接入", `{"format":1,"nodes":[
	 {"id":"event","kind":"event.operation","config":{"operationId":"OPERATION"}},
	 {"id":"a","kind":"agent.call"},
	 {"id":"b","kind":"agent.call"},
	 {"id":"c","kind":"agent.call","inputs":{"sessionId":{"default":"旧会话"}}}],
	 "edges":[{"kind":"exec","from":["event","next"],"to":["a","in"]},
	 {"kind":"exec","from":["a","next"],"to":["b","in"]},
	 {"kind":"exec","from":["b","next"],"to":["c","in"]},
	 {"kind":"data","from":["a","sessionId"],"to":["b","sessionId"]}]}`)
	downgradeTestBoard(t, b, "DROP TABLE task_sessions; DROP TABLE sessions; PRAGMA user_version=4;")
	current := must(Open(t.Context(), b.dataDir, runner))
	defer current.Close()
	id := must(current.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	for range 2 {
		c := runner.next(t)
		if c.SessionID != "" {
			t.Fatal("旧连线不能自动续接")
		}
		c.summary("回复")
	}
	waitRun(t, current, id, "failed")
	steps := must(current.RunDetail(id))["steps"].([]Step)
	last := steps[len(steps)-1]
	if last.NodeID != "c" || last.Error == nil || !strings.Contains(last.Error.Message, "旧版文本标识") || len(runner) > 0 {
		t.Fatal("旧版显式标识不可回退到新会话", last)
	}
}
