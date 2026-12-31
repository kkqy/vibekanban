package board

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kkqy/vibekanban/docs/design"
	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules/agents"
)

const questionGraph = `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"a","kind":"agent.call","inputs":{"allowQuestions":{"default":true},"prompt":{"default":"查询订单"}}},
 {"id":"b","kind":"session.continue","inputs":{"prompt":{"default":"复核"}}}],
 "edges":[{"kind":"exec","from":["e","next"],"to":["a","in"]},
 {"kind":"exec","from":["a","next"],"to":["b","in"]},
 {"kind":"data","from":["a","session"],"to":["b","session"]}]}`

func TestAgentQuestionRounds(t *testing.T) {
	dir := testDataDir(t, 1)
	runner := make(controlledRunner, 16)
	b := must(Open(t.Context(), dir, runner))
	defer func() { b.Close() }()
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "澄清", questionGraph)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	first := runner.next(t)
	first.Event("message", object{"text": "正在核对"})
	list := must(b.AgentCalls(AgentFilter{Status: "active"}))
	if len(list) != 1 {
		t.Fatal(list)
	}
	id := list[0]["stepId"].(int64)
	live := must(b.Agents.Events(id, 0, 1))
	if live["hasMore"] != true {
		t.Fatal(live)
	}
	page := must(b.Agents.Events(id, live["nextAfter"].(int64), 10))
	if items := page["items"].([]object); len(items) != 1 || items[0]["kind"] != "message" || page["hasMore"] != false || page["nextAfter"].(int64) <= live["nextAfter"].(int64) {
		t.Fatal(page)
	}
	if !strings.Contains(first.ResponseInstructions, "needs_input") {
		t.Fatal(first.ResponseInstructions)
	}
	first.respond("不合规的回复")
	var previous string
	for _, q := range []string{"范围", "格式"} {
		a := runner.next(t)
		a.reply <- agent.Result{SessionID: first.nativeID, Text: encode(object{"status": "needs_input", "reason": q, "summary": "已读取", "outputs": nil}), Usage: map[string]int64{"totalTokens": 10}}
		waitRun(t, b, run, "waiting")
		if q == "范围" {
			if err := b.Close(); err != nil {
				t.Fatal(err)
			}
			b = must(Open(t.Context(), dir, runner))
			other := must(b.ChangeTask(p.ID, 0, object{"title": "乙"}, false))
			runner.next(t).outputs(`{"complete":true,"report":"已完成"}`)
			waitRun(t, b, other.Events[0].RunIDs[0], "completed")
		}
		current := must(b.AgentCall(id))
		key := current["requestId"].(string)
		if key == "" || key == previous || current["status"] != "waiting" {
			t.Fatal(current)
		}
		if previous != "" {
			old := must(b.Request(previous))
			if old["prompt"] != "范围" || old["state"] != "submitted" || !strings.Contains(encode(old["answer"]), "决定范围") {
				t.Fatal(old)
			}
		}
		previous = key
		must(b.Answer(key, Answer{Action: "submit", Values: object{"text": "决定" + q}}))
	}
	last := runner.next(t)
	if last.SessionID != first.nativeID || !strings.Contains(last.Prompt, "决定格式") {
		t.Fatal(last.Prompt)
	}
	last.summary("已完成")
	next := runner.next(t)
	if next.Prompt != "复核" || next.SessionID != first.nativeID {
		t.Fatal(next.Prompt)
	}
	next.summary("通过")
	waitRun(t, b, run, "completed")
	var count, corrections, tokens int
	if err := b.db.QueryRow("SELECT json_extract(call_json,'$.reported.calls'),json_extract(call_json,'$.reported.corrections'),json_extract(call_json,'$.reported.usage.totalTokens') FROM steps WHERE id=?", id).Scan(&count, &corrections, &tokens); err != nil || count != 4 || corrections != 1 || tokens != 20 {
		t.Fatal(err, count, corrections, tokens)
	}
}

func TestAgentQuestionReservation(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op := must(b.SaveOperation(p.ID, "", exampleCatalog().Operations[3], false))
	src := string(must(design.Examples.ReadFile("examples/task-session.json")))
	src = strings.Replace(src, `"kind":"session.continue"`, `"kind":"session.continue","inputs":{"allowQuestions":{"default":true}}`, 1)
	var g bp.Graph
	if err := json.Unmarshal([]byte(strings.ReplaceAll(src, `"discuss"`, encode(op.ID))), &g); err != nil {
		t.Fatal(err)
	}
	must(b.CreateBlueprint(p.ID, "并行讨论", true, g))
	task := must(b.ChangeTask(p.ID, 0, object{"title": "订单", "status": "done"}, false)).Task.ID
	ask := func(text string) string {
		return must(b.Trigger(op.ID, TriggerInput{TaskID: task, Args: object{"message": text}})).RunIDs[0]
	}
	start := ask("建立会话")
	first := runner.next(t)
	first.summary("完成")
	waitRun(t, b, start, "completed")
	owner := ask("导出")
	runner.next(t).respond(`{"status":"needs_input","reason":"哪些订单？","summary":"","outputs":null}`)
	waitRun(t, b, owner, "waiting")
	queued := ask("复查")
	awaitStep(t, b, queued, "resume", "evaluating")

	// 同一会话必须排在原问答之后，另一张卡仍能使用唯一的名额。
	other := must(b.ChangeTask(p.ID, 0, object{"title": "独立任务"}, false))
	independent := runner.next(t)
	if independent.SessionID != "" {
		t.Fatal("同一会话抢先取得了名额")
	}
	independent.outputs(`{"complete":true,"report":"完成"}`)
	waitRun(t, b, other.Events[0].RunIDs[0], "completed")
	must(b.SaveModule(agents.ID, false, nil))
	q := must(b.Requests("", task, owner, false))[0]
	must(b.Answer(q["id"].(string), Answer{Action: "submit", Values: object{"text": "全部"}}))
	reply := runner.next(t)
	if reply.SessionID != first.nativeID || !strings.Contains(reply.Prompt, "全部") {
		t.Fatal(reply.Request)
	}
	reply.summary("导出完成")
	waitRun(t, b, owner, "completed")
	check := runner.next(t)
	if check.SessionID != first.nativeID || check.Prompt != "复查" {
		t.Fatal(check.Request)
	}
	check.summary("通过")
	waitRun(t, b, queued, "completed")
}

func TestAgentNativeRequests(t *testing.T) {
	dir := testDataDir(t, 1)
	runner := make(controlledRunner, 16)
	b := must(Open(t.Context(), dir, runner))
	defer func() { b.Close() }()
	p := sampleProject(t, b)
	g := strings.Replace(questionGraph, `"allowQuestions"`, `"agent":{"default":{"provider":"codex","model":"","instructions":"","skillIds":[],"mcpIds":[]}},"interactive"`, 1)
	op, _ := operationGraph(t, b, p.ID, "原生处理", g)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	client := runner.next(t)
	if client.Control == nil || !client.Interactive {
		t.Fatal("未打开交互通道")
	}
	client.Event("live", object{"available": true})
	client.Event("approval", object{"text": "是否运行测试？", "method": "item/commandExecution/requestApproval", "nativeRequest": "43"})
	q := must(b.Requests("", 0, run, false))[0]
	if q["kind"] != "agent_native" || b.ActiveAgents() != 1 {
		t.Fatal(q)
	}
	done := make(chan error, 1)
	go func() {
		_, err := b.Answer(q["id"].(string), Answer{Action: "submit", Values: object{"decision": "decline"}})
		done <- err
	}()
	select {
	case input := <-client.Control:
		if input.RequestID != "43" || input.Values["decision"] != "decline" {
			t.Fatal(input)
		}
		client.Event("decision", object{"nativeRequest": "43", "text": input.Text})
		input.Done <- nil
	case <-time.After(3 * time.Second):
		t.Fatal("决定没有发送到当前进程")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	client.Event("approval", object{"text": "需要信息", "method": "item/tool/requestUserInput", "nativeRequest": "44", "fields": []object{{"id": "range", "label": "范围"}}})
	if old := must(b.Request(q["id"].(string))); old["state"] != "submitted" || !strings.Contains(encode(old["answer"]), "拒绝") {
		t.Fatal(old)
	}
	pending := must(b.Requests("", 0, run, false))[0]
	if _, err := b.Answer(pending["id"].(string), Answer{Action: "submit"}); err == nil {
		t.Fatal("空答案被提交")
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b = must(Open(t.Context(), dir, runner))
	if request := must(b.Request(pending["id"].(string))); request["state"] != "stopped" {
		t.Fatal(request)
	}
	if detail := must(b.AgentCall(q["stepId"].(int64))); detail["status"] != "interrupted" || detail["requestId"] != "" {
		t.Fatal(detail)
	}
}

func TestAgentQuestionQueuedRestart(t *testing.T) {
	dir := testDataDir(t, 1)
	runner := make(controlledRunner, 16)
	b := must(Open(t.Context(), dir, runner))
	defer func() { b.Close() }()
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "等待名额", questionGraph)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	initial := runner.next(t)
	initial.respond(`{"status":"needs_input","reason":"范围","summary":"","outputs":null}`)
	waitRun(t, b, run, "waiting")
	key := must(b.Requests(p.ID, 0, run, false))[0]["id"].(string)
	// 让另一个进程占用唯一名额，只有已经提交但尚未启动的答复允许恢复。
	other := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	runner.next(t)
	must(b.Answer(key, Answer{Action: "submit", Values: object{"text": "仅本页"}}))
	awaitStep(t, b, run, "a", "ready")
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b = must(Open(t.Context(), dir, runner))
	resumed := runner.next(t)
	if resumed.SessionID != initial.nativeID || !strings.Contains(resumed.Prompt, "仅本页") {
		t.Fatal(resumed.Request)
	}
	awaitStep(t, b, other, "a", "interrupted")
	resumed.summary("完成")
	runner.next(t).summary("通过")
	waitRun(t, b, run, "completed")
	list := must(b.AgentCalls(AgentFilter{Status: "history"}))
	if len(list) != 3 {
		t.Fatal(list)
	}
}

func TestAgentCallStopBranches(t *testing.T) {
	b, r := openBoard(t, 2)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "并行处理", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"split","kind":"fork","config":{"outputs":["left","right"]}},
 {"id":"a","kind":"agent.call","inputs":{"allowQuestions":{"default":true},"prompt":{"default":"甲"}}},
 {"id":"b","kind":"agent.call","inputs":{"prompt":{"default":"乙"}}},
 {"id":"after","kind":"agent.call","inputs":{"prompt":{"default":"处理失败"}}}],
 "edges":[{"kind":"exec","from":["e","next"],"to":["split","in"]},
 {"kind":"exec","from":["split","left"],"to":["a","in"]},
 {"kind":"exec","from":["split","right"],"to":["b","in"]},
 {"kind":"exec","from":["a","fail"],"to":["after","in"]}]}`)
	for _, stopAll := range []bool{false, true} {
		id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
		a, other := r.next(t), r.next(t)
		if other.Prompt == "甲" {
			a, other = other, a
		}
		a.respond(`{"status":"needs_input","reason":"范围","summary":"","outputs":null}`)
		awaitStep(t, b, id, "a", "waiting")
		q := must(b.Requests(p.ID, 0, id, false))[0]
		if stopAll {
			must(b.Stop(id))
			waitRun(t, b, id, "stopped")
			if steps := must(b.RunDetail(id))["steps"].([]Step); len(steps) != 4 {
				t.Fatal(steps)
			}
		} else {
			if err := b.EndAgent(q["stepId"].(int64)); err != nil {
				t.Fatal(err)
			}
			recover := r.next(t)
			if recover.Prompt != "处理失败" {
				t.Fatal(recover.Prompt)
			}
			other.summary("独立完成")
			recover.summary("已处理")
			waitRun(t, b, id, "completed")
		}
		if len(must(b.Requests("", 0, id, false))) > 0 {
			t.Fatal("已结束的执行仍有待处理请求")
		}
	}
}

func TestAgentQuestionNoSession(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "没有会话", questionGraph)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	runner.next(t).reply <- agent.Result{Text: `{"status":"needs_input","reason":"范围","summary":"","outputs":null}`}
	waitRun(t, b, id, "failed")
	calls := must(b.AgentCalls(AgentFilter{Status: "history"}))
	if len(calls) != 1 || calls[0]["session"] != "" || !strings.Contains(calls[0]["reason"].(string), "未提供可续接") || len(must(b.Requests("", 0, id, false))) != 0 {
		t.Fatal(calls)
	}
}

func TestAgentCallEnd(t *testing.T) {
	b, runner := openBoard(t, 2)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "结束", questionGraph)
	for _, waiting := range []bool{false, true} {
		run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
		a := runner.next(t)
		if waiting {
			a.respond(`{"status":"needs_input","reason":"范围","summary":"","outputs":null}`)
			waitRun(t, b, run, "waiting")
		}
		id := must(b.AgentCalls(AgentFilter{Status: "active"}))[0]["stepId"].(int64)
		if err := b.EndAgent(id); err != nil {
			t.Fatal(err)
		}
		waitRun(t, b, run, "failed")
		if s := must(step(b.db, id)); s.Error.Code != "agent_ended" {
			t.Fatal(s)
		}
	}
}

type limitedRunner struct{ controlledRunner }

func (r limitedRunner) Run(ctx context.Context, req agent.Request) (agent.Result, error) {
	result, err := r.controlledRunner.Run(ctx, req)
	if result.Limit != "" {
		return result, errors.New("供应商返回限制")
	}
	return result, err
}

func TestAgentLimitResume(t *testing.T) {
	dir := testDataDir(t, 1)
	runner := limitedRunner{make(controlledRunner, 16)}
	b := must(Open(t.Context(), dir, runner))
	defer func() { b.Close() }()
	p := sampleProject(t, b)
	g := strings.Replace(questionGraph, "allowQuestions\":{\"default\":true", "onLimit\":{\"default\":\"wait\"", 1)
	op, _ := operationGraph(t, b, p.ID, "等待恢复", g)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	a := runner.next(t)
	a.reply <- agent.Result{Limit: "quota", SessionID: a.nativeID, ResetsAt: time.Now().Unix() + 2}
	awaitStep(t, b, run, "a", "waiting")
	if quotas := must(b.Agents.Quotas()); len(quotas) != 1 || quotas[0]["limit"] != "quota" {
		t.Fatal(quotas)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b = must(Open(t.Context(), dir, runner))
	again := runner.next(t)
	if again.SessionID != a.nativeID || !strings.Contains(again.Prompt, "恢复时间") {
		t.Fatal(again.Request)
	}
	again.Event("quota", object{"window": "primary", "usedPercent": 10})
	if samples := must(b.Agents.Quotas()); len(samples) != 1 || samples[0]["usedPercent"] != float64(10) {
		t.Fatal("额度恢复后不应同时显示旧的耗尽记录", samples)
	}
	again.summary("已恢复")
	runner.next(t).summary("完成")
	waitRun(t, b, run, "completed")
	run = must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	fail := runner.next(t)
	fail.reply <- agent.Result{Limit: "rate", SessionID: fail.nativeID}
	waitRun(t, b, run, "failed")
}

func TestAgentLimitDecision(t *testing.T) {
	runner := limitedRunner{make(controlledRunner, 8)}
	b := must(Open(t.Context(), testDataDir(t, 1), runner))
	defer b.Close()
	p := sampleProject(t, b)
	g := strings.Replace(questionGraph, `"allowQuestions":{"default":true}`, `"onLimit":{"default":"ask"}`, 1)
	op, _ := operationGraph(t, b, p.ID, "等待决定", g)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	a := runner.next(t)
	a.reply <- agent.Result{Limit: "rate", SessionID: a.nativeID}
	waitRun(t, b, run, "waiting")
	q := must(b.Requests("", 0, run, false))[0]
	if !strings.Contains(q["prompt"].(string), "临时限流") {
		t.Fatal(q)
	}
	must(b.Answer(q["id"].(string), Answer{Action: "submit", Values: object{"text": "只核对导出范围"}}))
	next := runner.next(t)
	if next.SessionID != a.nativeID || !strings.Contains(next.Prompt, "只核对导出范围") {
		t.Fatal(next.Request)
	}
	next.summary("已核对")
	runner.next(t).summary("完成")
	waitRun(t, b, run, "completed")

	// 普通业务失败不能引发额度等待。
	run = must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	runner.next(t).respond(`{"status":"failed","reason":"文件不存在","summary":"","outputs":null}`)
	waitRun(t, b, run, "failed")
	if qs := must(b.Requests("", 0, run, false)); len(qs) != 0 {
		t.Fatal(qs)
	}
}

func TestAgentHandoff(t *testing.T) {
	b, r := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "跨客户端交接", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"a","kind":"agent.call","inputs":{"agent":{"default":{"provider":"codex","model":"","instructions":"","skillIds":[],"mcpIds":[]}},"prompt":{"default":"原任务"},"allowQuestions":{"default":true}}},
 {"id":"transfer","kind":"agent.handoff"},
 {"id":"b","kind":"agent.call","inputs":{"agent":{"default":{"provider":"claude","model":"","instructions":"","skillIds":[],"mcpIds":[]}}}}],
 "edges":[{"kind":"exec","from":["e","next"],"to":["a","in"]},
 {"kind":"exec","from":["a","next"],"to":["transfer","in"]},
 {"kind":"data","from":["a","session"],"to":["transfer","session"]},
 {"kind":"exec","from":["transfer","next"],"to":["b","in"]},
 {"kind":"data","from":["transfer","text"],"to":["b","prompt"]}]}`)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	first := r.next(t)
	first.Event("message", object{"text": "正在检查"})
	first.respond(`{"status":"needs_input","reason":"哪一批？","summary":"已核对","outputs":null}`)
	waitRun(t, b, run, "waiting")
	question := must(b.Requests("", 0, run, false))[0]
	must(b.Answer(question["id"].(string), Answer{Action: "submit", Values: object{"text": "第二批"}}))
	again := r.next(t)
	again.Event("message", object{"id": "m2", "text": `{"status":"completed","summary":"已`})
	again.Event("message", object{"id": "m2", "text": `整理","reason":"","outputs":null}`})
	again.summary("已整理")
	waitRun(t, b, run, "waiting")
	q := must(b.Requests("", 0, run, false))[0]
	if _, err := b.Answer(q["id"].(string), Answer{Action: "cancel"}); err == nil {
		t.Fatal("取消请求不能跳过交接确认")
	}
	preview := q["text"].(string)
	for _, part := range []string{"原任务", "正在检查", "已核对", "哪一批？", "第二批", "已整理"} {
		if strings.Count(preview, part) != 1 {
			t.Fatalf("交接预览应包含一次 %s，实际为 %s", part, preview)
		}
	}
	if strings.Contains(preview, `"status"`) || strings.Contains(preview, "用户回答了你的问题") {
		t.Fatal(q)
	}
	must(b.Answer(q["id"].(string), Answer{Action: "submit", Values: object{"text": "只发送选定内容"}}))
	next := r.next(t)
	if next.SessionID != "" || next.Agent != "claude" || next.Prompt != "只发送选定内容" {
		t.Fatal(next.Prompt, next.SessionID, next.Agent)
	}
	next.summary("接手完成")
	waitRun(t, b, run, "completed")
	list := must(b.AgentCalls(AgentFilter{Status: "history"}))
	call := must(b.AgentCall(list[0]["stepId"].(int64)))
	if call["source"] != list[1]["stepId"] {
		t.Fatal(call)
	}
}

func TestAgentSupplement(t *testing.T) {
	b, r := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "纠偏", questionGraph)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	a := r.next(t)
	if err := os.WriteFile(filepath.Join(a.Dir, "order.txt"), []byte("已完成的部分"), 0644); err != nil {
		t.Fatal(err)
	}
	a.Event("session", object{"nativeId": a.nativeID})
	id := must(b.AgentCalls(AgentFilter{Status: "active"}))[0]["stepId"].(int64)
	if err := b.AgentInput(id, "只修改查询", false); err != nil {
		t.Fatal(err)
	}
	next := r.next(t)
	if next.SessionID != a.nativeID || strings.Count(next.Prompt, "只修改查询") != 1 || string(must(os.ReadFile(filepath.Join(next.Dir, "order.txt")))) != "已完成的部分" {
		t.Fatal(next.Prompt)
	}
	next.summary("修改完成")
	r.next(t).summary("通过")
	waitRun(t, b, run, "completed")
	var corrections int
	if err := b.db.QueryRow("SELECT json_extract(call_json,'$.reported.corrections') FROM steps WHERE id=?", id).Scan(&corrections); err != nil || corrections != 0 {
		t.Fatal("主动补充占用了格式修正次数", err, corrections)
	}
}

// 升级前的步骤只有调用快照。按会话和多张卡交叉筛选时，每个步骤仍只出现一次。
func TestAgentCallHistory(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "历史调用", questionGraph)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	runner.next(t).summary("首轮完成")
	runner.next(t).summary("复核完成")
	waitRun(t, b, run, "completed")
	calls := must(b.AgentCalls(AgentFilter{Status: "history", Project: p.ID}))
	if len(calls) != 2 || len(calls[0]["tasks"].([]object)) != 0 {
		t.Fatal(calls)
	}
	older, newer := calls[1]["stepId"].(int64), calls[0]["stepId"].(int64)
	must(b.writer.Exec("DELETE FROM agent_call_events WHERE step_id=?", older))
	must(b.writer.Exec("DELETE FROM agent_call_state WHERE step_id=?", older))
	var taskID int64
	for _, title := range []string{"导出", "订单"} {
		taskID = must(b.ChangeTask(p.ID, 0, object{"title": title, "status": "done"}, false)).Task.ID
		must(b.writer.Exec("INSERT INTO run_tasks VALUES(?,?)", run, taskID))
	}
	q := AgentFilter{Task: taskID, Session: calls[0]["session"].(string), Limit: 1, Status: "history"}
	if page := must(b.AgentCalls(q)); len(page) != 1 || page[0]["stepId"] != newer || len(page[0]["tasks"].([]object)) != 2 {
		t.Fatal(page)
	}
	q.Before = newer
	page := must(b.AgentCalls(q))
	if len(page) != 1 || page[0]["stepId"] != older || page[0]["lastEvent"] != "" || page[0]["round"] != 0 {
		t.Fatal(page)
	}
	if msgs := must(b.Agents.HandoffMessages(older)); !strings.Contains(msgs, "查询订单") || !strings.Contains(msgs, "首轮完成") {
		t.Fatal(msgs)
	}
	if timeline := must(b.Agents.Events(older, 0, 5)); len(timeline["items"].([]object)) != 0 || timeline["hasMore"] != false {
		t.Fatal(timeline)
	}
}
