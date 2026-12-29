package board

import (
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestProjectFilesAndGitQueries(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("当前环境没有 Git")
	}
	dir := t.TempDir()
	ctx := t.Context()
	run := func(args ...string) {
		t.Helper()
		if _, err := git(ctx, dir, "", args...); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-b", "main")
	file := "说明/开发 记录.txt"
	in := object{"path": file, "text": "第 1 行\n"}
	must(writeFile(dir, false, in))
	run("add", file)
	run("-c", "user.name=blueprint", "-c", "user.email=test@example.invalid", "commit", "-m", "第一版")
	in["text"] = "Agent 第二行\n"
	must(writeFile(dir, true, in))
	run("add", file)
	in["text"] = "第三行\n"
	must(writeFile(dir, true, in))
	must(writeFile(dir, false, object{"path": "根目录.md", "text": "不匹配"}))
	read := func(kind, by string, args object) any {
		return must(readFiles(ctx, dir, bp.Node{Kind: kind, Config: object{"by": by}}, args))
	}
	if read("file.read", "", in) != "第 1 行\nAgent 第二行\n第三行\n" || read("file.exists", "", object{"path": "不存在"}) != false {
		t.Fatal("写入、追加或文件判断有误")
	}
	args := object{"pattern": "*.txt", "recursive": true, "query": "AGENT", "caseSensitive": false}
	if !reflect.DeepEqual(read("file.search", "content", args), []any{file}) {
		t.Fatal("按内容搜索未找到中文路径")
	}
	args["query"] = "记录"
	if !reflect.DeepEqual(read("file.search", "name", args), []any{file}) {
		t.Fatal("按名称搜索未找到中文路径")
	}
	args["recursive"] = false
	if !reflect.DeepEqual(read("file.list", "", args), []any{}) {
		t.Fatal("非递归列表包含了子目录")
	}
	status := must(queryGit(ctx, dir, "git.status", nil))
	if status["branch"] != "main" || !reflect.DeepEqual(status["staged"], []string{file}) || !reflect.DeepEqual(status["unstaged"], []string{file}) || !reflect.DeepEqual(status["untracked"], []string{"根目录.md"}) {
		t.Fatal(status)
	}
	diff := func(args object) string { return bp.Text(must(queryGit(ctx, dir, "git.diff", args))["diff"]) }
	if strings.Contains(diff(object{"staged": true}), "+第三行") || !strings.Contains(diff(nil), "+第三行") {
		t.Fatal("暂存和工作区差异未区分")
	}
	run("-c", "user.name=blueprint", "-c", "user.email=test@example.invalid", "commit", "-m", "第二版")
	if !strings.Contains(diff(object{"from": "HEAD~1", "to": "HEAD"}), "+Agent 第二行") {
		t.Fatal("缺少历史差异")
	}
	log := must(queryGit(ctx, dir, "git.log", object{"count": 1}))
	if !strings.Contains(bp.Text(log["text"]), "第二版") || strings.Contains(bp.Text(log["text"]), "第一版") {
		t.Fatal(log)
	}
}

func TestProjectCommandSeparatesExitAndInvocationErrors(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	if err := os.Mkdir(filepath.Join(p.Path, "服务"), 0755); err != nil {
		t.Fatal(err)
	}
	commands := []ProjectCommand{
		{ID: "version", Name: "版本", Program: os.Args[0], Args: []string{"-test.run=^$"}, Directory: "服务"},
		{ID: "invalid", Name: "参数错误", Program: os.Args[0], Args: []string{"-no-such-option"}},
		{ID: "missing", Name: "程序不存在", Program: "./vibekanban-missing-command"},
	}
	must(b.SaveProject(p.ID, object{"commands": commands}))
	op, _ := operationGraph(t, b, p.ID, "执行项目验证", `{"format":1,"nodes":[
	{"id":"start","kind":"event.operation","config":{"operationId":"OPERATION"}},
	{"id":"ok","kind":"project.command","config":{"commandId":"version"}},
	{"id":"bad","kind":"project.command","config":{"commandId":"invalid"}},
	{"id":"fail","kind":"project.command","config":{"commandId":"missing"}},
	{"id":"show","kind":"ui.show"}],"edges":[
	{"kind":"exec","from":["start","next"],"to":["ok","in"]},
	{"kind":"exec","from":["ok","next"],"to":["bad","in"]},
	{"kind":"exec","from":["bad","notPassed"],"to":["fail","in"]},
	{"kind":"exec","from":["fail","fail"],"to":["show","in"]},
	{"kind":"data","from":["bad","stderr"],"to":["show","text"]}] }`)
	id := must(b.Trigger(op.ID, 0, nil)).RunIDs[0]
	waitRun(t, b, id, "completed")
	var output string
	if err := b.db.QueryRow("SELECT outputs_json FROM steps WHERE run_id=? AND node_id='show'", id).Scan(&output); err != nil || !strings.Contains(output, "no-such-option") {
		t.Fatal(output, err)
	}
	// 通过接口替换命令列表时，新命令省略的字段不能继承同一位置的旧值。
	updated := must(b.SaveProject(p.ID, object{"commands": []object{{"name": "编译", "program": "go"}}}))
	cmd := updated.Commands[0]
	if cmd.ID == "" || cmd.ID == "version" || cmd.Directory != "" || len(cmd.Args) != 0 {
		t.Fatalf("新命令仍带有旧配置 %v", cmd)
	}
}

func TestTaskFilterDispatchAndScopedResults(t *testing.T) {
	b, _ := openBoard(t, 1)
	pr := sampleProject(t, b)
	first := must(b.ChangeTask(pr.ID, 0, object{"title": "第一项", "content": "原文", "status": "done"}, false)).Task
	second := must(b.ChangeTask(pr.ID, 0, object{"title": "第二项", "status": "done"}, false)).Task
	op := must(b.SaveOperation(pr.ID, "", bp.Operation{Name: "补充说明", Target: "task", Params: []bp.Field{{ID: "note", Name: "说明", Type: "text", Rule: object{"optional": true}}}}, false))
	var g bp.Graph
	for _, src := range []string{
		`{"format":1,"nodes":[
	{"id":"matched","kind":"event.task","config":{"event":"task.status","source":"user","beforeStatus":"done","status":"doing"},"expand":[{"id":"title","port":"after","path":["title"]}]},
	{"id":"emit","kind":"operation.emit","config":{"operationId":"OPERATION"}}],
	"edges":[
	{"kind":"exec","from":["matched","next"],"to":["emit","in"]},
	{"kind":"data","from":["matched","after"],"to":["emit","task"]},
	{"kind":"data","from":["matched","title"],"to":["emit","note"]}]}`,
		`{"format":1,"nodes":[
	{"id":"received","kind":"event.operation","config":{"operationId":"OPERATION"}},
	{"id":"note","kind":"task.note","inputs":{"files":{"default":["说明.txt"]}}},
	{"id":"other","kind":"task.note","inputs":{"task":{"default":{"resolve":"task","taskId":OTHER}},"text":{"default":"另一项的记录"}}},
	{"id":"results","kind":"task.results"},
	{"id":"logs","kind":"task.history"},
	{"id":"inspect","kind":"debug.log","config":{"type":"struct:taskResult[]"}},
	{"id":"history","kind":"debug.log","config":{"type":"struct:taskRun[]"}},
	{"id":"info","kind":"run.info","expand":[{"id":"origin","port":"value","path":["source"]}]},
	{"id":"origin","kind":"debug.log","config":{"type":"enum:source"}}],
	"edges":[
	{"kind":"exec","from":["received","next"],"to":["note","in"]},
	{"kind":"data","from":["received","task"],"to":["note","task"]},
	{"kind":"data","from":["received","note"],"to":["note","text"]},
	{"kind":"exec","from":["note","next"],"to":["other","in"]},
	{"kind":"exec","from":["other","next"],"to":["inspect","in"]},
	{"kind":"data","from":["received","task"],"to":["results","task"]},
	{"kind":"data","from":["results","value"],"to":["inspect","value"]},
	{"kind":"exec","from":["inspect","next"],"to":["history","in"]},
	{"kind":"data","from":["received","task"],"to":["logs","task"]},
	{"kind":"data","from":["logs","value"],"to":["history","value"]},
	{"kind":"exec","from":["history","next"],"to":["origin","in"]},
	{"kind":"data","from":["info","origin"],"to":["origin","value"]}]}`,
	} {
		src = strings.NewReplacer("OPERATION", op.ID, "OTHER", encode(second.ID)).Replace(src)
		g = bp.Graph{}
		if err := json.Unmarshal([]byte(src), &g); err != nil {
			t.Fatal(err)
		}
		must(b.CreateBlueprint(pr.ID, g.Nodes[0].ID, true, g))
	}
	for _, status := range []string{"todo", "doing", "done"} {
		m := must(b.ChangeTask(pr.ID, first.ID, object{"status": status}, false))
		if len(m.Events[0].RunIDs) != 0 {
			t.Fatal("状态过滤未生效", m)
		}
	}
	m := must(b.ChangeTask(pr.ID, first.ID, object{"status": "doing"}, false))
	id := m.Events[0].RunIDs[0]
	waitRun(t, b, id, "completed")
	child := must(b.RunDetail(id))["childEventIds"].([]string)[0]
	r := must(b.Event(child))["runs"].([]Run)[0]
	waitRun(t, b, r.ID, "completed")
	if must(b.Task(first.ID)).Content != "原文" || len(must(b.taskResults(first.ID))) != 1 || len(must(b.taskResults(second.ID))) != 1 {
		t.Fatal("改写了任务内容或记录被串到另一张卡片")
	}
	logs := must(collect(b.db, "SELECT message FROM run_logs l JOIN steps s ON s.id=l.step_id WHERE s.run_id=? ORDER BY l.id", scanString, r.ID))
	if len(logs) != 3 || !strings.Contains(logs[0], "说明.txt") || !strings.Contains(logs[0], "第一项") || strings.Contains(logs[0], "另一项") || !strings.Contains(logs[1], r.ID) || logs[2] != "blueprint" {
		t.Fatal(logs)
	}
}

func TestUpgradeFromVersionOneKeepsSavedGraphsAndCards(t *testing.T) {
	b, runner := openBoard(t, 1)
	pr := sampleProject(t, b)
	task := must(b.ChangeTask(pr.ID, 0, object{"title": "旧卡片", "status": "done"}, false))
	waitRun(t, b, task.Events[0].RunIDs[0], "completed")
	graphs := must(b.Blueprints(pr.ID))
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	// 只在本测试的临时库还原 v1 结构，保留真实任务、图和已完成的执行。
	db := must(sql.Open("sqlite", filepath.Join(b.dataDir, "board.db")))
	must(db.Exec(downgradeV5 + `DROP TABLE agent_defaults;
	DROP TABLE suppliers;
	DROP TABLE agent_launches;
	DROP INDEX steps_wake;
	ALTER TABLE steps DROP COLUMN wake_at;
	ALTER TABLE projects DROP COLUMN commands_json;
	PRAGMA user_version=1;`))
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		upgraded := must(Open(t.Context(), b.dataDir, runner))
		actual := must(upgraded.Project(pr.ID))
		if actual.Commands == nil || len(actual.Commands) != 0 || must(upgraded.Task(task.Task.ID)).Title != "旧卡片" || !reflect.DeepEqual(graphs, must(upgraded.Blueprints(pr.ID))) {
			t.Fatal("升级后模板或卡片被覆盖")
		}
		if len(must(upgraded.RunDetail(task.Events[0].RunIDs[0]))["steps"].([]Step)) == 0 {
			t.Fatal("历史执行丢失")
		}
		if err := upgraded.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAgentDirectoryAndTimeoutArePerCall(t *testing.T) {
	b, runner := openBoard(t, 1)
	pr := sampleProject(t, b)
	sub := filepath.Join(pr.Path, "应用")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}
	op, _ := operationGraph(t, b, pr.ID, "指定工作目录", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation","config":{"operationId":"OPERATION"}},
 {"id":"limited","kind":"agent.call","inputs":{"directory":{"default":"应用"},"timeout":{"default":1}}},
 {"id":"fallback","kind":"agent.call"}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["limited","in"]},
 {"kind":"exec","from":["limited","fail"],"to":["fallback","in"]},
 {"kind":"data","from":["limited","error"],"to":["fallback","prompt"]}]}`)
	id := must(b.Trigger(op.ID, 0, nil)).RunIDs[0]
	first := runner.next(t)
	if first.Dir != sub {
		t.Fatal(first.Dir)
	}
	first.respond("请确认是否继续")
	correction := runner.next(t)
	if correction.SessionID != first.nativeID || correction.deadline != first.deadline || correction.Dir != sub {
		t.Fatal("纠偏应沿用同一会话、工作目录和总时限", correction)
	}
	next := runner.next(t)
	if next.Dir != pr.Path || !strings.Contains(next.Prompt, "调用超过时限 1s") {
		t.Fatal(next.Request)
	}
	next.summary("收到")
	waitRun(t, b, id, "completed")
}
