package board

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
)

// 测试直接控制每次回复的时机，不依赖模型或固定的等待时间。
type invocation struct {
	agent.Request
	reply chan string
}

type controlledRunner chan invocation

func (r controlledRunner) Agents() []agent.Agent {
	return []agent.Agent{{ID: "lead", Available: true}, {ID: "worker", Available: true}}
}

func (r controlledRunner) Run(ctx context.Context, req agent.Request) (string, error) {
	call := invocation{req, make(chan string, 1)}
	select {
	case r <- call:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case text := <-call.reply:
		if text == "失败" {
			return "", errors.New("执行器报错")
		}
		return text, nil
	case <-ctx.Done():
		return "", ctx.Err()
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

func openBoard(t *testing.T, concurrency int) (*Board, controlledRunner) {
	t.Helper()
	dir := t.TempDir()
	runner := make(controlledRunner, 16)
	b, err := Open(t.Context(), Config{DataDir: dir, ProjectsDir: filepath.Join(dir, "projects"), Concurrency: concurrency, Timeout: time.Minute}, runner)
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

func waitStatus(t *testing.T, b *Board, id int64, status string) Task {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		changed := b.Changed()
		task, err := b.Task(id)
		if err != nil {
			t.Fatal(err)
		}
		if task.Status == status {
			return task
		}
		select {
		case <-changed:
		case <-timeout:
			t.Fatalf("任务 %d 未进入 %s，当前 %s，错误 %s", id, status, task.Status, task.Error)
		}
	}
}

func TestCancelReleasesSlotToHighestPriority(t *testing.T) {
	b, runner := openBoard(t, 1)
	first, err := b.Create(Input{Title: "长任务"}, false)
	if err != nil {
		t.Fatal(err)
	}
	runner.next(t)
	low, err := b.Create(Input{Title: "低优先级", Priority: "low"}, false)
	if err != nil {
		t.Fatal(err)
	}
	high, err := b.Create(Input{Title: "紧急任务", Priority: "urgent", AutoComplete: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	if high.Status != Queued || low.Status != Queued {
		t.Fatal("任务不应提前执行")
	}
	if _, err = b.Action(first.ID, "stop", ""); err != nil {
		t.Fatal(err)
	}
	call := runner.next(t)
	if !strings.Contains(call.Prompt, "紧急任务") {
		t.Fatal("应优先调度紧急任务")
	}
	waitStatus(t, b, first.ID, Stopped)
	call.reply <- "已处理"
	runner.next(t).reply <- "失败"
	waitStatus(t, b, high.ID, Done)
	failed := waitStatus(t, b, low.ID, Failed)
	if !strings.Contains(failed.Error, "执行器报错") {
		t.Fatalf("错误信息丢失：%v", failed)
	}
	if _, err = b.Action(low.ID, "start", "补充验收项"); err != nil {
		t.Fatal(err)
	}
	retry := runner.next(t)
	if retry.Dir != failed.Workspace || !strings.Contains(retry.Prompt, "补充验收项") {
		t.Fatal("重试没有沿用工作区或补充要求")
	}
	retry.reply <- "失败"
	waitStatus(t, b, low.ID, Failed)
	if _, err = b.Action(low.ID, "start", ""); err != nil {
		t.Fatal(err)
	}
	retry = runner.next(t)
	if !strings.Contains(retry.Prompt, "补充验收项") {
		t.Fatal("直接重试丢失了上次补充要求")
	}
	retry.reply <- "复查完成"
	result := waitStatus(t, b, low.ID, Review)
	if result.Attempt != 3 || result.Result != "复查完成" || result.Feedback != "" {
		t.Fatal(result)
	}
}

func TestParallelTeamSharesSlotsAndIntegratesResults(t *testing.T) {
	b, runner := openBoard(t, 2)
	task, err := b.Create(Input{Title: "编写说明", Agent: "lead", Workers: []string{"worker"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	plan := runner.next(t)
	plan.reply <- "分工方案\n" + `{"tasks":[
		{"agent":"worker","title":"入门","prompt":"编写入门"},
		{"agent":"worker","title":"部署","prompt":"编写部署"},
		{"agent":"worker","title":"用例","prompt":"编写用例"}]}`
	first, second := runner.next(t), runner.next(t)
	if first.Agent != "worker" || second.Agent != "worker" || first.Dir != plan.Dir || second.Dir != plan.Dir {
		t.Fatal("子任务未使用指定代理或同一工作目录")
	}
	if v := b.View(); v.ActiveAgents != 2 || len(v.Tasks) != 1 {
		t.Fatalf("一张卡片上的两个子代理应占用两个执行位置，当前显示 %d", v.ActiveAgents)
	}
	first.reply <- "甲结果"
	third := runner.next(t)
	if third.Agent != "worker" {
		t.Fatal("主代理过早整合")
	}
	second.reply <- "乙结果"
	third.reply <- "丙结果"
	merge := runner.next(t)
	for _, text := range []string{"甲结果", "乙结果", "丙结果"} {
		if merge.Agent != "lead" || !strings.Contains(merge.Prompt, text) {
			t.Fatalf("缺少子任务结果：%s", merge.Prompt)
		}
	}
	merge.reply <- "统一交付"
	result := waitStatus(t, b, task.ID, Review)
	if result.Result != "统一交付" {
		t.Fatal(result)
	}
}

func TestRestartRecoversQueueWithoutRepeatingInterruptedWork(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cfg := Config{DataDir: t.TempDir(), Concurrency: 1, Timeout: time.Minute}
	runner := make(controlledRunner, 4)
	old, err := Open(ctx, cfg, runner)
	if err != nil {
		t.Fatal(err)
	}
	interrupted := Task{Input: Input{Title: "已开始"}, Status: Running, Attempt: 1}
	if err := old.save(&interrupted, "中断前"); err != nil {
		t.Fatal(err)
	}
	queued, err := old.Create(Input{Title: "等待中"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := Open(t.Context(), cfg, runner)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	call := runner.next(t)
	if !strings.Contains(call.Prompt, "等待中") {
		t.Fatal("不应自动重复中断的操作")
	}
	call.reply <- "完成"
	waitStatus(t, b, queued.ID, Review)
	waitStatus(t, b, interrupted.ID, Stopped)
	history, err := b.Events(interrupted.ID)
	if err != nil || len(history) != 2 {
		t.Fatalf("执行记录未持久化：%v %v", history, err)
	}
}

func TestGitWorktreePreservesOriginalAndExportsNewFiles(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("本机没有安装 Git")
	}
	b, runner := openBoard(t, 2)
	project := filepath.Join(b.config.ProjectsDir, "sample")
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
	task, err := b.Create(Input{Title: "更新文档", Project: "sample"}, false)
	if err != nil {
		t.Fatal(err)
	}
	first := runner.next(t)
	if _, err = b.Create(Input{Title: "独立工作树", Project: "sample"}, false); err != nil {
		t.Fatal(err)
	}
	second := runner.next(t)
	for _, name := range []string{"base.txt", "新增.txt"} {
		if err := os.WriteFile(filepath.Join(first.Dir, name), []byte("已修改\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	run(first.Dir, "add", "base.txt")
	first.reply <- "已更新"
	second.reply <- "无改动"
	done := waitStatus(t, b, task.ID, Review)
	before := run(first.Dir, "status", "--porcelain")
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
	path := filepath.Join(b.config.DataDir, "check.patch")
	if err = os.WriteFile(path, []byte(patch.Diff), 0600); err != nil {
		t.Fatal(err)
	}
	run(project, "apply", "--check", path)
	if before != run(first.Dir, "status", "--porcelain") || run(project, "status", "--porcelain") != "" || run(second.Dir, "status", "--porcelain") != "" {
		t.Fatal("检查改动不应改写原仓库、其他工作树或代理的暂存区")
	}
}
