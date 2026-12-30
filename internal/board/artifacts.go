package board

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type Artifact struct {
	ID             string  `json:"id"`
	ProjectID      string  `json:"projectId"`
	RunID          string  `json:"runId"`
	TaskIDs        []int64 `json:"taskIds"`
	Name           string  `json:"name"`
	Size           int64   `json:"size"`
	SHA256         string  `json:"sha256"`
	CreatedAt      string  `json:"createdAt"`
	HistoryCleared bool    `json:"historyCleared,omitzero"`
}

const artifactSQL = `SELECT id,project_id,run_id,task_ids_json,name,size,sha256,created_at,
	NOT EXISTS(SELECT 1 FROM runs WHERE id=artifacts.run_id) FROM artifacts`

func scanArtifact(s scanner) (Artifact, error) {
	var a Artifact
	var ids []byte
	var ts int64
	if err := s.Scan(&a.ID, &a.ProjectID, &a.RunID, &ids, &a.Name, &a.Size, &a.SHA256, &ts, &a.HistoryCleared); err != nil {
		return a, err
	}
	a.CreatedAt = stamp(ts)
	err := json.Unmarshal(ids, &a.TaskIDs)
	return a, err
}

func (b *Board) ProjectArtifacts(projectID string) ([]Artifact, error) {
	return collect(b.db, artifactSQL+" WHERE project_id=? ORDER BY created_at DESC,id DESC", scanArtifact, projectID)
}

func artifactByID(q queryer, id string) (Artifact, error) {
	return scanArtifact(q.QueryRow(artifactSQL+" WHERE id=?", id))
}

func (b *Board) Artifact(id string) (Artifact, error) {
	return artifactByID(b.db, id)
}

func (b *Board) artifactPath(id string) string {
	return filepath.Join(b.dataDir, "artifacts", id)
}

func (b *Board) OpenArtifact(id string) (Artifact, *os.File, error) {
	a, err := b.Artifact(id)
	if err != nil {
		return a, nil, err
	}
	file, err := os.Open(b.artifactPath(a.ID))
	return a, file, err
}

// 在写事务外复制文件并计算摘要。登记前，下载接口还查不到这个编号。
func (b *Board) copyArtifact(w *work) (*Artifact, error) {
	in := w.inputs.Values
	path := bp.Text(in["path"])
	if path == "" {
		return nil, errors.New("未提供文件路径")
	}
	name := cmp.Or(strings.TrimSpace(bp.Text(in["name"])), filepath.Base(path))
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return nil, errors.New("产物名称应为单个文件名")
	}
	root, err := os.OpenRoot(w.project.Path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("只能发布项目内的普通文件")
	}
	src, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	stop := context.AfterFunc(w.ctx, func() { src.Close() })
	defer stop()

	a := &Artifact{ID: uid(), Name: name}
	dst := b.artifactPath(a.ID)
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	hash := sha256.New()
	a.Size, err = io.Copy(io.MultiWriter(file, hash), src)
	if err = errors.Join(err, file.Close()); err != nil {
		os.Remove(dst)
		return nil, err
	}
	a.SHA256 = hex.EncodeToString(hash.Sum(nil))
	return a, nil
}

func (a *Artifact) save(tx *sql.Tx, r Run) error {
	ts := now()
	a.ProjectID, a.RunID, a.TaskIDs, a.CreatedAt = r.ProjectID, r.ID, r.TaskIDs, stamp(ts)
	_, err := tx.Exec(`INSERT INTO artifacts(id,project_id,run_id,task_ids_json,name,size,sha256,created_at)
		VALUES(?,?,?,?,?,?,?,?)`, a.ID, a.ProjectID, a.RunID, encode(a.TaskIDs), a.Name, a.Size, a.SHA256, ts)
	return err
}
