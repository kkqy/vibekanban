// Package service 管理项目文档、目录、版本、任务关联及蓝图读写。
package service

import (
	"database/sql"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
)

type object = bp.Values

type Store struct {
	db            *sql.DB
	updateProject func(*string, func(*sql.Tx) error) error
	dispatch      func(tx *sql.Tx, pid, kind string, payload object, runID string, stepID int64) error
}

// 界面改动由看板开启事务，蓝图直接使用步骤事务，两者都在提交前分发事件。
func Open(db *sql.DB, updateProject func(*string, func(*sql.Tx) error) error,
	dispatch func(tx *sql.Tx, pid, kind string, payload object, runID string, stepID int64) error) (Store, modhost.Service) {
	b := Store{db: db, updateProject: updateProject, dispatch: dispatch}
	return b, modhost.Service{Register: b.register, Read: b.read, Write: b.write}
}

func checkProject(tx *sql.Tx, pid string) error {
	_, err := modhost.ScanString(tx.QueryRow("SELECT id FROM projects WHERE id=?", pid))
	return err
}

func stamp(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano) }

func optional(s string) any {
	if s == "" {
		return nil
	}
	return s
}
