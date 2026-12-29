package board

import (
	"fmt"
	"os"
	"strings"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

// 即使把需求改回原文，也不能用被中途撤回的版本签收。
func TestChangedTaskDoesNotAcceptOldResult(t *testing.T) {
	b, r := openBoard(t, 1)
	p := sampleProject(t, b)
	m := must(b.ChangeTask(p.ID, 0, object{"title": "导出", "content": "CSV"}, false))
	call := r.next(t)
	for _, body := range []string{"Excel", "CSV"} {
		must(b.ChangeTask("", m.Task.ID, object{"content": body}, false))
	}
	call.outputs(`{"complete":true,"report":"已实现旧需求"}`)
	id := m.Events[0].RunIDs[0]
	waitRun(t, b, id, "failed")
	current := must(b.Task(m.Task.ID))
	steps := must(b.RunDetail(id))["steps"].([]Step)
	last := steps[len(steps)-1]
	if current.Status != "todo" || current.ContentVersion != 3 || last.Error == nil || last.Error.Code != "task_changed" {
		t.Fatal(current, last)
	}
}

func TestChainLimitAndStopFromParent(t *testing.T) {
	b, r := openBoard(t, 2)
	p := sampleProject(t, b)
	s := b.Settings()
	s.ChainLimit = 3
	must(b.SaveSettings(s))
	op, _ := operationGraph(t, b, p.ID, "自触发", `{"format":1,"nodes":[
	{"id":"event","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
	{"id":"ask","kind":"agent.call"},
	{"id":"emit","kind":"operation.emit.project","config":{"operationId":"OPERATION"}}],
	"edges":[{"kind":"exec","from":["event","next"],"to":["ask","in"]},
	{"kind":"exec","from":["ask","next"],"to":["emit","in"]}]}`)
	root := must(b.Trigger(op.ID, TriggerInput{}))
	var last string
	for range 3 {
		a := r.next(t)
		if err := b.db.QueryRow("SELECT id FROM runs WHERE status='running'").Scan(&last); err != nil {
			t.Fatal(err)
		}
		a.summary("继续")
	}
	failed := waitRun(t, b, last, "failed")
	e := must(b.Event(failed.EventID))["event"].(object)
	if e["rootId"] != root.EventID || e["depth"] != 2 || len(r) > 0 {
		t.Fatal(e)
	}
	st := must(step(b.db, failed.State.Unhandled[0]))
	if st.Error == nil || !strings.Contains(st.Error.Message, "执行上限") {
		t.Fatal(st)
	}
	// 从已结束的祖先停止其后续执行，其他根事件不受影响。
	parent := must(b.Trigger(op.ID, TriggerInput{}))
	r.next(t).summary("继续")
	r.next(t)
	other := must(b.Trigger(op.ID, TriggerInput{}))
	r.next(t)
	if n := must(b.StopChain(parent.EventID))["stopped"]; n != 1 {
		t.Fatal(n)
	}
	if must(runByID(b.db, other.RunIDs[0])).Status != "running" {
		t.Fatal("误停其他事件")
	}
	must(b.StopChain(other.EventID))
}

func TestVerifiedDevelopmentNeedsFreshReviewAndPassingTests(t *testing.T) {
	b, r := openBoard(t, 1)
	p := sampleProject(t, b)
	for _, h := range must(b.Blueprints(p.ID)) {
		must(b.UpdateBlueprint(h.ID, nil, new(false)))
	}
	must(b.SaveProject(p.ID, object{"commands": []ProjectCommand{
		{ID: "pass", Name: "通过", Program: os.Args[0], Args: []string{"-test.run=^$"}},
		{ID: "fail", Name: "未通过", Program: os.Args[0], Args: []string{"-unknown-flag"}},
	}}))
	for _, test := range []string{"pass", "fail"} {
		h := must(b.CreateVerification(p.ID, VerificationTemplate{Name: test, CommandID: test, Repairs: 1}))
		if h.Enabled {
			t.Fatal("新模板不应与原图同时执行")
		}
		must(b.UpdateBlueprint(h.ID, nil, new(true)))
		m := must(b.ChangeTask(p.ID, 0, object{"title": "交付订单导出"}, false))
		work := r.next(t)
		work.summary("已完成")
		want, feedback := "todo", "unknown-flag"
		if test == "pass" {
			review := r.next(t)
			if review.SessionID != "" || review.SessionDir == work.SessionDir {
				t.Fatal("复核必须另开会话")
			}
			review.outputs(`{"passed":false,"report":"缺少分页"}`)
			want, feedback = "done", "缺少分页"
		}
		fix := r.next(t)
		if fix.SessionID != work.nativeID || !strings.Contains(fix.Prompt, feedback) {
			t.Fatal(fix.Request)
		}
		fix.summary("已修复")
		if test == "pass" {
			r.next(t).outputs(`{"passed":true,"report":"分页通过"}`)
		}
		id := m.Events[0].RunIDs[0]
		if test == "pass" {
			waitRun(t, b, id, "completed")
		} else {
			waitRun(t, b, id, "failed")
			notes := must(b.taskResultValues(m.Task.ID))
			if len(notes) == 0 || !strings.Contains(notes[0].(object)["text"].(string), "修复上限（1 次）。测试退出码 2") {
				t.Fatal(notes)
			}
		}
		tests := 0
		for _, s := range must(b.RunDetail(id))["steps"].([]Step) {
			if s.NodeID == "test" {
				tests++
			}
		}
		if tests != 2 || must(b.Task(m.Task.ID)).Status != want || len(r) != 0 {
			t.Fatal(tests, want)
		}
		must(b.UpdateBlueprint(h.ID, nil, new(false)))
	}
}

func TestAgentCannotSignOffByRereadingEditedTask(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	task := must(b.ChangeTask(p.ID, 0, object{"title": "导出", "status": "doing"}, false)).Task
	op, _ := operationGraph(t, b, p.ID, "重新获取", fmt.Sprintf(`{"format":1,"nodes":[
	{"id":"event","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
	{"id":"card","kind":"task.get","inputs":{"id":{"default":%d}}},
	{"id":"work","kind":"agent.call","config":{"args":[{"id":"item","name":"需求","type":"task","rule":{"optional":true}}],"template":[{"input":"item","path":["title"]}]}},
	{"id":"finish","kind":"task.status","inputs":{"status":{"default":"done"}}}],
	"edges":[{"kind":"exec","from":["event","next"],"to":["work","in"]},
	{"kind":"exec","from":["work","next"],"to":["finish","in"]},
	{"kind":"data","from":["card","value"],"to":["work","item"]},
	{"kind":"data","from":["card","value"],"to":["finish","task"]}]}`, task.ID))
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	work := runner.next(t)
	must(b.ChangeTask("", task.ID, object{"title": "导入"}, false))
	work.summary("导出已完成")
	waitRun(t, b, id, "failed")
	if current := must(b.Task(task.ID)); current.Status != "todo" || current.Title != "导入" {
		t.Fatal(current)
	}
}

func TestVariableFieldTaskVersion(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	task := must(b.ChangeTask(p.ID, 0, object{"title": "导出", "status": "doing"}, false)).Task
	other := must(b.ChangeTask(p.ID, 0, object{"title": "排版", "status": "doing"}, false)).Task
	pair := must(b.SaveType(p.ID, "", bp.TypeDef{Name: "任务组", Kind: "struct", Fields: []bp.Field{
		{ID: "current", Name: "当前任务", Type: "task"},
		{ID: "next", Name: "下一任务", Type: "task"},
	}}))
	op, _ := operationGraph(t, b, p.ID, "读取任务属性", fmt.Sprintf(`{"format":1,
	"variables":[{"id":"v","name":"任务组","scope":"run","type":"struct:%s","initial":{"current":%s,"next":%s}}],
	"nodes":[
	{"id":"event","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
	{"id":"title","kind":"variable.getField","config":{"variableId":"v","path":["current","title"]}},
	{"id":"work","kind":"agent.call","config":{"args":[{"id":"item","name":"需求","type":"text","rule":{"optional":true}}],"template":[{"input":"item"}]}},
	{"id":"card","kind":"task.get","inputs":{"id":{"default":%d}}},
	{"id":"finish","kind":"task.status","inputs":{"status":{"default":"done"}}}],
	"edges":[{"kind":"exec","from":["event","next"],"to":["work","in"]},
	{"kind":"exec","from":["work","next"],"to":["finish","in"]},
	{"kind":"data","from":["title","value"],"to":["work","item"]},
	{"kind":"data","from":["card","value"],"to":["finish","task"]}]}`, pair.ID, encode(task), encode(other), task.ID))
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	work := runner.next(t)
	if !strings.Contains(work.Prompt, "导出") {
		t.Fatal(work.Prompt)
	}
	must(b.ChangeTask("", task.ID, object{"title": "导入"}, false))
	work.summary("导出已完成")
	versions := waitRun(t, b, id, "failed").State.TaskVersions
	if len(versions) != 1 || versions[task.ID] != task.ContentVersion {
		t.Fatal("只应记录读取标题时经过的任务版本", versions)
	}
	if current := must(b.Task(task.ID)); current.Status != "todo" {
		t.Fatal("只读取变量的标题时也应按原任务版本核对需求", current)
	}
}

// v5 已保存父执行和触发步骤，升级应沿这些关系补齐整条事件链，包括仍在等待的后代。
func TestUpgradeKeepsActiveEventChainTogether(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	child, _ := operationGraph(t, b, p.ID, "等待确认", `{"format":1,"nodes":[
	{"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
	{"id":"wait","kind":"debug.break","config":{"type":"bool"},"inputs":{"value":{"default":true}}}],
	"edges":[{"kind":"exec","from":["e","next"],"to":["wait","in"]}]}`)
	start, _ := operationGraph(t, b, p.ID, "开始", fmt.Sprintf(`{"format":1,"nodes":[
	{"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
	{"id":"send","kind":"operation.emit.project","config":{"operationId":"%s"}}],
	"edges":[{"kind":"exec","from":["e","next"],"to":["send","in"]}]}`, child.ID))
	root := must(b.Trigger(start.ID, TriggerInput{}))
	waitRun(t, b, root.RunIDs[0], "completed")
	childID := must(b.RunDetail(root.RunIDs[0]))["childEventIds"].([]string)[0]
	runID := must(b.Event(childID))["runs"].([]Run)[0].ID
	waitRun(t, b, runID, "waiting")
	downgradeTestBoard(t, b, `UPDATE trigger_events SET created_at=1;
	UPDATE steps SET finished_at=1 WHERE finished_at IS NOT NULL;
	UPDATE runs SET finished_at=1 WHERE finished_at IS NOT NULL;
	PRAGMA user_version=5;`)
	up := must(Open(t.Context(), b.dataDir, runner))
	defer up.Close()
	event := must(up.Event(childID))["event"].(object)
	if event["rootId"] != root.EventID || event["depth"] != 1 || must(up.Storage(1)).Eligible.Events != 0 {
		t.Fatal(event)
	}
	if must(up.StopChain(childID))["stopped"] != 1 || must(runByID(up.db, runID)).Status != "stopped" || must(runByID(up.db, root.RunIDs[0])).Status != "completed" {
		t.Fatal("停止子事件不应改变已结束的上游")
	}
}
