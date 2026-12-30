package board

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
)

// 测试直接控制每次回复的时机，不依赖模型或固定的等待时间。
type invocation struct {
	agent.Request
	deadline time.Time
	nativeID string
	reply    chan agent.Result
}

func (c invocation) respond(text string) {
	c.reply <- agent.Result{Text: text, SessionID: c.nativeID}
}

func (c invocation) summary(text string) {
	c.respond(encode(object{"status": "completed", "reason": "", "summary": text, "outputs": nil}))
}

func (c invocation) outputs(raw string) {
	c.respond(`{"status":"completed","reason":"","summary":"已完成","outputs":` + raw + `}`)
}

func (c invocation) fail() {
	close(c.reply)
}

type controlledRunner chan invocation

func (r controlledRunner) Agents() []agent.Agent {
	return []agent.Agent{{ID: "claude", Available: true}, {ID: "codex", Available: true}}
}

func (r controlledRunner) Run(ctx context.Context, req agent.Request) (agent.Result, error) {
	deadline, _ := ctx.Deadline()
	call := invocation{Request: req, deadline: deadline, nativeID: req.SessionID, reply: make(chan agent.Result, 1)}
	if call.nativeID == "" {
		call.nativeID = uid()
	}
	select {
	case r <- call:
	case <-ctx.Done():
		return agent.Result{}, ctx.Err()
	}
	select {
	case result, ok := <-call.reply:
		if !ok {
			return agent.Result{}, errors.New("执行器报错")
		}
		return result, nil
	case <-ctx.Done():
		return agent.Result{}, ctx.Err()
	}
}

func (r controlledRunner) next(t *testing.T) invocation {
	t.Helper()
	select {
	case call := <-r:
		return call
	case <-time.After(5 * time.Second):
		t.Fatal("调度器未启动下一个代理")
		return invocation{}
	}
}

func testDataDir(t *testing.T, concurrency int) string {
	t.Helper()
	dir := t.TempDir()
	s := Settings{ProjectsDir: filepath.Join(dir, "projects"), ImportDir: dir, Concurrency: concurrency, Timeout: "1m"}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(encode(s)), 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func openBoard(t *testing.T, concurrency int) (*Board, controlledRunner) {
	t.Helper()
	runner := make(controlledRunner, 16)
	b, err := Open(t.Context(), testDataDir(t, concurrency), runner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	})
	return b, runner
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func sampleProject(t *testing.T, b *Board) Project {
	t.Helper()
	return must(b.SaveProject("", object{"name": "订单服务", "path": t.TempDir(), "description": "测试项目"}))
}
func waitRun(t *testing.T, b *Board, id, status string) Run {
	t.Helper()
	deadline := time.After(6 * time.Second)
	for {
		changed := b.Changed()
		r := must(runByID(b.db, id))
		if r.Status == status {
			return r
		}
		select {
		case <-changed:
		case <-deadline:
			steps := must(collect(b.db, stepSQL+" WHERE s.run_id=? ORDER BY s.id", scanStep, id))
			t.Fatalf("等待 %s，当前 %s %s", status, r.Status, encode(steps))
		}
	}
}

func TestDevelopmentGraphAndDisabledBoard(t *testing.T) {
	b, runner := openBoard(t, 1)
	pr := sampleProject(t, b)
	for _, c := range []struct {
		outputs, want string
		corrections   int
	}{
		{`{"complete":true,"report":"已实现"}`, "done", 0},
		{`{"complete":false,"report":"待确认"}`, "todo", 0},
		{`{"report":"缺少结论"}`, "todo", 2},
		{"", "todo", 0},
	} {
		m := must(b.ChangeTask(pr.ID, 0, object{"title": "导出订单", "content": "只导出选中项"}, false))
		call := runner.next(t)
		if call.Dir != pr.Path || !strings.Contains(call.Prompt, "导出订单") || !strings.Contains(call.Prompt, "只导出选中项") {
			t.Fatal(call.Request)
		}
		if got := must(b.Task(m.Task.ID)); got.Status != "doing" {
			t.Fatal(got)
		}
		if c.outputs == "" {
			call.fail()
		} else {
			call.outputs(c.outputs)
			for range c.corrections {
				runner.next(t).outputs(c.outputs)
			}
		}
		waitRun(t, b, m.Events[0].RunIDs[0], "completed")
		if got := must(b.Task(m.Task.ID)); got.Status != c.want || (got.CompletedAt != "") != (c.want == "done") {
			t.Fatal(got)
		}
	}
	for _, h := range must(b.Blueprints(pr.ID)) {
		must(b.UpdateBlueprint(h.ID, nil, new(false)))
	}
	m := must(b.ChangeTask(pr.ID, 0, object{"title": "手工处理"}, false))
	if len(m.Events[0].RunIDs) != 0 {
		t.Fatal(m)
	}
	id := m.Task.ID
	edit := func(patch object) Mutation { return must(b.ChangeTask("", id, patch, false)) }
	done := edit(object{"status": "done"})
	if done.Task.CompletedAt == "" || len(edit(object{"status": "done"}).Events) != 0 {
		t.Fatal("重复完成不应发事件")
	}
	archived := edit(object{"archived": true})
	if archived.Task.CompletedAt != done.Task.CompletedAt || archived.Task.ArchivedAt == "" {
		t.Fatal("归档影响完成时间")
	}
	if edit(object{"archived": false}).Task.Status != "done" || edit(object{"status": "todo"}).Task.CompletedAt != "" {
		t.Fatal("任务恢复或重新打开失败")
	}
	del := must(b.ChangeTask("", id, nil, true))
	e := must(scanEvent(b.db.QueryRow(eventSQL+" WHERE id=?", del.Events[0].EventID)))
	if e["before"] == nil || e["after"] != nil {
		t.Fatal(e)
	}
}

func TestReadSnapshotDuringWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "看板 数据 #1%")
	if runtime.GOOS != "windows" {
		dir += "?"
	}
	b := must(Open(t.Context(), dir, make(controlledRunner)))
	defer b.Close()
	if _, err := os.Stat(filepath.Join(dir, "board.db")); err != nil {
		t.Fatal(err)
	}
	p := sampleProject(t, b)
	if _, err := b.db.Exec("UPDATE projects SET description='不允许写入'"); err == nil {
		t.Fatal("只读连接允许修改数据")
	}
	snapshot := must(b.db.Begin())
	defer snapshot.Rollback()
	err := b.update(func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE projects SET description='已更新' WHERE id=?", p.ID); err != nil {
			return err
		}
		if must(project(snapshot, p.ID)).Description != p.Description {
			t.Fatal("读事务看到了未提交的修改")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if must(project(snapshot, p.ID)).Description != p.Description || must(b.Project(p.ID)).Description != "已更新" {
		t.Fatal("提交后已有快照应保持原值，新查询应读到最新值")
	}
}

func TestMigrateLegacyKeepsHistoryAndIdentity(t *testing.T) {
	dir := testDataDir(t, 1)
	db := must(sql.Open("sqlite", filepath.Join(dir, "board.db")))
	must(db.Exec(`CREATE TABLE tasks (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT NOT NULL);
 CREATE TABLE extensions(id TEXT PRIMARY KEY,body TEXT NOT NULL);
 CREATE TABLE events(id INTEGER PRIMARY KEY, task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,attempt INTEGER NOT NULL,at INTEGER NOT NULL,actor TEXT NOT NULL,kind TEXT NOT NULL,text TEXT NOT NULL);`))
	for i, status := range []string{"draft", "queued", "running", "review", "done", "failed", "stopped"} {
		v := object{"title": status, "description": "旧任务", "created": time.Now(), "updated": time.Now(), "status": status}
		must(db.Exec("INSERT INTO tasks(id,body) VALUES(?,?)", i+1, encode(v)))
	}
	must(db.Exec("INSERT INTO events VALUES(1,5,1,1000,'看板','status','已验收，任务完成')"))
	must(db.Exec("INSERT INTO tasks(id,body) VALUES(99,'{}'); DELETE FROM tasks WHERE id=99"))
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	runner := make(controlledRunner, 10)
	for range 2 {
		b := must(Open(t.Context(), dir, runner))
		projects := must(b.Projects())
		if len(projects) != 1 || len(must(b.Blueprints(projects[0].ID))) != 2 {
			t.Fatal("重复导入项目")
		}
		for i, status := range []string{"todo", "todo", "todo", "doing", "done", "todo", "todo"} {
			card := must(b.Task(int64(i + 1)))
			if card.Status != status || card.Content != "旧任务" || i == 4 && card.CompletedAt != stamp(1000) {
				t.Fatal(card)
			}
		}
		if len(must(b.legacyDetail(5))["events"].([]legacyEvent)) != 1 || len(runner) != 0 {
			t.Fatal("旧事件丢失或重新启动了调用")
		}
		var seq int
		if err := b.db.QueryRow("SELECT seq FROM sqlite_sequence WHERE name='cards'").Scan(&seq); err != nil || seq != 99 {
			t.Fatal(seq, err)
		}
		if err := b.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
func TestGitWorktreePreservesOriginalAndExportsNewFiles(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("本机没有安装 Git")
	}
	b, _ := openBoard(t, 2)
	project := filepath.Join(b.Settings().ProjectsDir, "sample")
	if err := os.MkdirAll(project, 0755); err != nil {
		t.Fatal(err)
	}
	run := func(dir string, args ...string) string {
		t.Helper()
		data, err := git(t.Context(), dir, "", args...)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	run(project, "init", "-q")
	if err := os.WriteFile(filepath.Join(project, "base.txt"), []byte("初始\n"), 0644); err != nil {
		t.Fatal(err)
	}
	run(project, "add", "base.txt")
	run(project, "-c", "user.name=测试", "-c", "user.email=qa@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "初始")

	firstDir := filepath.Join(b.dataDir, "worktree")
	base := strings.TrimSpace(run(project, "rev-parse", "HEAD"))
	run(project, "worktree", "add", "--detach", firstDir, base)
	done := LegacyTask{Workspace: firstDir, BaseCommit: base}
	for _, name := range []string{"base.txt", "新增.txt"} {
		if err := os.WriteFile(filepath.Join(firstDir, name), []byte("已修改\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	run(firstDir, "add", "base.txt")
	before := run(firstDir, "status", "--porcelain")
	files, err := b.Artifacts(t.Context(), done, false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(files.Files, "新增.txt") || !strings.Contains(files.Diff, "+已修改") {
		t.Fatal(files)
	}
	patch, err := b.Artifacts(t.Context(), done, true)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(b.dataDir, "check.patch")
	if err = os.WriteFile(path, []byte(patch.Diff), 0600); err != nil {
		t.Fatal(err)
	}
	run(project, "apply", "--check", path)
	if before != run(firstDir, "status", "--porcelain") || run(project, "status", "--porcelain") != "" {
		t.Fatal("检查改动不应改写原仓库、其他工作树或代理的暂存区")
	}
}

func TestViewChangesAreMergedPerConnection(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	q := must(b.SaveProject("", object{"name": "第二项目", "path": t.TempDir()}))
	first := must(b.Blueprints(p.ID))[0]
	second := must(b.Blueprints(q.ID))[0]
	fast, stopFast := b.Subscribe()
	defer stopFast()
	slow, stopSlow := b.Subscribe()
	defer stopSlow()
	fast()
	slow()

	must(b.UpdateBlueprint(first.ID, nil, new(false)))
	must(b.UpdateBlueprint(first.ID, new("重命名"), nil))
	if change, _ := fast(); change.Global || !slices.Equal(change.Projects, []string{p.ID}) {
		t.Fatal("同一项目应合并通知", change)
	}
	must(b.UpdateBlueprint(second.ID, nil, new(false)))
	if change, _ := slow(); change.Global || !slices.Equal(change.Projects, []string{p.ID, q.ID}) {
		t.Fatal("慢连接遗漏项目更新", change)
	}
	must(b.SaveSettings(b.Settings()))
	if change, _ := fast(); !change.Global {
		t.Fatal("全局设置应覆盖未读取的局部更新", change)
	}
}

func TestRollbackRemovesCardEventAndQueuedRun(t *testing.T) {
	b, runner := openBoard(t, 1)
	pr := sampleProject(t, b)
	abort := errors.New("模拟写入未提交")
	change := object{"title": "待提交的任务"}
	changed := b.Changed()
	err := b.updateProject(&pr.ID, func(tx *sql.Tx) error {
		m, err := b.changeTask(tx, pr.ID, 0, change, false, Origin{})
		if err != nil {
			return err
		}
		if len(m.Events) != 1 || len(m.Events[0].RunIDs) != 1 {
			t.Fatal(m)
		}
		return abort
	})
	if !errors.Is(err, abort) || changed != b.Changed() {
		t.Fatal(err)
	}
	var rows int
	if err := b.db.QueryRow(`SELECT (SELECT count(*) FROM cards)+(SELECT count(*) FROM trigger_events)
		+(SELECT count(*) FROM runs)+(SELECT count(*) FROM steps)`).Scan(&rows); err != nil || rows != 0 {
		t.Fatal("回滚后仍有卡片、事件或执行", rows, err)
	}
	m := must(b.ChangeTask(pr.ID, 0, change, false))
	runner.next(t).outputs(`{"complete":true,"report":"已完成"}`)
	waitRun(t, b, m.Events[0].RunIDs[0], "completed")
	if len(runner) != 0 || len(must(cards(b.db, pr.ID, false))) != 1 {
		t.Fatal("重新提交时重复创建任务或启动代理")
	}
}

// 先停止调度器，再从测试库移除 v6 及后续版本增加的结构。
func downgradeTestBoard(t *testing.T, b *Board, changes string) {
	t.Helper()
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	db := must(sql.Open("sqlite", filepath.Join(b.dataDir, "board.db")))
	defer db.Close()
	must(db.Exec(`DROP TABLE operation_calls;
DROP TABLE operation_grants;
DROP TABLE operation_access;
DROP TABLE external_apps;
ALTER TABLE operations DROP COLUMN outputs_json;
DROP TABLE artifacts;
DROP INDEX steps_live;
DROP INDEX events_parent_step;
DROP INDEX runs_retry;
DROP TABLE document_tasks;
DROP TABLE documents;
DROP TABLE document_versions;
DROP TABLE document_folders;
DROP INDEX events_root;
DROP INDEX steps_finished;
ALTER TABLE trigger_events DROP COLUMN root_id;
ALTER TABLE trigger_events DROP COLUMN depth;
ALTER TABLE cards DROP COLUMN content_version;
ALTER TABLE projects DROP COLUMN concurrency;
` + changes))
}

func TestTaskReorderDoesNotEmitEdit(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	first := must(b.ChangeTask(p.ID, 0, object{"title": "甲", "status": "done"}, false))
	second := must(b.ChangeTask(p.ID, 0, object{"title": "乙", "status": "done"}, false))
	if len(first.Events[0].RunIDs) != 0 || len(second.Events[0].RunIDs) != 0 {
		t.Fatal("直接添加已完成任务不应启动默认开发流程")
	}
	reordered := must(b.ChangeTask(p.ID, second.Task.ID, object{"beforeId": first.Task.ID}, false))
	if len(reordered.Events) != 0 || reordered.Task.ContentVersion != second.Task.ContentVersion || reordered.Task.Position != 0 || must(b.Task(first.Task.ID)).Position != 1 {
		t.Fatal("同列排序只改变顺序", reordered)
	}
	moved := must(b.ChangeTask(p.ID, second.Task.ID, object{"status": "doing", "beforeId": nil}, false))
	if len(moved.Events) != 1 || must(b.Event(moved.Events[0].EventID))["event"].(object)["kind"] != "task.status" {
		t.Fatal("跨列移动应只触发状态变化", moved.Events)
	}
}
