package service

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/modhost"
	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

// 蓝图只传 {id}。绑定保留首轮最终选定的配置和扩展标识，不复制凭据、技能正文或对话。
type Session struct {
	ID               string           `json:"-"`
	NativeID         string           `json:"nativeId"`
	Value            nm.Values        `json:"agent"`
	Dir              string           `json:"directory"`
	DirectoryChanged bool             `json:"directoryChanged,omitzero"`
	Executable       string           `json:"executable"`
	Launch           agent.Launch     `json:"launch"`
	Supplier         agent.Connection `json:"supplier"`
}

func SessionID(value any) string {
	ref, _ := value.(nm.Values)
	return nm.Text(ref["id"])
}

func ReadSession(q modhost.Queryer, pid string, ref any) (Session, error) {
	s := Session{ID: SessionID(ref)}
	if s.ID == "" {
		return s, errors.New("未提供会话，请连接已有会话或先调用 Agent")
	}
	var raw []byte
	err := q.QueryRow("SELECT binding_json FROM sessions WHERE id=? AND project_id=?", s.ID, pid).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return s, errors.New("当前项目中找不到该会话")
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(raw, &s)
	if err == nil && s.DirectoryChanged {
		return s, errors.New("项目目录已更改，无法继续旧会话，请重新调用 Agent")
	}
	return s, err
}

func (s *Session) Save(tx *sql.Tx, pid string, ts int64) error {
	_, err := tx.Exec(`INSERT INTO sessions(id,project_id,binding_json,created_at,updated_at) VALUES(?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET updated_at=excluded.updated_at`, s.ID, pid, modhost.Encode(s), ts, ts)
	return err
}

func taskSessionKey(q modhost.Queryer, pid string, in nm.Values) (int64, string, error) {
	t, _ := in["task"].(nm.Values)
	var tid int64
	if err := q.QueryRow("SELECT id FROM cards WHERE id=? AND project_id=?", t["id"], pid).Scan(&tid); err != nil {
		return 0, "", errors.New("请选择当前项目的任务")
	}
	name := strings.TrimSpace(nm.Text(in["name"]))
	if name == "" {
		return 0, "", errors.New("请填写会话名称，例如开发或评审")
	}
	return tid, name, nil
}

func TaskSession(q modhost.Queryer, pid string, in nm.Values) (any, error) {
	tid, name, err := taskSessionKey(q, pid, in)
	if err != nil {
		return nil, err
	}
	var id string
	err = q.QueryRow(`SELECT s.id FROM task_sessions t JOIN sessions s ON s.id=t.session_id
		WHERE t.task_id=? AND t.name=? AND json_extract(s.binding_json,'$.directoryChanged') IS NOT TRUE`, tid, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		// 首次执行可用「是否提供」判断是否需要发起新对话。
		return nil, nil
	}
	return nm.Values{"id": id}, err
}

func (b *Agents) Write(tx *sql.Tx, w *modhost.Mutation) error {
	tid, err := changeTaskSession(tx, w.ProjectID, w.Kind, w.Inputs, w.Outputs)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT OR IGNORE INTO run_tasks VALUES(?,?)", w.RunID, tid)
	return err
}

func changeTaskSession(tx *sql.Tx, pid string, kind string, in, out nm.Values) (int64, error) {
	tid, name, err := taskSessionKey(tx, pid, in)
	if err != nil {
		return 0, err
	}
	if kind == "task.session.remove" {
		_, err = tx.Exec("DELETE FROM task_sessions WHERE task_id=? AND name=?", tid, name)
		return tid, err
	}
	s, err := ReadSession(tx, pid, in["session"])
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(`INSERT INTO task_sessions(task_id,name,session_id) VALUES(?,?,?)
		ON CONFLICT(task_id,name) DO UPDATE SET session_id=excluded.session_id`, tid, name, s.ID)
	out["session"] = in["session"]
	return tid, err
}

func TaskSessions(db *sql.DB, id int64) ([]nm.Values, error) {
	return modhost.Collect(db, `SELECT t.name,s.id,json_extract(s.binding_json,'$.agent.provider'),s.updated_at,coalesce(json_extract(s.binding_json,'$.directoryChanged'),0)
		FROM task_sessions t JOIN sessions s ON t.session_id=s.id WHERE t.task_id=? ORDER BY t.name`, func(row modhost.Scanner) (nm.Values, error) {
		var name, ref, provider string
		var ts int64
		var changed bool
		if err := row.Scan(&name, &ref, &provider, &ts, &changed); err != nil {
			return nil, err
		}
		return nm.Values{"name": name, "id": ref, "provider": provider, "updatedAt": time.UnixMilli(ts).UTC().Format(time.RFC3339Nano), "directoryChanged": changed}, nil
	}, id)
}
