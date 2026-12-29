package board

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestBranchUsesBooleanResultAndFailsWithoutInput(t *testing.T) {
	b, _ := openBoard(t, 1)
	pr := sampleProject(t, b)
	op, _ := operationGraph(t, b, pr.ID, "组合条件", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"either","kind":"or","inputs":{"left":{"default":false},"right":{"default":true}}},
 {"id":"inverse","kind":"not"},
 {"id":"first","kind":"branch"},
 {"id":"second","kind":"branch"},
 {"id":"missing","kind":"branch"},
 {"id":"end","kind":"end"}],
 "edges":[
 {"kind":"data","from":["either","value"],"to":["first","condition"]},
 {"kind":"data","from":["either","value"],"to":["inverse","value"]},
 {"kind":"data","from":["inverse","value"],"to":["second","condition"]},
 {"kind":"exec","from":["e","next"],"to":["first","in"]},
 {"kind":"exec","from":["first","yes"],"to":["second","in"]},
 {"kind":"exec","from":["second","no"],"to":["missing","in"]},
 {"kind":"exec","from":["missing","fail"],"to":["end","in"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	waitRun(t, b, id, "completed")
	exits := must(collect(b.db, "SELECT exit_port FROM steps WHERE run_id=? AND node_id IN ('first','second','missing') ORDER BY id", scanString, id))
	if !slices.Equal(exits, []string{"yes", "no", "fail"}) {
		t.Fatal("判断应区分真、假和未提供条件", exits)
	}
}

func TestNestedLoopsEvaluateWhileAgainAndBreakOnlyInner(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	op, head := operationGraph(t, b, p.ID, "循环控制", `{"format":1,"variables":[
 {"id":"round","name":"轮次","type":"int","scope":"run","initial":0}],"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"round","kind":"variable.get","config":{"variableId":"round"}},
 {"id":"test","kind":"compare.lt","config":{"type":"int"},"inputs":{"right":{"default":2}}},
 {"id":"outer","kind":"while"},
 {"id":"inner","kind":"for","inputs":{"start":{"default":5},"end":{"default":-1},"step":{"default":-2}}},
 {"id":"choose","kind":"switch","config":{"keyType":"int","cases":[{"id":"skip","name":"跳过","value":5},{"id":"exit","name":"结束","value":1}]}},
 {"id":"skip","kind":"continue"},{"id":"exit","kind":"break"},
 {"id":"log","kind":"debug.log","config":{"type":"int"}},
 {"id":"inc","kind":"math.add","config":{"type":"int"},"inputs":{"right":{"default":1}}},
 {"id":"save","kind":"variable.set","config":{"variableId":"round"}}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["outer","in"]},
 {"kind":"data","from":["round","value"],"to":["test","left"]},
 {"kind":"data","from":["test","value"],"to":["outer","condition"]},
 {"kind":"exec","from":["outer","body"],"to":["inner","in"]},
 {"kind":"exec","from":["inner","body"],"to":["choose","in"]},
 {"kind":"data","from":["inner","index"],"to":["choose","key"]},
 {"kind":"exec","from":["choose","case.skip"],"to":["skip","in"]},
 {"kind":"exec","from":["choose","case.exit"],"to":["exit","in"]},
 {"kind":"exec","from":["choose","other"],"to":["log","in"]},
 {"kind":"data","from":["inner","index"],"to":["log","value"]},
 {"kind":"exec","from":["inner","done"],"to":["save","in"]},
 {"kind":"data","from":["round","value"],"to":["inc","left"]},
 {"kind":"data","from":["inc","value"],"to":["save","value"]}] }`)
	for range 2 {
		id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
		run := waitRun(t, b, id, "completed")
		logs := must(collect(b.db, "SELECT message FROM run_logs l JOIN steps s ON l.step_id=s.id WHERE s.run_id=? AND kind='debug' ORDER BY l.id", scanString, id))
		if !slices.Equal(logs, []string{"3", "3"}) || run.State.Locals["round"] != float64(2) || len(must(b.Variables(head.ID))) != 0 {
			t.Fatal(logs, run.State)
		}
	}
}

func TestDurableWaitRechecksVariableAndKeepsActiveVersion(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op, h := operationGraph(t, b, p.ID, "等到许可", `{"format":1,"variables":[
 {"id":"go","name":"许可","type":"bool","initial":false}],"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"go","kind":"variable.get","config":{"variableId":"go"}},
 {"id":"wait","kind":"wait","inputs":{"interval":{"default":0.04}}},
 {"id":"delay","kind":"delay","inputs":{"seconds":{"default":0.05}}},
 {"id":"end","kind":"end"}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["wait","in"]},
 {"kind":"data","from":["go","value"],"to":["wait","condition"]},
 {"kind":"exec","from":["wait","next"],"to":["delay","in"]},
 {"kind":"exec","from":["delay","next"],"to":["end","in"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	deadline := time.After(3 * time.Second)
	for {
		c := b.Changed()
		var ready bool
		if err := b.db.QueryRow("SELECT EXISTS(SELECT 1 FROM steps WHERE run_id=? AND phase='waiting' AND wake_at IS NOT NULL)", id).Scan(&ready); err != nil {
			t.Fatal(err)
		}
		if ready {
			break
		}
		select {
		case <-c:
		case <-deadline:
			t.Fatal("未等待")
		}
	}
	g := must(revision(b.db, h.ID, 1)).Graph
	g.Variables = append(g.Variables, bp.Variable{ID: "extra", Name: "新增开关", Type: "bool", Initial: false})
	h = must(b.SaveBlueprint(h.ID, h.SavedVersion, g))
	if h.ActiveVersion != 1 || h.SavedVersion != 2 || b.ActiveAgents() != 0 || len(must(b.Variables(h.ID))) != 1 {
		t.Fatal(h)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := must(Open(t.Context(), b.dataDir, runner))
	defer reopened.Close()
	start := time.Now()
	must(reopened.SetVariable(h.ID, "go", nil, true, false))
	waitRun(t, reopened, id, "completed")
	if time.Since(start) < 40*time.Millisecond {
		t.Fatal("延时没有生效")
	}
	nodes := must(collect(reopened.db, "SELECT node_id FROM steps WHERE run_id=? ORDER BY id", scanString, id))
	if !slices.Equal(nodes, []string{"e", "wait", "delay", "end"}) || must(head(reopened.db, h.ID)).ActiveVersion != 2 {
		t.Fatal(nodes)
	}
	if values := must(reopened.Variables(h.ID)); len(values) != 2 || values[0].Value != true || values[1].Value != false {
		t.Fatal("切版应保留已有变量值并初始化新增变量", values)
	}
}

func TestBreakpointAndButtonsFollowRecordedChoice(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "逐步检查", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"pause","kind":"debug.break","config":{"type":"bool"},"inputs":{"value":{"default":false}}},
 {"id":"confirm","kind":"ui.confirm"},
 {"id":"options","kind":"ui.buttons","config":{"buttons":[{"id":"a","name":"重做"},{"id":"b","name":"查看差异"}]}},
 {"id":"diff","kind":"ui.diff.text","inputs":{"after":{"default":"完成"}}}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["pause","in"]},
 {"kind":"exec","from":["pause","next"],"to":["confirm","in"]},
 {"kind":"exec","from":["confirm","reject"],"to":["options","in"]},
 {"kind":"exec","from":["options","button.b"],"to":["diff","in"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	for i, answer := range []Answer{{Action: "submit"}, {Action: "submit", Indices: []int{1}}, {Action: "submit", Indices: []int{1}}} {
		waitRun(t, b, id, "waiting")
		summary := must(b.Requests("", 0, id, true))[0]
		if summary["value"] != nil || summary["buttons"] != nil {
			t.Fatal("摘要不应携带断点值或按钮", summary)
		}
		q := must(b.Request(bp.Text(summary["id"])))
		if i == 0 && (q["kind"] != "breakpoint" || q["value"] != false) {
			t.Fatal(q)
		}
		if i == 2 {
			if _, err := b.Answer(bp.Text(q["id"]), Answer{Action: "submit", Indices: []int{2}}); err == nil {
				t.Fatal("不存在的按钮不能推进执行")
			}
		}
		must(b.Answer(bp.Text(q["id"]), answer))
	}
	waitRun(t, b, id, "completed")
	nodes := must(collect(b.db, "SELECT node_id FROM steps WHERE run_id=? ORDER BY id", scanString, id))
	if !slices.Equal(nodes, []string{"e", "pause", "confirm", "options", "diff"}) {
		t.Fatal(nodes)
	}
}

func TestForkCopiesBranchValuesWithoutSharingUpdates(t *testing.T) {
	b, _ := openBoard(t, 2)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "分支隔离", `{"format":1,"variables":[
 {"id":"v","name":"标记","scope":"branch","type":"text","initial":"初始"}],"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"seed","kind":"variable.set","config":{"variableId":"v"},"inputs":{"value":{"default":"继承"}}},
 {"id":"fork","kind":"fork","config":{"outputs":["a","b"],"names":{"a":"分析","b":"测试"}}},
 {"id":"update","kind":"variable.set","config":{"variableId":"v"},"inputs":{"value":{"default":"改动"}}},
 {"id":"read","kind":"variable.get","config":{"variableId":"v"}},
 {"id":"a","kind":"debug.log","config":{"type":"text"}},
 {"id":"b","kind":"debug.log","config":{"type":"text"}},
 {"id":"join","kind":"join","config":{"count":2}},
 {"id":"merged","kind":"debug.log","config":{"type":"text"}}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["seed","in"]},
 {"kind":"exec","from":["seed","next"],"to":["fork","in"]},
 {"kind":"exec","from":["fork","a"],"to":["update","in"]},
 {"kind":"exec","from":["update","next"],"to":["a","in"]},
 {"kind":"exec","from":["fork","b"],"to":["b","in"]},
 {"kind":"exec","from":["a","next"],"to":["join","in0"]},
 {"kind":"exec","from":["b","next"],"to":["join","in1"]},
 {"kind":"exec","from":["join","next"],"to":["merged","in"]},
 {"kind":"data","from":["read","value"],"to":["a","value"]},
 {"kind":"data","from":["read","value"],"to":["b","value"]},
 {"kind":"data","from":["read","value"],"to":["merged","value"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	waitRun(t, b, id, "completed")
	values := must(collect(b.db, "SELECT message FROM run_logs l JOIN steps s ON l.step_id=s.id WHERE s.run_id=? ORDER BY s.node_id", scanString, id))
	if !slices.Equal(values, []string{"改动", "继承", "初始"}) {
		t.Fatal(values)
	}
}

func TestRetryWhileConditionDoesNotRepeatCompletedBody(t *testing.T) {
	b, _ := openBoard(t, 1)
	pr := sampleProject(t, b)
	set := func(v string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(pr.Path, "开关.txt"), []byte(v), 0644); err != nil {
			t.Fatal(err)
		}
	}
	set("true")
	op, _ := operationGraph(t, b, pr.ID, "重试循环条件", `{"format":1,"nodes":[
	{"id":"entry","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
	{"id":"read","kind":"file.read","inputs":{"path":{"default":"开关.txt"}}},
	{"id":"convert","kind":"convert","config":{"of":"text","type":"bool"}},
	{"id":"loop","kind":"while"},
	{"id":"write","kind":"file.write","inputs":{"path":{"default":"开关.txt"},"text":{"default":"未知"}}},
	{"id":"finished","kind":"end"}],
	"edges":[
	{"kind":"exec","from":["entry","next"],"to":["loop","in"]},
	{"kind":"data","from":["read","value"],"to":["convert","value"]},
	{"kind":"data","from":["convert","value"],"to":["loop","condition"]},
	{"kind":"exec","from":["loop","body"],"to":["write","in"]},
	{"kind":"exec","from":["loop","done"],"to":["finished","in"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	run := waitRun(t, b, id, "failed")
	if len(run.State.Loops) != 1 {
		t.Fatal("条件失败后丢失了重试所需的循环位置")
	}
	set("false")
	retry := must(b.Retry(id, "resume"))
	waitRun(t, b, retry.ID, "completed")
	nodes := must(collect(b.db, "SELECT node_id FROM steps WHERE run_id=? ORDER BY id", scanString, retry.ID))
	if !slices.Equal(nodes, []string{"loop", "finished"}) {
		t.Fatal(nodes)
	}
}

func TestOnceResetAndGateToggleWithinOneExecution(t *testing.T) {
	b, _ := openBoard(t, 1)
	pr := sampleProject(t, b)
	op, _ := operationGraph(t, b, pr.ID, "重置再执行", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"loop","kind":"for","inputs":{"end":{"default":3}}},
 {"id":"case","kind":"switch","config":{"keyType":"int","cases":[{"id":"reset","name":"重置","value":2}]}},
 {"id":"once","kind":"once"},
 {"id":"gate","kind":"gate"}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["loop","in"]},
 {"kind":"exec","from":["loop","body"],"to":["case","in"]},
 {"kind":"data","from":["loop","index"],"to":["case","key"]},
 {"kind":"exec","from":["case","case.reset"],"to":["once","reset"]},
 {"kind":"exec","from":["case","other"],"to":["once","in"]},
 {"kind":"exec","from":["once","next"],"to":["gate","toggle"]},
 {"kind":"exec","from":["gate","changed"],"to":["gate","in"]}]}`)
	for range 2 {
		id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
		waitRun(t, b, id, "completed")
		exits := must(collect(b.db, "SELECT exit_port FROM steps WHERE run_id=? AND node_id IN ('once','gate') ORDER BY id", scanString, id))
		if !slices.Equal(exits, []string{"next", "changed", "next", "skipped", "reset", "next", "changed", "closed"}) {
			t.Fatal(exits)
		}
	}
}
