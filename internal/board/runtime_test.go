package board

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/kkqy/vibekanban/docs/design"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func operationGraph(t *testing.T, b *Board, pid, name, body string) (bp.Operation, Blueprint) {
	t.Helper()
	op := must(b.SaveOperation(pid, "", bp.Operation{Target: "project", Name: name}, false))
	var g bp.Graph
	if err := json.Unmarshal([]byte(strings.ReplaceAll(body, "OPERATION", op.ID)), &g); err != nil {
		t.Fatal(err)
	}
	return op, must(b.CreateBlueprint(pid, name, true, g))
}

func TestEventHistoryGroupsRunsAcrossPages(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	op := must(b.SaveOperation(p.ID, "", bp.Operation{Name: "分发", Target: "project"}, false))
	empty := must(b.Trigger(op.ID, TriggerInput{}))
	must(b.CreateBlueprint(p.ID, "两个入口", true, bp.Graph{Format: 1, Nodes: []bp.Node{
		{ID: "a", Kind: "event.operation.project", Config: object{"operationId": op.ID}},
		{ID: "b", Kind: "event.operation.project", Config: object{"operationId": op.ID}},
	}}))
	want := map[string][]string{empty.EventID: {}}
	for range 2 {
		d := must(b.Trigger(op.ID, TriggerInput{}))
		want[d.EventID] = d.RunIDs
	}
	filter := Filter{Operation: op.ID, Limit: 2}
	page := must(b.History(filter, true))
	filter.Cursor = bp.Text(page["nextCursor"])
	last := must(b.History(filter, true))
	items := page["items"].([]object)
	tail := last["items"].([]object)
	if len(items) != 2 || len(tail) != 1 || last["nextCursor"] != nil {
		t.Fatal(page, last)
	}
	for _, group := range append(items, tail...) {
		id := group["event"].(object)["id"].(string)
		runs := group["runs"].([]Run)
		ids, ok := want[id]
		if !ok || runs == nil || len(runs) != len(ids) {
			t.Fatal(group)
		}
		for i, r := range runs {
			if r.ID != ids[i] {
				t.Fatal("运行顺序与分发顺序不同", runs, ids)
			}
		}
		delete(want, id)
	}
}

func TestParallelTeamSharesSlotsAndIntegratesResults(t *testing.T) {
	b, runner := openBoard(t, 2)
	pr := sampleProject(t, b)
	c := exampleCatalog()
	if err := b.update(func(tx *sql.Tx) error {
		for _, d := range c.Types {
			if err := insertType(tx, pr.ID, d); err != nil {
				return err
			}
		}
		return writeOperation(tx, pr.ID, c.Operations[2])
	}); err != nil {
		t.Fatal(err)
	}
	var g bp.Graph
	if err := json.Unmarshal(must(design.Examples.ReadFile("examples/parallel-review.json")), &g); err != nil {
		t.Fatal(err)
	}
	must(b.CreateBlueprint(pr.ID, "审查", true, g))
	m := must(b.ChangeTask(pr.ID, 0, object{"title": "订单", "status": "done"}, false))
	d := must(b.Trigger("review", TriggerInput{TaskID: m.Task.ID}))
	id := d.RunIDs[0]
	planner := runner.next(t)
	planner.outputs(`{"points":["编码","分页"]}`)
	first, second := runner.next(t), runner.next(t)
	if b.ActiveAgents() != 2 || first.Agent == second.Agent {
		t.Fatal("审查和测试应使用各自的代理并行运行")
	}
	for _, call := range []invocation{first, second} {
		if !strings.Contains(call.Prompt, "分页") {
			t.Fatal("没有接到主代理的检查要点")
		}
		if call.Agent == "claude" {
			call.outputs(`{"passed":false,"failures":["缺少表头"]}`)
		} else {
			call.outputs(`{"verdict":"reject","issues":["缺少分页"]}`)
		}
	}
	merge := runner.next(t)
	if merge.SessionID == "" || merge.SessionDir != planner.SessionDir || first.SessionID != "" || second.SessionID != "" {
		t.Fatal("应由原主会话汇总两个独立对话的结果")
	}
	for _, msg := range []string{"缺少表头", "缺少分页", "reject", "false"} {
		if !strings.Contains(merge.Prompt, msg) {
			t.Fatalf("汇合未读取实际结果 %s", merge.Prompt)
		}
	}
	merge.outputs(`{"report":"汇总","followUps":[{"title":"甲","content":"开发","priority":"low","files":[]},{"title":"乙","content":"测试","priority":"high","files":[]},{"title":"丙","content":"部署","priority":"normal","files":[]}]}`)
	waitRun(t, b, id, "waiting")
	if b.ActiveAgents() != 0 {
		t.Fatal("等待用户不应占用代理")
	}
	q := must(b.Requests(pr.ID, m.Task.ID, id, true))[0]
	card := must(b.TaskDetail(m.Task.ID, true))["card"].(Card)
	if len(card.Requests) != 1 || card.Requests[0] != q["id"] {
		t.Fatal("任务详情应关联当前待处理请求", card.Requests)
	}
	if _, err := b.Answer(q["id"].(string), Answer{Action: "submit", Indices: []int{2, 2}}); err == nil {
		t.Fatal("重复下标被接受")
	}
	must(b.Answer(q["id"].(string), Answer{Action: "submit", Indices: []int{2, 0}}))
	waitRun(t, b, id, "completed")
	list := must(cards(b.db, pr.ID, false))
	if len(list) != 3 || list[0].Title != "甲" || list[1].Title != "丙" || list[1].Content != "部署" {
		t.Fatal(list)
	}
	if len(runner) > 0 {
		t.Fatal("蓝图创建的任务不应自动开发")
	}
}

const joinGraph = `{"format":1,"variables":[],"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"fork","kind":"fork","config":{"outputs":["a","b"]}},
 {"id":"q","kind":"ui.input","config":{"fields":[{"id":"answer","name":"继续","type":"bool","rule":{"default":true}}]}},
 {"id":"join","kind":"join","config":{"count":2}},
 {"id":"after","kind":"ui.show","inputs":{"text":{"default":"已完成"}}}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["fork","in"]},
 {"kind":"exec","from":["fork","a"],"to":["join","in0"]},
 {"kind":"exec","from":["fork","b"],"to":["q","in"]},
 {"kind":"exec","from":["q","next"],"to":["join","in1"]},
 {"kind":"exec","from":["join","next"],"to":["after","in"]}],"groups":[],"composites":[]}`

func TestRestartRetainsJoinRequestAndPendingVersion(t *testing.T) {
	dir := testDataDir(t, 2)
	runner := make(controlledRunner, 2)
	b := must(Open(t.Context(), dir, runner))
	p := sampleProject(t, b)
	op, h := operationGraph(t, b, p.ID, "检查", joinGraph)
	start := func() Run {
		d := must(b.Trigger(op.ID, TriggerInput{}))
		return waitRun(t, b, d.RunIDs[0], "waiting")
	}
	r1 := start()
	blank := bp.Graph{Format: 1}
	h = must(b.SaveBlueprint(h.ID, h.SavedVersion, blank))
	r2 := start()
	must(b.SaveBlueprint(h.ID, h.SavedVersion, blank))
	must(b.Stop(r1.ID))
	q := must(b.Requests(p.ID, 0, r2.ID, true))[0]
	if q["fields"] != nil {
		t.Fatal("摘要不应携带表单字段", q)
	}
	rev := must(b.Revision(h.ID, 0))
	if !rev.Blueprint.Busy || rev.Blueprint.ActiveRuns != 1 || r2.Version != 1 || rev.Blueprint.ActiveVersion != 1 || rev.Version != 3 {
		t.Fatal(rev)
	}
	if len(r2.State.Joins["join"]["in0"]) != 1 {
		t.Fatal("没有保留已经抵达的分支")
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b = must(Open(t.Context(), dir, runner))
	defer b.Close()
	restored := must(b.Requests(p.ID, 0, "", false))
	if len(restored) != 1 || restored[0]["id"] != q["id"] || restored[0]["fields"] == nil {
		t.Fatal("错误地恢复了已停止的请求或丢失了原请求")
	}
	id := q["id"].(string)
	must(b.Answer(id, Answer{Action: "submit", Values: object{"answer": false}}))
	if _, err := b.Answer(id, Answer{Action: "cancel"}); err != ErrConflict {
		t.Fatal(err)
	}
	waitRun(t, b, r2.ID, "completed")
	if must(b.Revision(h.ID, 0)).Blueprint.ActiveVersion != 3 || len(must(b.Trigger(op.ID, TriggerInput{})).RunIDs) != 0 {
		t.Fatal("空闲后未直接切到 v3")
	}
	if len(must(b.Revision(h.ID, 1)).Graph.Nodes) == 0 {
		t.Fatal("历史版本丢失")
	}
}

const retryGraph = `{"format":1,"nodes":[
{"id":"start","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
{"id":"create","kind":"task.create","inputs":{"title":{"default":"待开发"}}},
{"id":"work","kind":"agent.call","config":{"args":[{"id":"card","name":"任务","type":"task","rule":{"optional":true}}],"template":[{"input":"card","path":["title"]}],"outputs":[]}}],
"edges":[{"kind":"exec","from":["start","next"],"to":["create","in"]},{"kind":"exec","from":["create","next"],"to":["work","in"]},{"kind":"data","from":["create","task"],"to":["work","card"]}]}`

func TestRestartRecoversQueueWithoutRepeatingInterruptedWork(t *testing.T) {
	dir := testDataDir(t, 1)
	runner := make(controlledRunner, 8)
	b := must(Open(t.Context(), dir, runner))
	p := sampleProject(t, b)
	op, h := operationGraph(t, b, p.ID, "启动", retryGraph)
	r1 := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	runner.next(t)
	r2 := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	awaitStep(t, b, r2, "work", "ready")
	if b.ActiveAgents() != 1 || len(runner) > 0 {
		t.Fatal("并发额度没有生效")
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b = must(Open(t.Context(), dir, runner))
	defer b.Close()
	waitRun(t, b, r1, "failed")
	awaitStep(t, b, r1, "work", "interrupted")
	runner.next(t).summary("成功")
	waitRun(t, b, r2, "completed")
	if len(runner) > 0 || len(must(cards(b.db, p.ID, false))) != 2 {
		t.Fatal("重复执行了已完成的步骤")
	}
	// 后续版本占满缓存后，回放和跨版本重试仍应读取原图。
	original := must(b.plan(b.db, h.ID, 1))
	blank := bp.Graph{Format: 1}
	for range planLimit {
		h = must(b.SaveBlueprint(h.ID, h.SavedVersion, blank))
		must(b.plan(b.db, h.ID, h.SavedVersion))
	}
	if b.plans.get(planKey{h.ID, 1}) != nil {
		t.Fatal("最早的版本未被淘汰")
	}
	must(b.RunDetail(r1))
	if plan := b.plans.get(planKey{h.ID, 1}); plan == nil || plan == original || plan.Nodes["work"].Kind != "agent.call" {
		t.Fatal("回放没有重新编译原始版本")
	}
	resumed := must(b.Retry(r1, "resume"))
	if resumed.BlueprintID == h.ID || resumed.Version != 1 {
		t.Fatal("重试应使用历史图副本")
	}
	call := runner.next(t)
	if call.Prompt != "待开发" {
		t.Fatal("从失败处重试没有复用上游结果")
	}
	call.summary("成功")
	waitRun(t, b, resumed.ID, "completed")
	if len(must(cards(b.db, p.ID, false))) != 2 {
		t.Fatal("继续执行时重复建卡")
	}
	restart := must(b.Retry(r1, "restart"))
	runner.next(t).summary("成功")
	waitRun(t, b, restart.ID, "completed")
	if len(must(cards(b.db, p.ID, false))) != 3 {
		t.Fatal("从头执行没有再次创建任务")
	}
}

func awaitStep(t *testing.T, b *Board, run, node, phase string) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		ch := b.Changed()
		var ok bool
		if err := b.db.QueryRow("SELECT EXISTS(SELECT 1 FROM steps WHERE run_id=? AND node_id=? AND phase=?)", run, node, phase).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		if ok {
			return
		}
		select {
		case <-ch:
		case <-timeout:
			t.Fatalf("没有收到 %s 的 %s 状态", node, phase)
		}
	}
}

func TestVariableWritesDoNotMutateConstantsOrLoseProperties(t *testing.T) {
	b, r := openBoard(t, 2)
	p := sampleProject(t, b)
	op := must(b.SaveOperation(p.ID, "", exampleCatalog().Operations[1], false))
	var g bp.Graph
	body := strings.ReplaceAll(string(must(design.Examples.ReadFile("examples/review-agent.json"))), "switchModel", op.ID)
	if err := json.Unmarshal([]byte(body), &g); err != nil {
		t.Fatal(err)
	}
	h := must(b.CreateBlueprint(p.ID, "审查", true, g))
	id := must(b.Trigger(op.ID, TriggerInput{Args: object{"modelName": "模型乙"}})).RunIDs[0]
	call := r.next(t)
	if call.Model != "模型乙" || call.Agent != "codex" {
		t.Fatal(call.Request)
	}
	first := must(b.SetVariable(h.ID, "reviewer", []string{"model"}, "模型丙", false))
	second := must(b.SetVariable(h.ID, "reviewer", []string{"skillIds"}, []any{"skill:doc"}, false))
	if second.Value.(object)["model"] != "模型丙" || len(first.Value.(object)["skillIds"].([]any)) != 0 {
		t.Fatal("属性写入覆盖其他字段或改动了已返回快照")
	}
	call.summary("审查完成")
	waitRun(t, b, id, "completed")
	if must(b.Revision(h.ID, 1)).Graph.Variables[0].Initial.(object)["model"] != "" {
		t.Fatal("修改变量时覆盖了初始值")
	}
}

func TestMergeRecognizesOneChangedAncestorAndRejectsDivergentValues(t *testing.T) {
	b, _ := openBoard(t, 2)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "复用输出", joinGraph)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	waitRun(t, b, run, "waiting")
	// 三次到达的前两次更新同一结果，第三次从原来的结果另起分支。
	err := b.update(func(tx *sql.Tx) error {
		add := func(ref int64) int64 {
			a := arrival{Refs: map[string]int64{"shared": ref}}
			if err := enqueue(tx, run, uid(), bp.Endpoint{"shared", "in"}, a); err != nil {
				t.Fatal(err)
			}
			var id int64
			if err := tx.QueryRow("SELECT last_insert_rowid()").Scan(&id); err != nil {
				t.Fatal(err)
			}
			if err := finishRecord(tx, id, "succeeded", "next", object{}, nil); err != nil {
				t.Fatal(err)
			}
			return id
		}
		base := add(0)
		a := add(add(base))
		other := add(base)
		if must(mergeRef(tx, "shared", a, base)) != a || must(mergeRef(tx, "shared", base, a)) != a || must(mergeRef(tx, "shared", a, other)) != -1 {
			t.Error("未按各次到达的引用链判断结果来源")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNestedForeachResumeContinuesOnlyUnfinishedItems(t *testing.T) {
	b, runner := openBoard(t, 2)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "嵌套遍历", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"outer","kind":"foreach","config":{"itemType":"text"},"inputs":{"items":{"default":["甲","乙"]}}},
 {"id":"inner","kind":"foreach","config":{"itemType":"text"},"inputs":{"items":{"default":["一","二"]}}},
 {"id":"call","kind":"agent.call","config":{"args":[{"id":"which","type":"text","name":"组","rule":{"optional":true}},{"id":"label","type":"text","name":"项","rule":{"optional":true}}],"template":[{"input":"which"},{"input":"label"}]}},
 {"id":"done","kind":"ui.show"}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["outer","in"]},
 {"kind":"exec","from":["outer","body"],"to":["inner","in"]},
 {"kind":"exec","from":["inner","body"],"to":["call","in"]},
 {"kind":"data","from":["outer","item"],"to":["call","which"]},
 {"kind":"data","from":["inner","item"],"to":["call","label"]},
 {"kind":"exec","from":["outer","done"],"to":["done","in"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	for i, want := range []string{"甲一", "甲二", "甲二", "乙一", "乙二"} {
		call := runner.next(t)
		if call.Prompt != want {
			t.Fatalf("第 %d 次取得 %s，期望 %s", i+1, call.Prompt, want)
		}
		if i == 1 {
			call.fail()
			waitRun(t, b, id, "failed")
			id = must(b.Retry(id, "resume")).ID
		} else {
			call.summary("完成")
		}
	}
	waitRun(t, b, id, "completed")
	steps := must(b.RunDetail(id))["steps"].([]Step)
	if steps[len(steps)-1].NodeID != "done" {
		t.Fatal(steps)
	}
}

func TestJoinQueuesArePerRunAndConsumeOnePerInput(t *testing.T) {
	b, _ := openBoard(t, 2)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "等待同入口", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"f","kind":"fork","config":{"outputs":["a","b","c","d"]}},
 {"id":"a","kind":"ui.input","config":{"fields":[{"id":"v","type":"text","name":"值","rule":{"optional":true}}]}},
 {"id":"b","kind":"ui.input","config":{"fields":[{"id":"v","type":"text","name":"值","rule":{"optional":true}}]}},
 {"id":"join","kind":"join","config":{"count":2}},
 {"id":"save","kind":"task.create"}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["f","in"]},
 {"kind":"exec","from":["f","a"],"to":["a","in"]},
 {"kind":"exec","from":["f","b"],"to":["a","in"]},
 {"kind":"exec","from":["f","c"],"to":["b","in"]},
 {"kind":"exec","from":["f","d"],"to":["b","in"]},
 {"kind":"exec","from":["a","next"],"to":["join","in0"]},
 {"kind":"exec","from":["b","next"],"to":["join","in1"]},
 {"kind":"exec","from":["join","next"],"to":["save","in"]},
 {"kind":"data","from":["a","v"],"to":["save","title"]},
 {"kind":"data","from":["b","v"],"to":["save","content"]}]}`)
	start := func() string {
		rid := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
		waitRun(t, b, rid, "waiting")
		return rid
	}
	left, right := start(), start()
	answer := func(id, node, value string) {
		for _, st := range must(b.RunDetail(id))["steps"].([]Step) {
			if st.NodeID != node || st.Phase != "waiting" {
				continue
			}
			must(b.Answer(st.RequestID, Answer{Action: "submit", Values: object{"v": value}}))
			return
		}
		t.Fatal("未找到等待中的节点", node)
	}
	for _, name := range []string{"A1", "A2"} {
		answer(left, "a", name)
		waitRun(t, b, left, "waiting")
	}
	answer(right, "b", "其他执行")
	waitRun(t, b, right, "waiting")
	if items := must(cards(b.db, p.ID, false)); len(items) != 0 {
		t.Fatal("跨执行汇合", items)
	}
	must(b.Stop(right))
	answer(left, "b", "B1")
	waitRun(t, b, left, "waiting")
	answer(left, "b", "B2")
	waitRun(t, b, left, "completed")
	cards := must(cards(b.db, p.ID, false))
	if len(cards) != 2 || cards[0].Title != "A1" || cards[0].Content != "B1" || cards[1].Title != "A2" || cards[1].Content != "B2" {
		t.Fatal(cards)
	}
}

func TestRetryFailedBranchKeepsRunningGraphButReadsLiveVariable(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op, h := operationGraph(t, b, p.ID, "多路检查", `{"format":1,
 "variables":[{"id":"reviewer","name":"审查助手","type":"agent","initial":{"provider":"claude","model":"模型甲","instructions":"","skillIds":[],"mcpIds":[]}}],
 "nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"fork","kind":"fork","config":{"outputs":["a","b"]}},
 {"id":"start","kind":"ui.show","inputs":{"text":{"default":"先完成这一路"}}},
 {"id":"reviewer","kind":"variable.get","config":{"variableId":"reviewer"}},
 {"id":"prompt","kind":"constant","config":{"type":"text","value":"第一版"}},
 {"id":"work","kind":"agent.call"},
 {"id":"join","kind":"join","config":{"count":2}},
 {"id":"finish","kind":"ui.show"}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["fork","in"]},
 {"kind":"exec","from":["fork","a"],"to":["start","in"]},
 {"kind":"exec","from":["start","next"],"to":["join","in0"]},
 {"kind":"exec","from":["fork","b"],"to":["work","in"]},
 {"kind":"data","from":["reviewer","value"],"to":["work","agent"]},
 {"kind":"data","from":["prompt","value"],"to":["work","prompt"]},
 {"kind":"exec","from":["work","next"],"to":["join","in1"]},
 {"kind":"exec","from":["join","next"],"to":["finish","in"]},
 {"kind":"data","from":["work","raw"],"to":["finish","text"]}]}
 `)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	first := runner.next(t)
	if first.Prompt != "第一版" || first.Model != "模型甲" {
		t.Fatal(first.Request)
	}
	first.fail()
	awaitStep(t, b, id, "work", "failed")
	awaitStep(t, b, id, "join", "waiting")
	next := must(b.Revision(h.ID, 1)).Graph
	for _, n := range next.Nodes {
		if n.ID == "prompt" {
			n.Config["value"] = "第二版"
		}
	}
	pending := must(b.SaveBlueprint(h.ID, h.SavedVersion, next))
	if pending.ActiveVersion != 1 || pending.SavedVersion != 2 || pending.ActiveRuns != 1 {
		t.Fatal(pending)
	}
	must(b.SetVariable(h.ID, "reviewer", []string{"model"}, "模型乙", false))
	if retry := must(b.Retry(id, "branch")); retry.ID != id || retry.Version != 1 {
		t.Fatal(retry)
	}
	retry := runner.next(t)
	if retry.Prompt != "第一版" || retry.Model != "模型乙" {
		t.Fatal("重试混用了待生效的常量或旧变量", retry.Request)
	}
	retry.summary("已通过")
	waitRun(t, b, id, "completed")
	steps := must(b.RunDetail(id))["steps"].([]Step)
	counts := map[string]int{}
	for _, s := range steps {
		counts[s.NodeID]++
	}
	if counts["work"] != 2 || counts["start"] != 1 || counts["finish"] != 1 {
		t.Fatal(counts)
	}
	id = must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	current := runner.next(t)
	if current.Prompt != "第二版" || current.Model != "模型乙" {
		t.Fatal("新版本没有保留实时值", current.Request)
	}
	current.summary("已通过")
	waitRun(t, b, id, "completed")
}

func TestNestedAgentUpdatesAreIndependentOfBranchOrder(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	settings := must(b.SaveType(p.ID, "", bp.TypeDef{Name: "审查设置", Kind: "struct", Fields: []bp.Field{
		{ID: "label", Name: "用途", Type: "text"}, {ID: "reviewer", Name: "审查代理", Type: "agent"},
	}}))
	initial := object{"label": "登录页面", "reviewer": object{"provider": "claude", "model": "模型甲", "instructions": "核对流程", "skillIds": []any{"skill:orig"}, "mcpIds": []any{"mcp:orig"}}}
	h := must(b.CreateBlueprint(p.ID, "嵌套配置", false, bp.Graph{Format: 1, Variables: []bp.Variable{{ID: "settings", Name: "设置", Type: "struct:" + settings.ID, Initial: initial}}}))
	for _, order := range [][]string{{"model", "skillIds"}, {"skillIds", "model"}} {
		must(b.SetVariable(h.ID, "settings", nil, nil, true))
		var snapshots []VariableValue
		for _, key := range order {
			value := object{"model": "模型乙", "skillIds": []any{}}[key]
			snapshots = append(snapshots, must(b.SetVariable(h.ID, "settings", []string{"reviewer", key}, value, false)))
		}
		final := snapshots[1].Value.(object)
		v := final["reviewer"].(object)
		if final["label"] != "登录页面" || v["model"] != "模型乙" || len(v["skillIds"].([]any)) != 0 || v["mcpIds"].([]any)[0] != "mcp:orig" || v["instructions"] != "核对流程" {
			t.Fatal(final)
		}
		original := initial["reviewer"].(object)
		other := order[1]
		if encode(snapshots[0].Value.(object)["reviewer"].(object)[other]) != encode(original[other]) {
			t.Fatal("已输出的属性被另一次写入覆盖")
		}
	}
}

func TestTaskChoiceAndVariablePreserveSnapshotsUntilExplicitEdit(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	a := must(b.ChangeTask(p.ID, 0, object{"title": "甲", "status": "done"}, false)).Task
	bTask := must(b.ChangeTask(p.ID, 0, object{"title": "乙", "content": "初稿", "status": "done"}, false)).Task
	op, h := operationGraph(t, b, p.ID, "先改副本", `{"format":1,
 "variables":[{"id":"copy","name":"任务副本","type":"task","initial":`+encode(a)+`}],
 "nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"board","kind":"board.list"},
 {"id":"many","kind":"ui.choose.multiple","config":{"itemType":"task"}},
 {"id":"one","kind":"ui.choose.single","config":{"itemType":"task"}},
 {"id":"load","kind":"variable.set","config":{"variableId":"copy"}},
 {"id":"rename","kind":"variable.setField","config":{"variableId":"copy","path":["title"]},"inputs":{"value":{"default":"新标题"}}},
 {"id":"check","kind":"ui.input","config":{"fields":[{"id":"memo","name":"备注","type":"text","rule":{"optional":true}}]}},
 {"id":"title","kind":"field","config":{"of":"task","path":["title"]}},
 {"id":"edit","kind":"task.edit"}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["many","in"]},
 {"kind":"data","from":["board","value"],"to":["many","items"]},
 {"kind":"exec","from":["many","next"],"to":["one","in"]},
 {"kind":"data","from":["many","selected"],"to":["one","items"]},
 {"kind":"exec","from":["one","next"],"to":["load","in"]},
 {"kind":"data","from":["one","selected"],"to":["load","value"]},
 {"kind":"exec","from":["load","next"],"to":["rename","in"]},
 {"kind":"exec","from":["rename","next"],"to":["check","in"]},
 {"kind":"exec","from":["check","next"],"to":["edit","in"]},
 {"kind":"data","from":["rename","value"],"to":["title","value"]},
 {"kind":"data","from":["title","value"],"to":["edit","title"]},
 {"kind":"data","from":["one","selected"],"to":["edit","task"]}]}
 `)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	request := func() object { waitRun(t, b, id, "waiting"); return must(b.Requests(p.ID, 0, id, false))[0] }
	multi := request()
	must(b.ChangeTask("", bTask.ID, object{"content": "手工改过"}, false))
	must(b.Answer(multi["id"].(string), Answer{Action: "submit", Indices: []int{1, 0}}))
	single := request()
	choices := single["items"].([]any)
	if len(choices) != 2 || choices[1].(object)["content"] != "初稿" {
		t.Fatal(choices)
	}
	must(b.Answer(single["id"].(string), Answer{Action: "submit", Indices: []int{1}}))
	check := request()
	v := must(b.Variables(h.ID))[0].Value.(object)
	if numberID(v["id"]) != bTask.ID || v["title"] != "新标题" || v["content"] != "初稿" {
		t.Fatal(v)
	}
	if got := must(b.Task(bTask.ID)); got.Title != "乙" || got.Content != "手工改过" {
		t.Fatal("副本赋值不应写回看板", got)
	}
	if _, err := b.SetVariable(h.ID, "copy", []string{"id"}, float64(a.ID), false); err == nil {
		t.Fatal("任务编号只能读取")
	}
	must(b.SetVariable(h.ID, "copy", []string{"title"}, "后来的标题", false))
	must(b.Answer(check["id"].(string), Answer{Action: "submit", Values: object{}}))
	waitRun(t, b, id, "completed")
	if got := must(b.Task(bTask.ID)); got.Title != "新标题" || got.Content != "手工改过" {
		t.Fatal("编辑应读取赋值结果，只更新明确指定的字段", got)
	}
	events := must(b.RunDetail(id))["childEventIds"].([]string)
	if len(events) != 1 || must(b.Event(events[0]))["event"].(object)["kind"] != "task.edited" {
		t.Fatal(events)
	}
}

// 同一条执行线分别使用常量、赋值动作输出和实时变量，三者的取值时机不同。
func TestAgentInputsKeepVersionAndAssignmentSnapshots(t *testing.T) {
	b, runner := openBoard(t, 1)
	pr := sampleProject(t, b)
	op, h := operationGraph(t, b, pr.ID, "审查模型", `{"format":1,
 "variables":[{"id":"v","name":"审查代理","type":"agent","initial":{"provider":"claude","model":"","instructions":"","mcpIds":[],"skillIds":[]}}],
 "nodes":[{"id":"entry","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"base","kind":"constant","config":{"type":"agent","value":{"provider":"claude","model":"基础","instructions":"保留指令","mcpIds":[],"skillIds":[]}}},
 {"id":"set","kind":"variable.set","config":{"variableId":"v"}},
 {"id":"patch","kind":"variable.setField","config":{"variableId":"v","path":["model"]},"inputs":{"value":{"default":"甲"}}},
 {"id":"current","kind":"variable.get","config":{"variableId":"v"}},
 {"id":"first","kind":"agent.call"},{"id":"second","kind":"agent.call"},{"id":"snapshot","kind":"agent.call"},{"id":"live","kind":"agent.call"}],
 "edges":[{"kind":"exec","from":["entry","next"],"to":["set","in"]},
 {"kind":"exec","from":["set","next"],"to":["patch","in"]},
 {"kind":"exec","from":["patch","next"],"to":["first","in"]},
 {"kind":"exec","from":["first","next"],"to":["second","in"]},
 {"kind":"exec","from":["second","next"],"to":["snapshot","in"]},
 {"kind":"exec","from":["snapshot","next"],"to":["live","in"]},
 {"kind":"data","from":["base","value"],"to":["set","value"]},
 {"kind":"data","from":["base","value"],"to":["first","agent"]},
 {"kind":"data","from":["base","value"],"to":["second","agent"]},
 {"kind":"data","from":["patch","value"],"to":["snapshot","agent"]},
 {"kind":"data","from":["current","value"],"to":["live","agent"]}]}
`)
	for version, model := range []string{"基础", "新版"} {
		rid := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
		first := runner.next(t)
		if first.Model != model {
			t.Fatal(first.Request)
		}
		if version == 0 {
			next := must(b.Revision(h.ID, 1)).Graph
			next.Nodes[1].Config["value"].(object)["model"] = "新版"
			must(b.SaveBlueprint(h.ID, h.SavedVersion, next))
			next.Nodes[1].Config["value"].(object)["model"] = "保存后继续编辑"
		}
		must(b.SetVariable(h.ID, "v", []string{"model"}, "乙", false))
		first.summary("继续")
		for _, want := range []string{model, "甲", "乙"} {
			call := runner.next(t)
			if call.Model != want || !strings.Contains(call.Prompt, "保留指令") {
				t.Fatalf("第 %d 版应取 %s 并保留指令，实际为 %+v", version+1, want, call.Request)
			}
			call.summary("已审查")
		}
		if r := waitRun(t, b, rid, "completed"); r.Version != version+1 {
			t.Fatal(r)
		}
	}
}

func TestAssignAgentProvider(t *testing.T) {
	p := &bp.Plan{Catalog: bp.Catalog{Types: []bp.TypeDef{{
		ID: "team", Kind: "struct", Fields: []bp.Field{{ID: "member", Type: "agent"}, {ID: "provider", Type: "enum:provider"}},
	}}}}
	member := object{"provider": "codex", "model": "main", "supplierId": "gateway", "launchId": "work", "modelOptions": object{"reasoningEffort": "max"}}
	team := object{"member": member, "provider": "codex", "modelOptions": "保留", "launchId": "team"}
	v := bp.Variable{Type: "struct:team"}
	changed := must(assignValue(p, v, team, []string{"member", "provider"}, "claude")).(object)["member"].(object)
	if changed["provider"] != "claude" || changed["modelOptions"] != nil || changed["launchId"] != nil ||
		changed["model"] != "main" || changed["supplierId"] != "gateway" {
		t.Fatal(changed)
	}
	same := must(assignValue(p, v, team, []string{"member", "provider"}, "codex")).(object)["member"].(object)
	custom := must(assignValue(p, v, team, []string{"provider"}, "claude")).(object)
	if same["modelOptions"] == nil || same["launchId"] != "work" || custom["modelOptions"] != "保留" || custom["launchId"] != "team" {
		t.Fatal(same, custom)
	}
	member["launchId"] = "native"
	native := must(assignValue(p, bp.Variable{Type: "agent"}, member, []string{"provider"}, "gemini")).(object)
	if native["launchId"] != "native" || native["modelOptions"] != nil || member["modelOptions"] == nil {
		t.Fatal(native, member)
	}
}

func TestParallelAgentPropertiesDistinguishMissingAndEmpty(t *testing.T) {
	b, _ := openBoard(t, 2)
	pr := sampleProject(t, b)
	op := must(b.SaveOperation(pr.ID, "", bp.Operation{Name: "修改审查代理", Target: "project", Params: []bp.Field{
		{ID: "skills", Name: "选择技能", Type: "text[]", Rule: object{"optional": true}},
	}}, false))
	var graph bp.Graph
	raw := `{"format":1,"variables":[{"id":"v","name":"审查代理","type":"agent","initial":{"provider":"claude","model":"旧模型","instructions":"核对结果","mcpIds":["服务"],"skillIds":["原有技能"]}}],
 "nodes":[{"id":"entry","kind":"event.operation.project","config":{"operationId":"` + op.ID + `"}},
 {"id":"fork","kind":"fork","config":{"outputs":["a","b"]}},
 {"id":"model","kind":"variable.setField","config":{"variableId":"v","path":["model"]},"inputs":{"value":{"default":"新模型"}}},
 {"id":"skills","kind":"variable.setField","config":{"variableId":"v","path":["skillIds"]}}],
 "edges":[{"kind":"exec","from":["entry","next"],"to":["fork","in"]},
 {"kind":"exec","from":["fork","a"],"to":["model","in"]},
 {"kind":"exec","from":["fork","b"],"to":["skills","in"]},
 {"kind":"data","from":["entry","skills"],"to":["skills","value"]}]}`
	if err := json.Unmarshal([]byte(raw), &graph); err != nil {
		t.Fatal(err)
	}
	h := must(b.CreateBlueprint(pr.ID, "设置代理", true, graph))
	for i, args := range []object{{}, {"skills": []any{}}} {
		must(b.SetVariable(h.ID, "v", nil, nil, true))
		waitRun(t, b, must(b.Trigger(op.ID, TriggerInput{Args: args})).RunIDs[0], "completed")
		got := must(b.Variables(h.ID))[0].Value.(object)
		if got["model"] != "新模型" || got["instructions"] != "核对结果" || encode(got["mcpIds"]) != `["服务"]` || len(got["skillIds"].([]any)) != 1-i {
			t.Fatal(args, got)
		}
	}
}
