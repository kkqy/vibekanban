package git

import (
	"path/filepath"
	"strings"
	"testing"

	nm "github.com/kkqy/vibekanban/internal/nodemodule"
	"github.com/kkqy/vibekanban/internal/projectcmd"
)

func TestLogOrderAndConfiguredProgram(t *testing.T) {
	m := Module()
	if m.Check(nil) != nil {
		t.Skip("当前环境没有 Git")
	}
	dir := t.TempDir()
	ctx := t.Context()
	run := func(args ...string) string {
		t.Helper()
		data, err := projectcmd.Git(ctx, "git", dir, "", args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSuffix(string(data), "\n")
	}
	run("init", "-b", "main")
	run("config", "user.name", "测试")
	run("config", "user.email", "test@example.invalid")
	run("config", "commit.gpgsign", "false")
	// 两个分支交错提交，确保按时间和按拓扑排列会得到不同的结果。
	commit := func(day string) {
		t.Setenv("GIT_COMMITTER_DATE", "2025-01-"+day+"T12:00:00Z")
		run("commit", "--allow-empty", "-m", day)
	}
	commit("01")
	run("branch", "topic")
	commit("02")
	commit("04")
	run("checkout", "topic")
	commit("03")
	commit("05")
	run("checkout", "main")
	run("merge", "-m", "合并", "topic")

	e := nm.Execution{ProjectDir: dir, Kind: "git.log", Inputs: nm.Values{"count": float64(10)}}
	date, err := log(ctx, e)
	if err != nil || date["text"] != run("log", "--format=%h %as %an %s") {
		t.Fatal("默认顺序与原提交摘要不一致", date, err)
	}
	e.Config = nm.Values{"order": "topo"}
	topo, err := log(ctx, e)
	if err != nil || topo["text"] != run("log", "--topo-order", "--format=%h %as %an %s") || topo["text"] == date["text"] {
		t.Fatal("拓扑顺序未生效", topo, err)
	}
	e.Settings = map[string]string{"program": filepath.Join(dir, "missing-git")}
	if m.Check(e.Settings) == nil {
		t.Fatal("无法找到配置的 Git 程序时应提示用户")
	}
	if _, err := log(ctx, e); err == nil {
		t.Fatal("指定程序不可用时不应改用系统 Git")
	}
}
