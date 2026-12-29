package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kkqy/vibekanban/docs/design"
)

type LegacyTask struct {
	ID           int64     `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Priority     string    `json:"priority"`
	Agent        string    `json:"agent"`
	Model        string    `json:"model"`
	Project      string    `json:"project"`
	Workers      []string  `json:"workers"`
	Extensions   []string  `json:"extensions"`
	AutoComplete bool      `json:"autoComplete"`
	Status       string    `json:"status"`
	Attempt      int       `json:"attempt"`
	Created      time.Time `json:"created"`
	Updated      time.Time `json:"updated"`
	Finished     time.Time `json:"finished,omitzero"`
	Feedback     string    `json:"feedback,omitempty"`
	Result       string    `json:"result,omitempty"`
	Error        string    `json:"error,omitempty"`
	Workspace    string    `json:"workspace,omitempty"`
	BaseCommit   string    `json:"baseCommit,omitempty"`
}

type legacyEvent struct {
	ID      int64     `json:"id"`
	TaskID  int64     `json:"taskId"`
	Attempt int       `json:"attempt"`
	At      time.Time `json:"at"`
	Actor   string    `json:"actor"`
	Kind    string    `json:"kind"`
	Text    string    `json:"text"`
}

func (b *Board) migrate() error {
	if _, err := b.writer.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return err
	}
	if err := b.writer.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='tasks')").Scan(&b.legacy); err != nil {
		return err
	}
	var version int
	if err := b.writer.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == 7 {
		return nil
	}
	if version < 0 || version > 7 {
		return fmt.Errorf("不支持数据库版本 %d", version)
	}
	return b.update(func(tx *sql.Tx) error {
		if version == 0 {
			if _, err := tx.Exec(design.Schema); err != nil {
				return err
			}
			if b.legacy {
				if err := b.migrateLegacy(tx); err != nil {
					return fmt.Errorf("迁移旧看板失败 %w", err)
				}
			}
		} else {
			if version == 1 {
				if _, err := tx.Exec(`ALTER TABLE projects ADD COLUMN commands_json TEXT NOT NULL DEFAULT '[]';
				ALTER TABLE steps ADD COLUMN wake_at INTEGER;
				CREATE INDEX steps_wake ON steps(wake_at) WHERE phase='waiting' AND wake_at IS NOT NULL;`); err != nil {
					return err
				}
			}
			// 已有代理配置、历史会话和不可变的图版本保持原样。
			if version < 3 {
				if _, err := tx.Exec("CREATE TABLE agent_launches (provider TEXT PRIMARY KEY, settings_json TEXT NOT NULL)"); err != nil {
					return err
				}
			}
			if version < 4 {
				if _, err := tx.Exec(`CREATE TABLE suppliers (id TEXT PRIMARY KEY,body TEXT NOT NULL);
					CREATE TABLE agent_defaults (provider TEXT PRIMARY KEY, supplier_id TEXT NOT NULL REFERENCES suppliers(id));`); err != nil {
					return err
				}
			}
			if version < 5 {
				if _, err := tx.Exec(design.SessionSchema); err != nil {
					return err
				}
			}
			if version < 6 {
				if _, err := tx.Exec(design.AutomationSchema); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(design.DocumentSchema); err != nil {
				return err
			}
		}
		_, err := tx.Exec("PRAGMA user_version=7")
		return err
	})
}

func scanLegacy(s scanner) (LegacyTask, error) {
	var id int64
	var body []byte
	var task LegacyTask
	if err := s.Scan(&id, &body); err != nil {
		return task, err
	}
	err := json.Unmarshal(body, &task)
	task.ID = id
	return task, err
}

// 旧表没有可恢复的图版本，直接迁入卡片，旧记录只用于查看当时的结果。
func (b *Board) migrateLegacy(tx *sql.Tx) error {
	tasks, err := collect(tx, "SELECT id,body FROM tasks ORDER BY json_extract(body,'$.updated') DESC,id", scanLegacy)
	if err != nil {
		return err
	}
	projects := map[string]string{}
	statuses := map[string]string{"draft": "todo", "queued": "todo", "running": "todo", "review": "doing", "done": "done", "failed": "todo", "stopped": "todo"}
	for i, t := range tasks {
		dir, name := t.Workspace, t.Project
		if name != "" {
			dir = b.settings.Load().ProjectsDir
			if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
				dir = filepath.Join(dir, name)
			}
		} else if dir == "" {
			dir = filepath.Join(b.dataDir, "unassigned")
			name = "未分配"
			if err := os.MkdirAll(dir, 0755); err != nil {
				return err
			}
		} else {
			name = fmt.Sprintf("旧任务 %d · %s", t.ID, t.Title)
		}
		dir, err = filepath.Abs(dir)
		if err != nil {
			return err
		}
		if projects[dir] == "" {
			p, err := b.insertProject(tx, Project{Name: name, Path: dir})
			if err != nil {
				return err
			}
			projects[dir] = p.ID
		}
		status := statuses[t.Status]
		if status == "" {
			return fmt.Errorf("旧任务 %d 状态未知 %s", t.ID, t.Status)
		}
		if t.Updated.IsZero() {
			t.Updated = t.Created
		}
		var completed any
		if status == "done" {
			var doneAt sql.NullInt64
			if err = tx.QueryRow("SELECT max(at) FROM events WHERE task_id=? AND kind='status' AND text='已验收，任务完成'", t.ID).Scan(&doneAt); err != nil {
				return err
			}
			switch {
			case doneAt.Valid:
				completed = doneAt.Int64
			case !t.Finished.IsZero():
				completed = t.Finished.UnixMilli()
			default:
				completed = t.Updated.UnixMilli()
			}
		}
		if _, err = tx.Exec("INSERT INTO cards(id,project_id,title,content,status,position,created_at,updated_at,completed_at) VALUES(?,?,?,?,?,?,?,?,?)", t.ID, projects[dir], t.Title, t.Description, status, i, t.Created.UnixMilli(), t.Updated.UnixMilli(), completed); err != nil {
			return err
		}
	}
	// 已被删除的最高编号也不再分配。
	if _, err = tx.Exec("INSERT INTO sqlite_sequence(name,seq) SELECT 'cards',0 WHERE NOT EXISTS(SELECT 1 FROM sqlite_sequence WHERE name='cards')"); err != nil {
		return err
	}
	_, err = tx.Exec("UPDATE sqlite_sequence SET seq=max(seq,coalesce((SELECT seq FROM sqlite_sequence WHERE name='tasks'),0)) WHERE name='cards'")
	return err
}

func (b *Board) Legacy(id int64) (LegacyTask, error) {
	if !b.legacy {
		return LegacyTask{}, ErrMissing
	}
	t, err := scanLegacy(b.db.QueryRow("SELECT id,body FROM tasks WHERE id=?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrMissing
	}
	return t, err
}

func (b *Board) legacyDetail(id int64) (object, error) {
	t, err := b.Legacy(id)
	if errors.Is(err, ErrMissing) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	events, err := collect(b.db, "SELECT id,task_id,attempt,at,actor,kind,text FROM events WHERE task_id=? ORDER BY id DESC", func(s scanner) (legacyEvent, error) {
		var e legacyEvent
		var ms int64
		err := s.Scan(&e.ID, &e.TaskID, &e.Attempt, &ms, &e.Actor, &e.Kind, &e.Text)
		e.At = time.UnixMilli(ms)
		return e, err
	}, id)
	out := object{"status": t.Status, "events": events, "agent": t.Agent, "model": t.Model, "priority": t.Priority, "attempt": t.Attempt, "result": t.Result, "error": t.Error, "feedback": t.Feedback, "hasFiles": t.Workspace != "", "hasPatch": t.BaseCommit != "", "workspace": t.Workspace, "baseCommit": t.BaseCommit, "autoComplete": t.AutoComplete}
	if len(t.Workers) > 0 {
		out["workers"] = t.Workers
	}
	if len(t.Extensions) > 0 {
		out["extensions"] = t.Extensions
	}
	return out, err
}
