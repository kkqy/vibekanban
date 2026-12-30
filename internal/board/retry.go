package board

import (
	"database/sql"
	"errors"
	"fmt"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

// 跨版本重试使用禁用监听的历史副本，不改变当前图的事件入口或实时变量。
func historicalCopy(tx *sql.Tx, failed Run, rev Revision) (string, error) {
	id := uid()
	name := fmt.Sprintf("%s（重试历史版本 v%d）", rev.Blueprint.Name, rev.Version)
	if _, err := tx.Exec("INSERT INTO blueprints VALUES(?,?,?,0,?,?)", id, failed.ProjectID, name, rev.Version, rev.Version); err != nil {
		return "", err
	}
	if _, err := tx.Exec("INSERT INTO blueprint_versions VALUES(?,?,?,?,?)", id, rev.Version, encode(rev.Graph), encode(rev.Catalog), now()); err != nil {
		return "", err
	}
	for _, v := range rev.Graph.Variables {
		if v.Local() {
			continue
		}
		val, ok := failed.State.Variables[v.ID]
		if !ok {
			val = v.Initial
		}
		if _, err := tx.Exec("INSERT INTO variable_values VALUES(?,?,?,?)", id, v.ID, encode(val), now()); err != nil {
			return "", err
		}
	}
	return id, nil
}

// 只在遍历已经因本项失败退出时，才把它重新计入外层的待完成路径。
func (r *Run) reopenPath(a arrival) {
	for _, key := range a.Frames {
		loop := r.State.Loops[key]
		if loop.Pending == 0 {
			r.reopenPath(loop.Base)
		}
		loop.Pending++
		loop.Failed = false
	}
}

func (b *Board) Retry(id, mode string) (Run, error) {
	var result Run
	err := b.updateProject(&result.ProjectID, func(tx *sql.Tx) error {
		old, err := runByID(tx, id)
		if err != nil {
			return err
		}
		if old.FinishedAt != "" && (mode == "restart" || mode == "resume") {
			callID, err := runCallID(tx, id)
			if err != nil {
				return err
			}
			if callID != "" {
				return fmt.Errorf("%w。请重新发起操作", ErrConflict)
			}
		}
		if len(old.State.Unhandled) == 0 {
			return ErrConflict
		}
		next := old
		switch mode {
		case "branch":
			if old.FinishedAt != "" {
				return ErrConflict
			}
			var waiting bool
			// 只有汇合步骤会同时等待、没有唤醒时间、也没有交互请求。
			if err = tx.QueryRow(`SELECT count(*)>0 AND count(*)=count(*) FILTER(
				WHERE s.phase='waiting' AND s.wake_at IS NULL AND i.id IS NULL)
				FROM steps s LEFT JOIN interactions i ON i.step_id=s.id
				WHERE s.run_id=? AND s.finished_at IS NULL`, id).Scan(&waiting); err != nil {
				return err
			}
			if !waiting {
				return ErrConflict
			}
		case "restart", "resume":
			if old.Status != "failed" {
				return ErrConflict
			}
			rev, err := revision(tx, old.BlueprintID, old.Version)
			if err != nil {
				return err
			}
			if issues := moduleIssues(rev.Graph, b.ModuleProblems()); len(issues) > 0 {
				return InvalidGraph(issues)
			}
			if rev.Blueprint.ActiveVersion != old.Version {
				next.BlueprintID, err = historicalCopy(tx, old, rev)
				if err != nil {
					return err
				}
			}
			next.ID, next.RetryOf, next.RetryMode = uid(), old.ID, mode
			next.FinishedAt = ""
			if mode == "restart" {
				next.State = checkpoint{}
				next.TaskIDs = nil
				var tid int64
				if err = tx.QueryRow("SELECT coalesce(task_id,0) FROM trigger_events WHERE id=?", old.EventID).Scan(&tid); err != nil {
					return err
				}
				if tid > 0 {
					next.TaskIDs = []int64{tid}
				}
			}
			if err = insertRun(tx, next); err != nil {
				return err
			}
		default:
			return errors.New("请选择从头执行、从失败节点继续或重试失败分支")
		}
		if mode == "restart" {
			if err := enqueue(tx, next.ID, uid(), bp.Endpoint{next.EntryID, "event"}, arrival{Refs: map[string]int64{}}); err != nil {
				return err
			}
		} else {
			for _, stepID := range old.State.Unhandled {
				s, err := step(tx, stepID)
				if err != nil {
					return err
				}
				next.reopenPath(s.Context)
				if err = enqueue(tx, next.ID, s.BranchID, bp.Endpoint{s.NodeID, s.InputPort}, s.Context); err != nil {
					return err
				}
			}
			next.State.Unhandled = nil
			next.State.Variables = nil
		}
		if err = next.refresh(tx); err != nil {
			return err
		}
		result, err = runByID(tx, next.ID)
		return err
	})
	return result, err
}
