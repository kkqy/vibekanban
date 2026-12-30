package board

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type Task struct {
	ContentVersion int64  `json:"contentVersion"`
	ID             int64  `json:"id"`
	ProjectID      string `json:"projectId"`
	Title          string `json:"title"`
	Content        string `json:"content"`
	Status         string `json:"status"`
	Position       int    `json:"position"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
	CompletedAt    string `json:"completedAt,omitempty"`
	ArchivedAt     string `json:"archivedAt,omitempty"`
}

type Origin struct {
	RunID  string
	StepID int64
}
type Dispatch struct {
	EventID string   `json:"eventId"`
	RunIDs  []string `json:"runIds"`
	CallID  string   `json:"callId,omitempty"`
}
type Mutation struct {
	Task      *Task      `json:"task,omitempty"`
	Events    []Dispatch `json:"events"`
	projectID string
}

const taskSQL = "SELECT id,project_id,title,content,status,position,created_at,updated_at,completed_at,archived_at,content_version FROM cards"

func scanTask(s scanner) (Task, error) {
	var t Task
	var created, updated int64
	var completed, archived sql.NullInt64
	if err := s.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Content, &t.Status, &t.Position, &created, &updated, &completed, &archived, &t.ContentVersion); err != nil {
		return t, err
	}
	t.CreatedAt, t.UpdatedAt = stamp(created), stamp(updated)
	if completed.Valid {
		t.CompletedAt = stamp(completed.Int64)
	}
	if archived.Valid {
		t.ArchivedAt = stamp(archived.Int64)
	}
	return t, nil
}

func task(q queryer, id int64) (Task, error) { return scanTask(q.QueryRow(taskSQL+" WHERE id=?", id)) }
func (b *Board) Task(id int64) (Task, error) { return task(b.db, id) }

func cards(q queryer, pid string, includeArchived bool) ([]Task, error) {
	return collect(q, taskSQL+` WHERE project_id=? AND (? OR archived_at IS NULL)
 ORDER BY CASE status WHEN 'todo' THEN 1 WHEN 'doing' THEN 2 ELSE 3 END,position,id`, scanTask, pid, includeArchived)
}

func (b *Board) ChangeTask(pid string, id int64, patch object, remove bool) (Mutation, error) {
	var out Mutation
	err := b.updateProject(&out.projectID, func(tx *sql.Tx) error {
		var err error
		out, err = b.changeTask(tx, pid, id, patch, remove, Origin{})
		return err
	})
	return out, err
}

// 手动和蓝图写入共用此入口。添加只带新任务，删除只带删除前任务，其余事件带前后快照。
func (b *Board) changeTask(tx *sql.Tx, pid string, id int64, patch object, remove bool, origin Origin) (Mutation, error) {
	out := Mutation{Events: []Dispatch{}}
	payload := object{}
	ts := now()
	var kinds []string
	var before Task
	if id != 0 {
		var err error
		before, err = task(tx, id)
		if err != nil || pid != "" && before.ProjectID != pid {
			return out, fmt.Errorf("找不到目标任务 %w", ErrMissing)
		}
		pid = before.ProjectID
		payload["before"] = before
	} else if _, err := project(tx, pid); err != nil {
		return out, err
	}
	out.projectID = pid
	if remove {
		if _, err := tx.Exec("DELETE FROM cards WHERE id=?", id); err != nil {
			return out, err
		}
		kinds = append(kinds, "task.deleted")
	} else {
		t := before
		if id == 0 {
			t.Status = "todo"
		}
		for key, val := range patch {
			switch key {
			case "title", "content", "status":
				s, ok := val.(string)
				if !ok {
					return out, fmt.Errorf("字段 %s 应为文本", key)
				}
				switch key {
				case "title":
					t.Title = strings.TrimSpace(s)
				case "content":
					t.Content = s
				case "status":
					t.Status = s
				}
			case "archived", "beforeId":
				if id == 0 {
					return out, errors.New("新建任务时不能同时移动或归档")
				}
			default:
				return out, fmt.Errorf("不支持任务字段 %s", key)
			}
		}
		if t.Title == "" {
			return out, errors.New("请填写任务标题")
		}
		if !slices.Contains([]string{"todo", "doing", "done"}, t.Status) {
			return out, errors.New("任务状态无效")
		}
		moved := t.Status != before.Status
		if moved {
			if err := tx.QueryRow("SELECT coalesce(max(position),-1)+1 FROM cards WHERE project_id=? AND status=?", pid, t.Status).Scan(&t.Position); err != nil {
				return out, err
			}
		}
		if id == 0 {
			err := tx.QueryRow(`INSERT INTO cards(project_id,title,content,status,position,created_at,updated_at,completed_at)
      VALUES(?,?,?,?,?,?,?,CASE WHEN ?='done' THEN ? END) RETURNING id`, pid, t.Title, t.Content, t.Status, t.Position, ts, ts, t.Status, ts).Scan(&id)
			if err != nil {
				return out, err
			}
			kinds = append(kinds, "task.added")
		} else {
			if val, has := patch["beforeId"]; has {
				var target int64
				if val != nil {
					target = numberID(val)
					if target <= 0 {
						return out, errors.New("无效的放置位置")
					}
				}
				if target != id {
					var err error
					t.Position, err = reorder(tx, t, target)
					if err != nil {
						return out, err
					}
				}
			}
			if t.Title != before.Title || t.Content != before.Content {
				kinds = append(kinds, "task.edited")
			}
			if moved {
				kinds = append(kinds, "task.status")
			}
			archived := before.ArchivedAt != ""
			if val, has := patch["archived"]; has {
				flag, ok := val.(bool)
				if !ok {
					return out, errors.New("归档应为逻辑值")
				}
				if archived != flag {
					archived = flag
					if flag {
						kinds = append(kinds, "task.archived")
					} else {
						kinds = append(kinds, "task.restored")
					}
				}
			}
			if len(kinds) > 0 || t.Position != before.Position {
				_, err := tx.Exec(`UPDATE cards SET content_version=content_version+(title<>? OR content<>?),title=?,content=?,status=?,position=?,updated_at=?,
      completed_at=CASE WHEN ?='done' THEN coalesce(completed_at,?) END,
      archived_at=CASE WHEN ? THEN coalesce(archived_at,?) END WHERE id=?`, t.Title, t.Content, t.Title, t.Content, t.Status, t.Position, ts, t.Status, ts, archived, ts, id)
				if err != nil {
					return out, err
				}
			}
		}
		current, err := task(tx, id)
		if err != nil {
			return out, err
		}
		out.Task = &current
		payload["after"] = current
	}
	if origin.RunID != "" {
		if _, err := tx.Exec("INSERT OR IGNORE INTO run_tasks VALUES(?,?)", origin.RunID, id); err != nil {
			return out, err
		}
	}
	for _, kind := range kinds {
		dispatched, err := b.dispatchEvent(tx, pid, kind, "", id, payload, origin)
		if err != nil {
			return out, err
		}
		out.Events = append(out.Events, dispatched)
	}
	return out, nil
}

func numberID(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		if n == float64(int64(n)) {
			return int64(n)
		}
	}
	return 0
}

func reorder(tx *sql.Tx, t Task, target int64) (int, error) {
	ids, err := collect(tx, "SELECT id FROM cards WHERE project_id=? AND status=? AND id!=? ORDER BY position,id", func(s scanner) (int64, error) {
		var id int64
		err := s.Scan(&id)
		return id, err
	}, t.ProjectID, t.Status, t.ID)
	if err != nil {
		return 0, err
	}
	pos := len(ids)
	if target != 0 {
		pos = slices.Index(ids, target)
		if pos < 0 {
			return 0, errors.New("目标卡片不在这一列")
		}
	}
	for i, id := range ids {
		if i >= pos {
			i++
		}
		if _, err = tx.Exec("UPDATE cards SET position=? WHERE id=?", i, id); err != nil {
			return 0, err
		}
	}
	return pos, nil
}
