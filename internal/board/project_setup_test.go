package board

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCloneProjectNamingAndBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("本机没有安装 Git")
	}
	b, _ := openBoard(t, 1)
	// 登记的同名项目和磁盘上未登记的同名目录都要参与编号。
	source := must(b.CreateProject(t.Context(), object{
		"mode": "blank", "name": "Orders", "path": filepath.Join(t.TempDir(), "orders"), "initGit": true,
	}))
	run := func(p Project, args ...string) string {
		t.Helper()
		out, err := git(t.Context(), p.Path, "", args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	run(source, "-c", "user.name=测试", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "初始")
	run(source, "branch", "feature/orders")
	root := b.Settings().ProjectsDir
	if err := os.MkdirAll(filepath.Join(root, "orders-2"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, repository := range []string{"git@example.com:team/orders.git", "https://example.com/orders.git/", source.Path} {
		plan := must(b.PreviewProject(object{"mode": "clone", "repository": repository}))
		if plan.Name != "orders-3" || plan.Path != filepath.Join(root, plan.Name) || plan.Conflict != "" || !plan.Adjusted {
			t.Fatalf("重名预览不符 %+v", plan)
		}
	}
	input := object{"mode": "clone", "repository": source.Path, "branch": "feature/orders"}
	first := must(b.CreateProject(t.Context(), input))
	second := must(b.CreateProject(t.Context(), input))
	if first.Name != "orders-3" || second.Name != "orders-4" || first.Path == second.Path ||
		run(first, "branch", "--show-current") != "feature/orders" || run(second, "rev-parse", "HEAD") != run(source, "rev-parse", "HEAD") {
		t.Fatal(first, second)
	}
	if entries := must(os.ReadDir(filepath.Join(root, "orders-2"))); len(entries) != 0 {
		t.Fatal("克隆写入了原有空目录", entries)
	}
}

func TestCloneFailureAllowsRetryAtSamePath(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("本机没有安装 Git")
	}
	b, _ := openBoard(t, 1)
	source := must(b.CreateProject(t.Context(), object{"mode": "blank", "name": "源仓库", "initGit": true}))
	must(git(t.Context(), source.Path, "", "-c", "user.name=测试", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "初始"))
	input := object{"mode": "clone", "repository": source.Path, "name": "副本", "path": "team/copy", "branch": "不存在"}
	if _, err := b.CreateProject(t.Context(), input); err == nil {
		t.Fatal("不存在的分支不应克隆成功")
	}
	if list := must(b.Projects()); len(list) != 1 {
		t.Fatal("克隆失败仍然登记了项目", list)
	}
	delete(input, "branch")
	p := must(b.CreateProject(t.Context(), input))
	if p.Path != filepath.Join(b.Settings().ProjectsDir, "team", "copy") {
		t.Fatal("重试后目录发生改变", p)
	}
	if _, err := b.SaveProject(p.ID, object{"name": source.Name}); !errors.Is(err, ErrProjectConflict) {
		t.Fatal("项目设置允许改成已占用的名称", err)
	}
}

func TestCanceledCloneReleasesDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("此用例验证 Unix 进程组取消")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("本机没有安装 Git")
	}
	b, _ := openBoard(t, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	// 收到请求时 Git 已经创建 .git，取消克隆应同时断开下载并释放原目录名。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 克隆耗时较长时，另一个窗口改用其他目录，仍然不能抢占同名项目。
		_, err := b.CreateProject(t.Context(), object{"mode": "blank", "name": "sample", "path": "different"})
		if !errors.Is(err, ErrProjectConflict) {
			t.Error("正在克隆的项目名被抢占", err)
		}
		plan, err := b.PreviewProject(object{"mode": "clone", "repository": "git@example.com:other/sample.git"})
		if err != nil || plan.Name != "sample-2" || plan.Conflict != "" {
			t.Error("第二份克隆未避开正在使用的名称", plan, err)
		}
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			t.Error("取消克隆后下载进程仍在等待网络响应")
		}
	}))
	defer server.Close()
	_, err := b.CreateProject(ctx, object{"mode": "clone", "repository": server.URL + "/sample.git"})
	if err == nil || ctx.Err() == nil {
		t.Fatal("没有在下载期间取消克隆", err)
	}
	if _, err := os.Stat(filepath.Join(b.Settings().ProjectsDir, "sample")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("取消后目录名仍被占用", err)
	}
	must(b.CreateProject(t.Context(), object{"mode": "blank", "name": "sample"}))
}

func TestCloneRepositoryCredentialsAndProtocols(t *testing.T) {
	b, _ := openBoard(t, 1)
	for _, address := range []string{
		"https://private-token@example.com/team/orders.git",
		"http://user:private-token@example.com/team/orders.git",
		"ssh://git:private-token@example.com/team/orders.git",
		"https://example.com/team/orders.git?token=private-token",
		"git://example.com/team/orders.git", "custom::private-token", "ftp://example.com/orders.git",
	} {
		_, err := b.PreviewProject(object{"mode": "clone", "repository": address, "name": "手填项目名"})
		if err == nil || strings.Contains(err.Error(), "private-token") {
			t.Fatal("仓库地址应被拒绝，错误信息不能回显凭据", err)
		}
	}
	plan := must(b.PreviewProject(object{"mode": "clone", "repository": "ssh://git@example.com:2222/team/orders.git"}))
	if plan.Name != "orders" {
		t.Fatal(plan)
	}
}
