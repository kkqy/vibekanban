package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

// 蓝图只传 {id}。绑定保留首轮最终选定的配置和扩展标识，不复制凭据、技能正文或对话。
type session struct {
	ID               string           `json:"-"`
	NativeID         string           `json:"nativeId"`
	Value            object           `json:"agent"`
	Dir              string           `json:"directory"`
	DirectoryChanged bool             `json:"directoryChanged,omitzero"`
	Executable       string           `json:"executable"`
	Launch           agent.Launch     `json:"launch"`
	Supplier         agent.Connection `json:"supplier"`
}

func sessionID(in object) string {
	ref, _ := in["session"].(object)
	return bp.Text(ref["id"])
}

func readSession(q queryer, pid string, in object) (session, error) {
	s := session{ID: sessionID(in)}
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

func taskSessionKey(q queryer, pid string, in object) (int64, string, error) {
	t, _ := in["task"].(object)
	tid := numberID(t["id"])
	current, err := task(q, tid)
	if err != nil || current.ProjectID != pid {
		return 0, "", errors.New("请选择当前项目的任务")
	}
	name := strings.TrimSpace(bp.Text(in["name"]))
	if name == "" {
		return 0, "", errors.New("请填写会话名称，例如开发或评审")
	}
	return tid, name, nil
}

func taskSession(q queryer, pid string, in object) (any, error) {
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
	return object{"id": id}, err
}

func changeTaskSession(tx *sql.Tx, r *Run, kind string, in, out object) error {
	tid, name, err := taskSessionKey(tx, r.ProjectID, in)
	if err != nil {
		return err
	}
	if kind == "task.session.remove" {
		_, err = tx.Exec("DELETE FROM task_sessions WHERE task_id=? AND name=?", tid, name)
	} else {
		s, err := readSession(tx, r.ProjectID, in)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(`INSERT INTO task_sessions(task_id,name,session_id) VALUES(?,?,?)
			ON CONFLICT(task_id,name) DO UPDATE SET session_id=excluded.session_id`, tid, name, s.ID); err != nil {
			return err
		}
		out["session"] = in["session"]
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT OR IGNORE INTO run_tasks VALUES(?,?)", r.ID, tid)
	return err
}
