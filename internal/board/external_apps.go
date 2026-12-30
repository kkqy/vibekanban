package board

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"strings"
)

type ExternalApp struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Enabled    bool           `json:"enabled"`
	CreatedAt  string         `json:"createdAt"`
	Token      string         `json:"token,omitempty"`
	Operations []AppOperation `json:"operations"`
}

type AppOperation struct {
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName"`
	OperationID string `json:"operationId"`
	Name        string `json:"name"`
	Key         string `json:"key"`
}

const appSQL = "SELECT id,name,enabled,created_at FROM external_apps"

func scanApp(s scanner) (ExternalApp, error) {
	a := ExternalApp{Operations: []AppOperation{}}
	var ts int64
	err := s.Scan(&a.ID, &a.Name, &a.Enabled, &ts)
	a.CreatedAt = stamp(ts)
	return a, err
}

func (b *Board) AuthenticateApp(token string) (ExternalApp, error) {
	digest := sha256.Sum256([]byte(token))
	return scanApp(b.db.QueryRow(appSQL+" WHERE enabled=1 AND token_hash=?", digest[:]))
}

const appGrants = `SELECT p.id,p.name,o.id,o.name,a.api_key FROM operation_grants g
    JOIN operation_access a ON a.operation_id=g.operation_id
    JOIN operations o ON o.id=g.operation_id JOIN projects p ON p.id=o.project_id
    WHERE g.app_id=? AND a.enabled=1 ORDER BY p.name,o.name`

func appOperations(q queryer, id string) ([]AppOperation, error) {
	return collect(q, appGrants, func(s scanner) (AppOperation, error) {
		var a AppOperation
		err := s.Scan(&a.ProjectID, &a.ProjectName, &a.OperationID, &a.Name, &a.Key)
		return a, err
	}, id)
}

func (b *Board) ExternalApps() ([]ExternalApp, error) {
	list, err := collect(b.db, appSQL+" ORDER BY created_at DESC,rowid DESC", scanApp)
	if err != nil {
		return nil, err
	}
	for i, a := range list {
		list[i].Operations, err = appOperations(b.db, a.ID)
		if err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (b *Board) SaveExternalApp(id, name string, enabled, rotate bool) (ExternalApp, error) {
	name = strings.TrimSpace(name)
	if !rotate && name == "" {
		return ExternalApp{}, errors.New("请填写应用名称")
	}
	var result ExternalApp
	err := b.update(func(tx *sql.Tx) error {
		var token string
		var err error
		if id == "" || rotate {
			token = "vk_" + uid()
			digest := sha256.Sum256([]byte(token))
			if id == "" {
				id = uid()
				_, err = tx.Exec("INSERT INTO external_apps(id,name,enabled,token_hash,created_at) VALUES(?,?,1,?,?)", id, name, digest[:], now())
			} else {
				_, err = tx.Exec("UPDATE external_apps SET token_hash=? WHERE id=?", digest[:], id)
			}
		} else {
			_, err = tx.Exec("UPDATE external_apps SET name=?,enabled=? WHERE id=?", name, enabled, id)
		}
		if err != nil {
			return err
		}
		result, err = scanApp(tx.QueryRow(appSQL+" WHERE id=?", id))
		if err != nil {
			return err
		}
		result.Token = token
		result.Operations, err = appOperations(tx, id)
		return err
	})
	return result, err
}
