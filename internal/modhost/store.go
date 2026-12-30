// Package modhost 提供看板与业务模块共用的数据库访问约定和管理接口。
package modhost

import (
	"database/sql"
	"encoding/json"
	"errors"
)

type Queryer interface {
	QueryRow(string, ...any) *sql.Row
	Query(string, ...any) (*sql.Rows, error)
}

type Scanner interface{ Scan(...any) error }

var ErrMissing = errors.New("未找到对应的记录")
var ErrConflict = errors.New("该操作已经结束或当前状态不允许此操作")

func Encode(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}
func Collect[T any](q Queryer, stmt string, scan func(Scanner) (T, error), args ...any) ([]T, error) {
	rows, err := q.Query(stmt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func ScanString(row Scanner) (string, error) {
	var value string
	err := row.Scan(&value)
	return value, err
}
