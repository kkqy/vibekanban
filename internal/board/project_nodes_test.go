package board

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/kkqy/vibekanban/internal/modules"
	"github.com/kkqy/vibekanban/internal/modules/command"
	files "github.com/kkqy/vibekanban/internal/modules/filesystem/service"
	nm "github.com/kkqy/vibekanban/internal/nodemodule"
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
	fs := files.Bindings()
	write := func(kind string, in object) {
		t.Helper()
		var request object
		out, _, d := fs.Invoke(ctx, &modhost.Action{
			Project: modhost.Project{Path: dir}, Node: bp.Node{Kind: kind}, Inputs: bp.Evaluation{Values: in},
			Begin: func(record object) error {
				request = record["requested"].(object)
				return nil
			},
		})
		if d != nil || request["path"] != in["path"] || out["bytes"] != len(in["text"].(string)) {
			t.Fatal(kind, request, out, d)
		}
	}
	file := "说明/开发 记录.txt"
	in := object{"path": file, "text": "第 1 行\n"}
	write("file.write", in)
	run("add", file)
	run("-c", "user.name=blueprint", "-c", "user.email=test@example.invalid", "commit", "-m", "第一版")
	in["text"] = "Agent 第二行\n"
	write("file.append", in)
	run("add", file)
	in["text"] = "第三行\n"
	write("file.append", in)
	write("file.write", object{"path": "根目录.md", "text": "不匹配"})
	read := func(kind string, args object) any {
		return must(fs.Read(ctx, modhost.Project{Path: dir}, bp.Node{Kind: kind}, args))
	}
	if read("file.read", in) != "第 1 行\nAgent 第二行\n第三行\n" || read("file.exists", object{"path": "不存在"}) != false {
		t.Fatal("写入、追加或文件判断有误")
	}
	args := object{"pattern": "*.txt", "recursive": true, "query": "AGENT", "caseSensitive": false}
	if !reflect.DeepEqual(read("file.search.content", args), []any{file}) {
		t.Fatal("按内容搜索未找到中文路径")
	}
	args["query"] = "记录"
	if !reflect.DeepEqual(read("file.search.name", args), []any{file}) {
		t.Fatal("按名称搜索未找到中文路径")
	}
	args["recursive"] = false
	if !reflect.DeepEqual(read("file.list", args), []any{}) {
		t.Fatal("非递归列表包含了子目录")
	}
	queryGit := func(kind string, inputs object) (object, error) {
		_, node := modules.Lookup(kind)
		return node.Execute(ctx, nm.Execution{Kind: kind, ProjectDir: dir, Inputs: inputs})
	}
	status := must(queryGit("git.status", nil))
	if status["branch"] != "main" || !reflect.DeepEqual(status["staged"], []any{file}) || !reflect.DeepEqual(status["unstaged"], []any{file}) || !reflect.DeepEqual(status["untracked"], []any{"根目录.md"}) {
		t.Fatal(status)
	}
	diff := func(kind string, args object) string { return bp.Text(must(queryGit(kind, args))["diff"]) }
	staged, working := diff("git.diff.staged", nil), diff("git.diff.working", nil)
	if !strings.Contains(staged, "+Agent 第二行") || strings.Contains(staged, "+第三行") ||
		!strings.Contains(working, "+第三行") || strings.Contains(working, "+Agent 第二行") {
		t.Fatal("暂存和工作区差异未区分")
	}
	run("-c", "user.name=张 三", "-c", "user.email=test@example.invalid", "commit", "-m", "第二版 更新")
	if !strings.Contains(diff("git.diff.versions", object{"from": "HEAD~1", "to": "HEAD"}), "+Agent 第二行") {
		t.Fatal("缺少历史差异")
	}
	if _, err := queryGit("git.diff.versions", object{"from": "HEAD"}); err == nil {
		t.Fatal("结束版本缺失时不应改为比较工作区")
	}
	log := must(queryGit("git.log", object{"count": float64(1), "path": file}))
	summary := strings.TrimSuffix(string(must(git(ctx, dir, "", "log", "-1", "--format=%h %as %an %s"))), "\n")
	if log["text"] != summary || !reflect.DeepEqual(log["entries"], []any{summary}) {
		t.Fatal(log)
	}
	commits := log["commits"].([]any)
	if len(commits) != 1 {
		t.Fatal(commits)
	}
	head := strings.TrimSpace(string(must(git(ctx, dir, "", "rev-parse", "HEAD"))))
	commit := commits[0].(object)
	if commit["hash"] != head || commit["author"] != "张 三" || commit["subject"] != "第二版 更新" ||
		summary != bp.Text(commit["shortHash"])+" "+bp.Text(commit["date"])+" 张 三 第二版 更新" {
		t.Fatal(log)
	}
	empty := must(queryGit("git.log", object{"count": float64(1), "path": "根目录.md"}))
	if empty["text"] != "" || len(empty["entries"].([]any)) != 0 || len(empty["commits"].([]any)) != 0 {
		t.Fatal("未提交的路径不应返回项目的提交记录", empty)
	}
}

func TestProjectCommandSeparatesExitAndInvocationErrors(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	if err := os.Mkdir(filepath.Join(p.Path, "服务"), 0755); err != nil {
		t.Fatal(err)
	}
	commands := []ProjectCommand{
		{ID: "version", Name: "版本", Program: os.Args[0], Args: []string{"-test.run=^$"}, Directory: "服务", Timeout: 30},
		{ID: "invalid", Name: "参数错误", Program: os.Args[0], Args: []string{"-no-such-option"}},
		{ID: "missing", Name: "程序不存在", Program: "./vibekanban-missing-command"},
	}
	must(b.SaveProject(p.ID, object{"commands": commands}))
	op, _ := operationGraph(t, b, p.ID, "执行项目验证", `{"format":1,"nodes":[
	{"id":"start","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
	{"id":"ok","kind":"project.command","config":{"commandId":"version"}},
	{"id":"bad","kind":"project.command","config":{"commandId":"invalid"}},
	{"id":"fail","kind":"project.command","config":{"commandId":"missing"}},
	{"id":"show","kind":"ui.show"}],"edges":[
	{"kind":"exec","from":["start","next"],"to":["ok","in"]},
	{"kind":"exec","from":["ok","next"],"to":["bad","in"]},
	{"kind":"exec","from":["bad","notPassed"],"to":["fail","in"]},
	{"kind":"exec","from":["fail","fail"],"to":["show","in"]},
	{"kind":"data","from":["bad","stderr"],"to":["show","text"]}] }`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	waitRun(t, b, id, "completed")
	var output string
	if err := b.db.QueryRow("SELECT outputs_json FROM steps WHERE run_id=? AND node_id='show'", id).Scan(&output); err != nil || !strings.Contains(output, "no-such-option") {
		t.Fatal(output, err)
	}
	var directory, commandID string
	var timeout int
	if err := b.db.QueryRow(`SELECT call_json->>'$.requested.directory',call_json->>'$.requested.command.id',call_json->>'$.requested.timeout'
		FROM steps WHERE run_id=? AND node_id='ok'`, id).Scan(&directory, &commandID, &timeout); err != nil || directory != filepath.Join(p.Path, "服务") || commandID != "version" || timeout != 30 {
		t.Fatal("调用记录不完整", directory, commandID, timeout, err)
	}
	// 通过接口替换命令列表时，新命令省略的字段不能继承同一位置的旧值。
	updated := must(b.SaveProject(p.ID, object{"commands": []object{{"name": "编译", "program": "go"}}}))
	cmd := updated.Commands[0]
	if cmd.ID == "" || cmd.ID == "version" || cmd.Directory != "" || len(cmd.Args) != 0 {
		t.Fatalf("新命令仍带有旧配置 %v", cmd)
	}
}

func TestDisabledCommandModuleKeepsProjectSettingsAndBackups(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	commands := []ProjectCommand{{ID: "check", Name: "测试", Program: "go", Args: []string{"test", "./..."}}}
	must(b.SaveProject(p.ID, object{"commands": commands}))
	must(b.SaveModule(command.ID, false, nil))
	if _, err := b.SaveProject(p.ID, object{"commands": []ProjectCommand{{Name: "替换", Program: "npm"}}}); !errors.Is(err, ErrModuleDisabled) {
		t.Fatal("停用后仍可修改项目命令", err)
	}
	updated := must(b.SaveProject(p.ID, object{"description": "更新说明", "commands": []ProjectCommand{}}))
	if updated.Description != "更新说明" || !reflect.DeepEqual(updated.Commands, commands) {
		t.Fatal("保存项目设置时丢失命令或说明", updated)
	}
	if _, err := b.CreateVerification(p.ID, VerificationTemplate{Name: "测试验收", CommandID: "check"}); !errors.Is(err, ErrModuleDisabled) {
		t.Fatal("停用后仍可创建验收模板", err)
	}
	backup := must(b.ExportProject(p.ID))
	restored := must(b.RestoreProject(t.Context(), RestoreInput{Backup: backup}))
	must(b.SaveModule(command.ID, true, nil))
	if got := must(b.Project(restored.ID)); !reflect.DeepEqual(got.Commands, commands) {
		t.Fatal("停用期间备份恢复丢失项目命令", got)
	}
}

func TestTaskAddedAndDeletedSnapshots(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	for _, h := range must(b.Blueprints(p.ID)) {
		must(b.UpdateBlueprint(h.ID, nil, new(false)))
	}
	must(b.CreateBlueprint(p.ID, "任务快照", true, bp.Graph{Format: 1, Nodes: []bp.Node{
		{ID: "added", Kind: "event.task.added", Config: object{"status": "done"}},
		{ID: "otherAdd", Kind: "event.task.added", Config: object{"status": "todo"}},
		{ID: "deleted", Kind: "event.task.deleted", Config: object{"beforeStatus": "done"}},
		{ID: "otherDelete", Kind: "event.task.deleted", Config: object{"beforeStatus": "doing"}},
	}}))
	add := must(b.ChangeTask(p.ID, 0, object{"title": "已完成任务", "status": "done"}, false))
	del := must(b.ChangeTask("", add.Task.ID, nil, true))
	for _, tc := range []struct {
		mutation   Mutation
		entry, pin string
	}{{add, "added", "after"}, {del, "deleted", "before"}} {
		if len(tc.mutation.Events) != 1 || len(tc.mutation.Events[0].RunIDs) != 1 {
			t.Fatal("入口或状态筛选不匹配", tc.entry, tc.mutation.Events)
		}
		id := tc.mutation.Events[0].RunIDs[0]
		run := waitRun(t, b, id, "completed")
		step := must(b.RunDetail(id))["steps"].([]Step)[0]
		out := bp.Decode[object](must(b.StepDetail(id, step.ID))["outputs"])
		if run.EntryID != tc.entry || len(out) != 2 || out["source"] != "user" || !reflect.DeepEqual(out[tc.pin], bp.Decode[object](add.Task)) {
			t.Fatal("事件入口应只输出来源和对应的任务快照", run.EntryID, out)
		}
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
	{"id":"matched","kind":"event.task.status","config":{"source":"user","beforeStatus":"done","status":"doing"},"expand":[{"id":"title","port":"after","path":["title"]}]},
	{"id":"emit","kind":"operation.emit.task","config":{"operationId":"OPERATION"}}],
	"edges":[
	{"kind":"exec","from":["matched","next"],"to":["emit","in"]},
	{"kind":"data","from":["matched","after"],"to":["emit","task"]},
	{"kind":"data","from":["matched","title"],"to":["emit","note"]}]}`,
		`{"format":1,"nodes":[
	{"id":"received","kind":"event.operation.task","config":{"operationId":"OPERATION"}},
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
	task := must(b.ChangeTask(pr.ID, 0, object{"title": "旧卡片"}, false))
	runner.next(t).outputs(`{"complete":true,"report":"已实现"}`)
	waitRun(t, b, task.Events[0].RunIDs[0], "completed")
	graphs := must(b.Blueprints(pr.ID))
	// 还原 v1 结构，保留真实任务、图和已完成的执行。
	downgradeTestBoard(t, b, `DROP TABLE agent_defaults;
	DROP TABLE suppliers;
	DROP TABLE agent_launches;
	DROP INDEX steps_wake;
	ALTER TABLE steps DROP COLUMN wake_at;
	ALTER TABLE projects DROP COLUMN commands_json;
	PRAGMA user_version=1;`)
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
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"limited","kind":"agent.call","inputs":{"directory":{"default":"应用"},"timeout":{"default":1}}},
 {"id":"fallback","kind":"agent.call"}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["limited","in"]},
 {"kind":"exec","from":["limited","fail"],"to":["fallback","in"]},
 {"kind":"data","from":["limited","error"],"to":["fallback","prompt"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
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
