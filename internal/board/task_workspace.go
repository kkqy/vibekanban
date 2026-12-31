package board

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/projectcmd"
)

type taskWorkspace struct {
	Task                                                                     int64
	Project, Directory, Root, Branch, Target, Base, Review, Previous, Merged string
}

func workspaceByTask(q queryer, id int64) (taskWorkspace, error) {
	var w taskWorkspace
	err := q.QueryRow("SELECT task_id,project_id,directory,root,branch,target,base,review,previous,merged FROM task_workspaces WHERE task_id=?", id).Scan(&w.Task, &w.Project, &w.Directory, &w.Root, &w.Branch, &w.Target, &w.Base, &w.Review, &w.Previous, &w.Merged)
	return w, err
}

func (b *Board) workGit(ctx context.Context, dir string, args ...string) (string, error) {
	program := cmp.Or((*b.modules.Load())["git"].Settings["program"], "git")
	raw, err := projectcmd.Git(ctx, program, dir, "", args...)
	return strings.TrimSuffix(string(raw), "\n"), err
}

func (b *Board) checkTaskBranch(ctx context.Context, ws taskWorkspace) error {
	branch, err := b.workGit(ctx, ws.Directory, "branch", "--show-current")
	if err != nil {
		return err
	}
	if branch != ws.Branch {
		return fmt.Errorf("工作区已切换分支，请先恢复任务分支 %s", ws.Branch)
	}
	return nil
}

func (b *Board) openWorkspace(ctx context.Context, p Project, id int64, base string) (taskWorkspace, error) {
	t, err := b.Task(id)
	if err != nil || t.ProjectID != p.ID {
		return taskWorkspace{}, errors.New("请选择当前项目的任务")
	}
	prefix, err := b.workGit(ctx, p.Path, "rev-parse", "--show-prefix")
	if err != nil {
		return taskWorkspace{}, err
	}
	if prefix != "" {
		return taskWorkspace{}, errors.New("项目目录位于 Git 仓库的子目录中。请将仓库根目录作为项目打开，或关闭独立工作区")
	}
	ws, err := workspaceByTask(b.db, id)
	if err == nil {
		if ws.Root != p.Path || ws.Merged != "" {
			return ws, errors.New("原工作区已合并或项目目录已改变，请先处理原工作区")
		}
		return ws, b.checkTaskBranch(ctx, ws)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return ws, err
	}
	target, err := b.workGit(ctx, p.Path, "branch", "--show-current")
	if err != nil {
		return ws, err
	}
	if target == "" {
		return ws, errors.New("请先在项目中切换到要接收改动的分支")
	}
	start, err := b.workGit(ctx, p.Path, "rev-parse", "--verify", "--end-of-options", cmp.Or(base, "HEAD")+"^{commit}")
	if err != nil {
		return ws, err
	}
	name := fmt.Sprintf("task-%d-%s", id, uid()[:8])
	dir, err := filepath.Abs(filepath.Join(b.dataDir, "worktrees", name))
	if err != nil {
		return ws, err
	}
	ws = taskWorkspace{Task: id, Project: p.ID, Directory: dir, Root: p.Path, Branch: "vk/" + name, Target: target, Base: start}
	if _, err = b.workGit(ctx, p.Path, "worktree", "add", "-b", ws.Branch, dir, start); err != nil {
		return ws, err
	}
	err = b.updateProject(&p.ID, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO task_workspaces(task_id,project_id,directory,root,branch,target,base) VALUES(?,?,?,?,?,?,?)", id, p.ID, dir, p.Path, ws.Branch, target, start)
		return err
	})
	return ws, err
}

func (b *Board) workspaceReview(ws taskWorkspace) (object, error) {
	if ws.Review == "" {
		return nil, nil
	}
	q, err := scanRequest(b.db.QueryRow(requestSQL+` WHERE json_extract(i.prompt_json,'$.kind')='workspace_review'
		AND json_extract(i.prompt_json,'$.taskId')=? AND json_extract(i.prompt_json,'$.commit')=?
		ORDER BY i.step_id DESC LIMIT 1`, ws.Task, ws.Review))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return q, err
}

func (b *Board) untrackedFiles(ctx context.Context, dir string) (string, error) {
	return b.workGit(ctx, dir, "-c", "core.quotePath=false", "ls-files", "--others", "--exclude-standard")
}

func (b *Board) WorkspaceChanges(ctx context.Context, id int64, previous bool) (object, error) {
	ws, err := workspaceByTask(b.db, id)
	if err != nil {
		return nil, err
	}
	base := ws.Base
	if previous && ws.Previous != "" {
		base = ws.Previous
	}
	q, err := b.workspaceReview(ws)
	if err != nil {
		return nil, err
	}
	var request, commit, untracked string
	if q["state"] == "pending" {
		request, commit, untracked = bp.Text(q["id"]), ws.Review, bp.Text(q["untracked"])
	} else {
		untracked, err = b.untrackedFiles(ctx, ws.Directory)
		if err != nil {
			return nil, err
		}
	}
	diff, err := b.workspaceDiff(ctx, ws.Directory, base, commit, false, false)
	if err != nil {
		return nil, err
	}
	commits, err := b.workGit(ctx, ws.Directory, "log", "--oneline", base+".."+cmp.Or(commit, "HEAD"))
	if err != nil {
		return nil, err
	}
	return object{
		"taskId": id, "base": base, "branch": ws.Branch, "target": ws.Target,
		"commits": commits, "directory": ws.Directory, "untracked": untracked, "files": diff.Files, "diff": diff.Diff,
		"tests": bp.Text(q["tests"]), "report": bp.Text(q["report"]), "reviewState": bp.Text(q["state"]),
		"previous": ws.Previous, "review": ws.Review, "merged": ws.Merged, "requestId": request,
	}, nil
}

func (b *Board) workspaceAction(w *work) (object, object, *bp.Diagnostic) {
	in := w.inputs.Values
	record := object{"requested": object{"directory": w.project.Path}}
	fail := func(err error) (object, object, *bp.Diagnostic) {
		return nil, record, &bp.Diagnostic{Code: "workspace_failed", NodeID: w.node.ID, Message: err.Error()}
	}
	if err := b.beginCall(w, record); err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(w.ctx, b.settings.Load().limit)
	defer cancel()
	if w.node.Kind == "git.workspace" {
		target, _ := in["task"].(object)
		ws, err := b.openWorkspace(ctx, w.project, numberID(target["id"]), bp.Text(in["from"]))
		if err != nil {
			return fail(err)
		}
		// 工作区也可用于不调用代理的蓝图，合并时仍要核对最初的需求。
		w.rememberTask(target)
		w.workspace = &ws
		return object{"directory": ws.Directory, "branch": ws.Branch, "base": ws.Base}, record, nil
	}
	ws := w.workspace
	if ws == nil {
		return fail(errors.New("请先打开任务工作区"))
	}
	out := object{}
	dir := ws.Directory
	run := func(args ...string) (string, error) { return b.workGit(ctx, dir, args...) }
	if err := b.checkTaskBranch(ctx, *ws); err != nil {
		return fail(err)
	}
	switch w.node.Kind {
	case "git.changes":
		changes, err := b.WorkspaceChanges(ctx, ws.Task, false)
		if err != nil {
			return fail(err)
		}
		out["diff"], out["files"] = changes["diff"], changes["files"]
	case "git.review":
		// 只在任务分支上记录验收版本。每次退回后的修复都可以和上一版比较。
		untracked, err := b.untrackedFiles(ctx, dir)
		if err != nil {
			return fail(err)
		}
		if _, err = run("add", "-A"); err != nil {
			return fail(err)
		}
		status, err := run("status", "--porcelain")
		if err != nil {
			return fail(err)
		}
		if status != "" {
			if _, err = run("commit", "-m", fmt.Sprintf("任务 #%d 人工验收", ws.Task)); err != nil {
				return fail(err)
			}
		}
		commit, err := run("rev-parse", "HEAD")
		if err != nil {
			return fail(err)
		}
		w.commit = func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE task_workspaces SET previous=review,review=? WHERE task_id=?", commit, ws.Task)
			return err
		}
		w.review = object{
			"kind": "workspace_review", "taskId": ws.Task, "commit": commit,
			"prompt": fmt.Sprintf("验收任务 #%d 的改动，合并至 %s", ws.Task, ws.Target),
			"report": in["report"], "tests": in["tests"], "untracked": untracked,
		}
	case "git.merge":
		q, err := b.workspaceReview(*ws)
		if err != nil {
			return fail(err)
		}
		answer := bp.Decode[Answer](q["answer"])
		if ws.Review == "" || ws.Review != bp.Text(in["commit"]) || ws.Review != q["commit"] || q["state"] != "submitted" || answer.Values["decision"] != "accept" {
			return fail(errors.New("请先通过人工验收，再合并本次验收的提交"))
		}
		current, err := b.Task(ws.Task)
		if err != nil {
			return fail(err)
		}
		// 验收和合并可以由两次执行完成，后一次打开工作区时可能已读到新需求。
		reviewed := w.run
		if id := bp.Text(q["runId"]); id != w.run.ID {
			reviewed, err = runByID(b.db, id)
			if err != nil {
				return fail(err)
			}
		}
		if reviewed.State.TaskVersions[ws.Task] != current.ContentVersion || w.run.State.TaskVersions[ws.Task] != current.ContentVersion {
			return fail(errors.New("需求已修改，请重新验收"))
		}
		head, err := run("rev-parse", "HEAD")
		if err != nil {
			return fail(err)
		}
		dirty, err := run("status", "--porcelain", "--untracked-files=all")
		if err != nil {
			return fail(err)
		}
		if head != ws.Review || dirty != "" {
			return fail(errors.New("验收后工作区已变更，请重新验收"))
		}
		target, err := b.workGit(ctx, ws.Root, "branch", "--show-current")
		if err != nil {
			return fail(err)
		}
		if target != ws.Target {
			return fail(fmt.Errorf("请先切换项目到分支 %s", ws.Target))
		}
		status, err := b.workGit(ctx, ws.Root, "status", "--porcelain", "--untracked-files=no")
		if err != nil {
			return fail(err)
		}
		if status != "" {
			return fail(errors.New("请先处理项目目录中未提交的修改"))
		}
		if _, err = b.workGit(ctx, ws.Root, "merge-tree", "--write-tree", "HEAD", head); err != nil {
			return fail(fmt.Errorf("合并检查未通过，请在任务工作区 %s 合入 %s 分支，解决冲突后重新验收。%w", dir, ws.Target, err))
		}
		// 分支可以默认只暂存合并结果。验收提交必须进入目标分支的历史才能完成任务。
		if _, err = b.workGit(ctx, ws.Root, "merge", "--no-squash", "--commit", "--no-edit", head); err != nil {
			return fail(err)
		}
		merged, err := b.workGit(ctx, ws.Root, "rev-parse", "HEAD")
		if err != nil {
			return fail(err)
		}
		if _, err = b.workGit(ctx, ws.Root, "merge-base", "--is-ancestor", head, merged); err != nil {
			return fail(fmt.Errorf("无法确认验收提交已合入分支 %s，请检查合并结果。%w", ws.Target, err))
		}
		out["merged"] = merged
		w.commit = func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE task_workspaces SET merged=? WHERE task_id=?", merged, ws.Task)
			return err
		}
	case "git.cleanup":
		if err := b.RemoveWorkspace(ctx, ws.Task); err != nil {
			return fail(err)
		}
	}
	return out, record, nil
}

func (b *Board) RemoveWorkspace(ctx context.Context, id int64) error {
	ws, err := workspaceByTask(b.db, id)
	if err != nil {
		return err
	}
	if ws.Merged == "" {
		return errors.New("任务尚未合并，请先保留工作区")
	}
	if _, err = b.workGit(ctx, ws.Root, "worktree", "remove", ws.Directory); err != nil {
		return err
	}
	return b.updateProject(&ws.Project, func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM task_workspaces WHERE task_id=?", id)
		return err
	})
}
