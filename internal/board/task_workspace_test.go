package board

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func workspaceProject(t *testing.T) (*Board, controlledRunner, Project) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("本机没有安装 Git")
	}
	b, r := openBoard(t, 2)
	p := sampleProject(t, b)
	for _, h := range must(b.Blueprints(p.ID)) {
		must(b.UpdateBlueprint(h.ID, nil, new(false)))
	}
	run := func(args ...string) {
		t.Helper()
		if _, err := git(t.Context(), p.Path, "", args...); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	run("config", "user.name", "测试")
	run("config", "user.email", "test@example.invalid")
	run("config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(p.Path, "base.txt"), []byte("初始\n"), 0644); err != nil {
		t.Fatal(err)
	}
	run("add", "base.txt")
	run("commit", "-m", "初始")
	return b, r, p
}

func TestTaskWorkspaceLocation(t *testing.T) {
	b, _, p := workspaceProject(t)
	task := must(b.ChangeTask(p.ID, 0, object{"title": "导出"}, false)).Task
	sub := filepath.Join(p.Path, "client")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}
	nested := must(b.SaveProject(p.ID, object{"path": sub}))
	if _, err := b.openWorkspace(t.Context(), nested, task.ID, ""); err == nil || !strings.Contains(err.Error(), "仓库根目录") {
		t.Fatal("不能把子目录项目扩大到整个仓库", err)
	}
	p = must(b.SaveProject(p.ID, object{"path": p.Path}))
	ws := must(b.openWorkspace(t.Context(), p, task.ID, ""))
	must(b.workGit(t.Context(), ws.Directory, "checkout", "-b", "other"))
	if _, err := b.openWorkspace(t.Context(), p, task.ID, ""); err == nil || !strings.Contains(err.Error(), ws.Branch) {
		t.Fatal("重新打开时应先提示恢复任务分支", err)
	}
}

func TestTaskWorkspaceReview(t *testing.T) {
	b, r, p := workspaceProject(t)
	must(b.SaveProject(p.ID, object{"commands": []ProjectCommand{{ID: "test", Name: "测试工作区", Program: "git", Args: []string{"-c", "alias.check=!git status --short && echo warning >&2", "check"}}}}))
	h, err := b.CreateVerification(p.ID, VerificationTemplate{Name: "隔离验收", CommandID: "test", Repairs: 2, Workspace: true})
	if err != nil {
		t.Fatal(err)
	}
	must(b.UpdateBlueprint(h.ID, nil, new(true)))
	a := must(b.ChangeTask(p.ID, 0, object{"title": "订单"}, false))
	dev := r.next(t)
	other := must(b.ChangeTask(p.ID, 0, object{"title": "另一张卡"}, false))
	parallel := r.next(t)
	if dev.Dir == p.Path || parallel.Dir == dev.Dir {
		t.Fatal(dev.Dir, parallel.Dir)
	}
	write := func(dir, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "order.txt"), []byte(text+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(dev.Dir, "初稿")
	write(parallel.Dir, "另一张卡")
	dev.summary("完成")
	review := r.next(t)
	if review.Dir != dev.Dir || !strings.Contains(review.Prompt, "order.txt") {
		t.Fatal(review.Dir, review.Prompt)
	}
	review.outputs(`{"passed":true,"report":"通过"}`)
	id := a.Events[0].RunIDs[0]
	revise := func(previous bool) {
		t.Helper()
		waitRun(t, b, id, "waiting")
		changes := must(b.WorkspaceChanges(t.Context(), a.Task.ID, previous))
		if !strings.Contains(changes["diff"].(string), "初稿") || strings.Contains(changes["diff"].(string), "另一张卡") {
			t.Fatal(changes)
		}
		if previous {
			if !strings.Contains(changes["diff"].(string), "-初稿\n+定稿") || changes["report"] != "复验通过" || changes["base"] != changes["previous"] {
				t.Fatal(changes)
			}
		} else if changes["untracked"] != "order.txt" || !strings.Contains(changes["tests"].(string), "?? order.txt") || !strings.Contains(changes["tests"].(string), "warning") {
			t.Fatal(changes)
		}
		must(b.Answer(changes["requestId"].(string), Answer{Action: "submit", Values: object{"decision": "revise", "feedback": "第 1 行改成定稿"}}))
	}
	waitRun(t, b, id, "waiting")
	reviewID := must(b.Requests("", 0, id, false))[0]["id"].(string)
	if _, err := b.Answer(reviewID, Answer{Action: "cancel"}); err == nil {
		t.Fatal("取消请求不能替代验收决定")
	}
	revise(false)
	fix := r.next(t)
	if fix.SessionID != dev.nativeID || fix.Dir != dev.Dir || !strings.Contains(fix.Prompt, "\n人工反馈\n第 1 行改成定稿") {
		t.Fatal(fix.Prompt)
	}
	write(fix.Dir, "定稿")
	fix.summary("完成")
	r.next(t).outputs(`{"passed":true,"report":"复验通过"}`)
	revise(true)
	r.next(t).summary("已是定稿，无需修改")
	r.next(t).outputs(`{"passed":true,"report":"确认无需修改"}`)
	waitRun(t, b, id, "waiting")
	unchanged := must(b.WorkspaceChanges(t.Context(), a.Task.ID, true))
	if unchanged["diff"] != "" || unchanged["commits"] != "" || unchanged["previous"] != unchanged["review"] {
		t.Fatal(unchanged)
	}
	// 合并不能沿用分支的压缩选项，否则只会暂存改动，任务却被标为已完成。
	must(b.workGit(t.Context(), p.Path, "config", "branch."+unchanged["target"].(string)+".mergeOptions", "--squash"))
	must(b.Answer(unchanged["requestId"].(string), Answer{Action: "submit", Values: object{"decision": "accept"}}))
	waitRun(t, b, id, "completed")
	must(b.workGit(t.Context(), p.Path, "merge-base", "--is-ancestor", unchanged["review"].(string), "HEAD"))
	if string(must(os.ReadFile(filepath.Join(p.Path, "order.txt")))) != "定稿\n" || must(b.Task(a.Task.ID)).Status != "done" {
		t.Fatal("未合并")
	}
	if err := b.RemoveWorkspace(t.Context(), a.Task.ID); err != nil {
		t.Fatal(err)
	}
	parallel.summary("完成")
	r.next(t).outputs(`{"passed":true,"report":"通过"}`)
	next := other.Events[0].RunIDs[0]
	waitRun(t, b, next, "waiting")
	changes := must(b.WorkspaceChanges(t.Context(), other.Task.ID, false))
	must(b.Answer(changes["requestId"].(string), Answer{Action: "submit", Values: object{"decision": "accept"}}))
	waitRun(t, b, next, "failed")
	if notes := must(b.taskResultValues(other.Task.ID)); len(notes) == 0 || !strings.Contains(notes[0].(object)["text"].(string), "解决冲突") {
		t.Fatal(notes)
	}
	if status := must(b.workGit(t.Context(), p.Path, "status", "--porcelain")); status != "" {
		t.Fatal("合并冲突应保持原目录干净", status)
	}
	if must(b.Task(other.Task.ID)).Status == "done" || string(must(os.ReadFile(filepath.Join(p.Path, "order.txt")))) != "定稿\n" {
		t.Fatal("冲突影响已合并内容")
	}
	// 在保留下来的任务分支解决冲突，从头执行模板后要再次验收。
	if _, err := b.workGit(t.Context(), parallel.Dir, "merge", "--no-edit", changes["target"].(string)); err == nil {
		t.Fatal("应在任务目录中重现冲突")
	}
	write(parallel.Dir, "定稿与另一张卡")
	must(b.workGit(t.Context(), parallel.Dir, "add", "order.txt"))
	must(b.workGit(t.Context(), parallel.Dir, "commit", "-m", "解决冲突"))
	retry := must(b.Retry(next, "restart"))
	reopened := r.next(t)
	if reopened.Dir != parallel.Dir {
		t.Fatal("未复用原任务目录", reopened.Dir)
	}
	reopened.summary("已解决冲突")
	r.next(t).outputs(`{"passed":true,"report":"冲突已解决"}`)
	waitRun(t, b, retry.ID, "waiting")
	fixed := must(b.WorkspaceChanges(t.Context(), other.Task.ID, true))
	if fixed["previous"] != changes["review"] || !strings.Contains(fixed["diff"].(string), "+定稿与另一张卡") {
		t.Fatal(fixed)
	}
	must(b.Answer(fixed["requestId"].(string), Answer{Action: "submit", Values: object{"decision": "accept"}}))
	waitRun(t, b, retry.ID, "completed")
	if must(b.Task(other.Task.ID)).Status != "done" || string(must(os.ReadFile(filepath.Join(p.Path, "order.txt")))) != "定稿与另一张卡\n" {
		t.Fatal("冲突解决并复验后未完成合并")
	}
}

// 只用 Git 节点的蓝图也要锁定需求版本，不能依赖开发代理记下任务。
func TestTaskWorkspaceMergeChecks(t *testing.T) {
	for _, change := range []string{"更新需求", "工作区新增文件", "原目录有修改", "原目录切换分支"} {
		t.Run(change, func(t *testing.T) {
			b, _, p := workspaceProject(t)
			task := must(b.ChangeTask(p.ID, 0, object{"title": "导出"}, false)).Task
			ws := must(b.openWorkspace(t.Context(), p, task.ID, ""))
			write := func(dir, file string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, file), []byte("变更\n"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			write(ws.Directory, "新增文件.txt")
			op, _ := operationGraph(t, b, p.ID, "人工验收", fmt.Sprintf(`{"format":1,"nodes":[
				{"id":"start","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
				{"id":"card","kind":"task.get","inputs":{"id":{"default":%d}}},
				{"id":"open","kind":"git.workspace"},
				{"id":"review","kind":"git.review"},
				{"id":"merge","kind":"git.merge"}],
				"edges":[
				{"kind":"exec","from":["start","next"],"to":["open","in"]},
				{"kind":"data","from":["card","value"],"to":["open","task"]},
				{"kind":"exec","from":["open","next"],"to":["review","in"]},
				{"kind":"exec","from":["review","next"],"to":["merge","in"]},
				{"kind":"data","from":["review","commit"],"to":["merge","commit"]}]}`, task.ID))
			id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
			waitRun(t, b, id, "waiting")
			switch change {
			case "更新需求":
				must(b.ChangeTask("", task.ID, object{"title": "导入"}, false))
			case "工作区新增文件":
				must(b.workGit(t.Context(), ws.Directory, "config", "status.showUntrackedFiles", "no"))
				write(ws.Directory, "late.txt")
			case "原目录有修改":
				write(p.Path, "base.txt")
			case "原目录切换分支":
				must(b.workGit(t.Context(), p.Path, "checkout", "-b", "other"))
			}
			changes := must(b.WorkspaceChanges(t.Context(), task.ID, false))
			if changes["untracked"] != "新增文件.txt" || strings.Contains(changes["diff"].(string), "late.txt") {
				t.Fatal(changes)
			}
			must(b.Answer(changes["requestId"].(string), Answer{Action: "submit", Values: object{"decision": "accept"}}))
			waitRun(t, b, id, "failed")
			if must(b.workGit(t.Context(), p.Path, "rev-parse", "HEAD")) != ws.Base || must(workspaceByTask(b.db, task.ID)).Merged != "" {
				t.Fatal("不能合并已失效的验收结果")
			}
		})
	}
}

func TestTaskWorkspaceSeparateReviewAndMerge(t *testing.T) {
	b, _, p := workspaceProject(t)
	task := must(b.ChangeTask(p.ID, 0, object{"title": "导出"}, false)).Task
	ws := must(b.openWorkspace(t.Context(), p, task.ID, ""))
	if err := os.WriteFile(filepath.Join(ws.Directory, "result.txt"), []byte("交付内容"), 0644); err != nil {
		t.Fatal(err)
	}
	operation := func(name, action string) string {
		op, _ := operationGraph(t, b, p.ID, name, fmt.Sprintf(`{"format":1,"nodes":[
			{"id":"start","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
			{"id":"card","kind":"task.get","inputs":{"id":{"default":%d}}},
			{"id":"open","kind":"git.workspace"},%s],
			"edges":[
			{"kind":"exec","from":["start","next"],"to":["open","in"]},
			{"kind":"data","from":["card","value"],"to":["open","task"]},
			{"kind":"exec","from":["open","next"],"to":["action","in"]}]}`, task.ID, action))
		return op.ID
	}
	review := operation("人工验收", `{"id":"action","kind":"git.review"}`)
	approve := func() string {
		id := must(b.Trigger(review, TriggerInput{})).RunIDs[0]
		waitRun(t, b, id, "waiting")
		changes := must(b.WorkspaceChanges(t.Context(), task.ID, false))
		must(b.Answer(changes["requestId"].(string), Answer{Action: "submit", Values: object{"decision": "accept"}}))
		waitRun(t, b, id, "completed")
		return changes["review"].(string)
	}
	commit := approve()
	merge := operation("合并", fmt.Sprintf(`{"id":"action","kind":"git.merge","inputs":{"commit":{"default":"%s"}}}`, commit))
	must(b.ChangeTask("", task.ID, object{"title": "导出订单"}, false))
	waitRun(t, b, must(b.Trigger(merge, TriggerInput{})).RunIDs[0], "failed")
	if must(b.workGit(t.Context(), p.Path, "rev-parse", "HEAD")) != ws.Base {
		t.Fatal("不能把旧需求的验收结果用于新需求")
	}
	if approve() != commit {
		t.Fatal("重新验收不应产生空提交")
	}
	waitRun(t, b, must(b.Trigger(merge, TriggerInput{})).RunIDs[0], "completed")
	must(b.workGit(t.Context(), p.Path, "merge-base", "--is-ancestor", commit, "HEAD"))
}
