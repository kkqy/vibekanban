package board

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kkqy/vibekanban/internal/agent"
)

// 等待期间子目录被改名，答复后尚未启动第二轮就会失败。首轮记录仍供监控和额度查询使用。
func TestAgentQuestionResumePreparationKeepsReport(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	dir := filepath.Join(p.Path, "service")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	graph := strings.Replace(questionGraph, `"allowQuestions"`, `"directory":{"default":"service"},"allowQuestions"`, 1)
	op, _ := operationGraph(t, b, p.ID, "续接时目录已移动", graph)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	first := runner.next(t)
	first.Event("quota", object{"window": "primary", "usedPercent": 40})
	first.reply <- agent.Result{SessionID: first.nativeID, Usage: map[string]int64{"totalTokens": 15},
		Text: `{"status":"needs_input","reason":"导出哪些订单？","summary":"","outputs":null}`}
	waitRun(t, b, run, "waiting")
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	q := must(b.Requests(p.ID, 0, run, false))[0]
	must(b.Answer(q["id"].(string), Answer{Action: "submit", Values: object{"text": "全部"}}))
	waitRun(t, b, run, "failed")
	usage := must(b.Monitor(p.ID, "", 0)).Usage
	if len(usage) != 1 || usage[0].Calls != 1 || usage[0].TotalTokens == nil || *usage[0].TotalTokens != 15 {
		t.Errorf("续接准备失败后首轮用量有误 %v", usage)
	}
	samples, err := b.Agents.Quotas()
	if err != nil || len(samples) != 1 || samples[0]["provider"] != first.Agent || samples[0]["usedPercent"] != float64(40) {
		t.Fatal("首轮额度记录不可用", samples, err)
	}
}

// 自动修正期间重启，首轮已完成并上报用量。正在运行的第二轮应标为中断，不能重放。
func TestAgentCallCorrectionRestartKeepsUsage(t *testing.T) {
	dir := testDataDir(t, 1)
	runner := make(controlledRunner, 16)
	b := must(Open(t.Context(), dir, runner))
	defer func() { b.Close() }()
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "自动修正时重启", questionGraph)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	first := runner.next(t)
	first.reply <- agent.Result{SessionID: first.nativeID, Usage: map[string]int64{"totalTokens": 15}, Text: "格式错误"}
	runner.next(t)
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b = must(Open(t.Context(), dir, runner))
	awaitStep(t, b, run, "a", "interrupted")
	waitRun(t, b, run, "failed")
	usage := must(b.Monitor(p.ID, "", 0)).Usage
	if len(usage) != 1 || usage[0].Calls != 2 || usage[0].UsageCalls != 1 || usage[0].TotalTokens == nil || *usage[0].TotalTokens != 15 {
		t.Fatal("重启后应保留首轮上报的用量", usage)
	}
}

// 模拟客户端发出原生审批后直接关闭管道，宿主无法确认外部操作结果，不能自动走失败线。
func TestAgentNativeDisconnectInterruptsStep(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("本用例通过临时 shell 命令模拟客户端")
	}
	dir := testDataDir(t, 1)
	script := `#!/bin/sh
read -r init
echo '{"id":1,"result":{}}'
read -r initialized
read -r thread
echo '{"id":2,"result":{"thread":{"id":"native"}}}'
read -r start
echo '{"id":3,"result":{"turn":{"id":"current"}}}'
echo '{"id":43,"method":"item/commandExecution/requestApproval","params":{"threadId":"native","turnId":"current","command":"printf probe"}}'
`
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	b := must(Open(t.Context(), dir, agent.Runner{TempDir: dir}))
	defer b.Close()
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "原生审批断连", `{"format":1,"nodes":[
		{"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
		{"id":"a","kind":"agent.call","inputs":{"interactive":{"default":true},"prompt":{"default":"查询订单"}}},
		{"id":"after","kind":"debug.error","inputs":{"message":{"default":"已进入失败出口"}}}],
		"edges":[{"kind":"exec","from":["e","next"],"to":["a","in"]},
		{"kind":"exec","from":["a","fail"],"to":["after","in"]}]}`)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	waitRun(t, b, run, "failed")
	steps := must(b.RunDetail(run))["steps"].([]Step)
	if len(steps) != 2 || steps[1].Phase != "interrupted" {
		t.Fatal("连接中断不应推进失败后继", steps)
	}
	if q := must(b.Request(steps[1].RequestID)); q["kind"] != "agent_native" || q["state"] != "stopped" {
		t.Fatal("断连后应关闭原生审批", q)
	}
}
