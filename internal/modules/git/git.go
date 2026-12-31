// Package git 提供项目仓库查询和任务工作区节点。
package git

import (
	"cmp"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	nm "github.com/kkqy/vibekanban/internal/nodemodule"
	"github.com/kkqy/vibekanban/internal/projectcmd"
)

//go:embed help.json
var help []byte

//go:embed schema.sql
var schema string

func Module() nm.Module {
	path := nm.Field{ID: "path", Name: "文件路径", Type: "text"}
	from := nm.Field{ID: "from", Name: "基准版本", Type: "text"}
	patch := nm.Field{ID: "diff", Name: "差异", Type: "text"}
	return nm.Module{
		Schema: schema, ID: "git", Name: "Git", Icon: "git", Version: "1.0.0",
		Description: "查看 Git 状态、差异和提交记录，按任务创建独立工作区并验收合并。",
		Help:        help,
		Settings: []nm.Option{{
			Key: "program", Name: "Git 程序路径", Description: "留空时使用系统中的 git。也可填写服务器上的 Git 可执行文件完整路径。",
		}},
		Check: func(settings map[string]string) error {
			program := cmp.Or(settings["program"], "git")
			if _, err := exec.LookPath(program); err != nil {
				return fmt.Errorf("找不到可执行的 Git 程序 %s，请检查安装位置和程序路径", program)
			}
			return nil
		},
		Types: []nm.TypeDef{{
			ID: "git.commit", Name: "Git 提交", Kind: "struct",
			Fields: []nm.Field{
				{ID: "hash", Name: "完整提交号", Type: "text"},
				{ID: "shortHash", Name: "短提交号", Type: "text"},
				{ID: "date", Name: "日期", Type: "text"},
				{ID: "author", Name: "作者", Type: "text"},
				{ID: "subject", Name: "标题", Type: "text"},
			},
		}},
		Nodes: []nm.Node{
			{Kind: "git.workspace", Name: "打开任务工作区", Icon: "git", Runtime: "workspace", Inputs: []nm.Field{{ID: "task", Name: "目标任务", Type: "task", Required: true}, {ID: "from", Name: "起始版本", Type: "text", Advanced: true}}, Outputs: []nm.Field{{ID: "directory", Name: "工作区目录", Type: "text"}, {ID: "branch", Name: "任务分支", Type: "text"}, {ID: "base", Name: "起始提交", Type: "text"}}},
			{Kind: "git.changes", Name: "获取任务改动", Icon: "git", Runtime: "workspace", Outputs: []nm.Field{patch, {ID: "files", Name: "文件列表", Type: "text[]"}}},
			{Kind: "git.review", Name: "请求人工验收", Icon: "git", Runtime: "workspace", Inputs: []nm.Field{{ID: "report", Name: "审查意见", Type: "text"}, {ID: "tests", Name: "测试结果", Type: "text"}}, Outputs: []nm.Field{{ID: "feedback", Name: "修改意见", Type: "text"}, {ID: "commit", Name: "验收提交", Type: "text"}}, Exits: []nm.Exit{{ID: "next", Name: "接受"}, {ID: "revise", Name: "要求修改"}, {ID: "fail", Name: "失败"}}},
			{Kind: "git.merge", Name: "合并任务工作区", Icon: "git", Runtime: "workspace", Inputs: []nm.Field{{ID: "commit", Name: "验收提交", Type: "text", Required: true}}, Outputs: []nm.Field{{ID: "merged", Name: "合并提交", Type: "text"}}},
			{Kind: "git.cleanup", Name: "移除已合并工作区", Icon: "git", Runtime: "workspace"},
			{
				Kind: "git.status", Name: "获取 Git 状态", Icon: "git", Execute: status,
				Outputs: []nm.Field{
					{ID: "branch", Name: "当前分支", Type: "text"},
					{ID: "clean", Name: "无变更", Type: "bool"},
					{ID: "files", Name: "变更文件", Type: "text[]"},
					{ID: "staged", Name: "已暂存", Type: "text[]"},
					{ID: "unstaged", Name: "未暂存", Type: "text[]"},
					{ID: "untracked", Name: "未跟踪", Type: "text[]"},
				},
			},
			{
				Kind: "git.diff.working", Name: "查看工作区差异", Icon: "branch", Execute: diff,
				Inputs: []nm.Field{from, path}, Outputs: []nm.Field{patch},
			},
			{
				Kind: "git.diff.staged", Name: "查看暂存区差异", Icon: "branch", Execute: diff,
				Inputs: []nm.Field{from, path}, Outputs: []nm.Field{patch},
			},
			{
				Kind: "git.diff.versions", Name: "对比两个版本", Icon: "branch", Execute: diff,
				Inputs: []nm.Field{
					{ID: "from", Name: "起始版本", Type: "text", Required: true},
					{ID: "to", Name: "结束版本", Type: "text", Required: true},
					path,
				},
				Outputs: []nm.Field{patch},
			},
			{
				Kind: "git.log", Name: "获取提交记录", Icon: "history", Execute: log,
				Config: []nm.Option{{
					Key: "order", Name: "排列顺序", Default: "date",
					Choices: []nm.Choice{{Value: "date", Label: "时间顺序"}, {Value: "topo", Label: "拓扑顺序"}},
				}},
				Inputs: []nm.Field{
					{ID: "count", Name: "提交数量", Type: "int", Required: true, Rule: nm.Values{"default": float64(10)}},
					path,
				},
				Outputs: []nm.Field{
					{ID: "entries", Name: "提交记录", Type: "text[]"},
					{ID: "text", Name: "提交摘要", Type: "text"},
					{ID: "commits", Name: "提交详情", Type: "struct:git.commit[]"},
				},
			},
		},
	}
}

func query(ctx context.Context, e nm.Execution, args ...string) (string, error) {
	data, err := projectcmd.Git(ctx, cmp.Or(e.Settings["program"], "git"), e.ProjectDir, "", args...)
	return string(data), err
}

func status(ctx context.Context, e nm.Execution) (nm.Values, error) {
	branch, err := query(ctx, e, "branch", "--show-current")
	if err != nil {
		return nil, err
	}
	data, err := query(ctx, e, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	files, staged, unstaged, untracked := []any{}, []any{}, []any{}, []any{}
	// NUL 分隔可保留带空格、换行的文件名。重命名的第二条记录是旧路径。
	skipOld := false
	for row := range strings.SplitSeq(data, "\x00") {
		if skipOld || len(row) < 4 {
			skipOld = false
			continue
		}
		file := row[3:]
		files = append(files, file)
		if row[:2] == "??" {
			untracked = append(untracked, file)
			continue
		}
		if row[0] != ' ' {
			staged = append(staged, file)
		}
		if row[1] != ' ' {
			unstaged = append(unstaged, file)
		}
		skipOld = strings.ContainsAny(row[:2], "RC")
	}
	return nm.Values{"branch": strings.TrimSpace(branch), "clean": len(files) == 0, "files": files, "staged": staged, "unstaged": unstaged, "untracked": untracked}, nil
}

func queryPath(ctx context.Context, e nm.Execution, args []string) (string, error) {
	args = append(args, "--")
	if file, _ := e.Inputs["path"].(string); file != "" {
		args = append(args, file)
	}
	return query(ctx, e, args...)
}

func diff(ctx context.Context, e nm.Execution) (nm.Values, error) {
	args := []string{"diff", "--no-color", "--no-ext-diff"}
	from, _ := e.Inputs["from"].(string)
	var to string
	switch e.Kind {
	case "git.diff.staged":
		args = append(args, "--cached")
	case "git.diff.versions":
		to, _ = e.Inputs["to"].(string)
		if from == "" || to == "" {
			return nil, errors.New("请指定起始版本和结束版本")
		}
	}
	for _, rev := range []string{from, to} {
		if rev == "" {
			continue
		}
		hash, err := query(ctx, e, "rev-parse", "--verify", "--end-of-options", rev+"^{tree}")
		if err != nil {
			return nil, err
		}
		args = append(args, strings.TrimSpace(hash))
	}
	text, err := queryPath(ctx, e, args)
	if err != nil {
		return nil, err
	}
	return nm.Values{"diff": text}, nil
}

func log(ctx context.Context, e nm.Execution) (nm.Values, error) {
	count, _ := e.Inputs["count"].(float64)
	if count <= 0 || count != float64(int64(count)) {
		return nil, errors.New("提交数量应大于零")
	}
	// 用 NUL 分隔字段，作者和标题里的空格不会改变原有摘要。
	args := []string{"log", "--format=%H%x00%h%x00%as%x00%an%x00%s", "-n", strconv.FormatInt(int64(count), 10)}
	if e.Config["order"] == "topo" {
		args = append(args, "--topo-order")
	}
	data, err := queryPath(ctx, e, args)
	if err != nil {
		return nil, err
	}
	var summary strings.Builder
	entries, commits := []any{}, []any{}
	for row := range strings.SplitSeq(data, "\n") {
		if row == "" {
			continue
		}
		hash, rest, _ := strings.Cut(row, "\x00")
		short, rest, _ := strings.Cut(rest, "\x00")
		date, rest, _ := strings.Cut(rest, "\x00")
		author, subject, _ := strings.Cut(rest, "\x00")
		entry := short + " " + date + " " + author + " " + subject
		if len(entries) != 0 {
			summary.WriteByte('\n')
		}
		summary.WriteString(entry)
		entries = append(entries, entry)
		commits = append(commits, nm.Values{"hash": hash, "shortHash": short, "date": date, "author": author, "subject": subject})
	}
	return nm.Values{"entries": entries, "text": summary.String(), "commits": commits}, nil
}
