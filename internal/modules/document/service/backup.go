package service

import (
	"crypto/rand"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
)

type BackupDocument struct {
	Document
	TaskIDs  []int64                 `json:"taskIds"`
	Versions []DocumentVersionDetail `json:"versions"`
}

type DocumentFile struct {
	FolderID, Title, Content string
}

// Markdown 包只导出在用文档的当前正文。目录和正文取自同一个快照。
func (b Store) ExportDocuments(pid string) ([]DocumentFolder, []DocumentFile, error) {
	tx, err := b.db.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	if err := checkProject(tx, pid); err != nil {
		return nil, nil, err
	}
	folders, err := documentFolders(tx, pid)
	if err != nil {
		return nil, nil, err
	}
	files, err := modhost.Collect(tx, "SELECT coalesce(d.folder_id,''),v.title,v.content"+currentDocument+
		" WHERE d.project_id=? AND d.deleted_at IS NULL ORDER BY d.folder_id,d.position,d.id", func(s modhost.Scanner) (DocumentFile, error) {
		var f DocumentFile
		err := s.Scan(&f.FolderID, &f.Title, &f.Content)
		return f, err
	}, pid)
	return folders, files, err
}

type DocumentBackup struct {
	DocumentFolders []DocumentFolder `json:"documentFolders,omitempty"`
	Documents       []BackupDocument `json:"documents,omitempty"`
}

// 项目备份包含回收站及全部历史版本，同一篇正文只保存一次。
func (out *DocumentBackup) Export(tx *sql.Tx, pid string) error {
	var err error
	out.DocumentFolders, err = documentFolders(tx, pid)
	if err != nil {
		return err
	}
	out.Documents, err = modhost.Collect(tx, "SELECT "+documentColumns+","+documentTaskIDs+
		currentDocument+" WHERE d.project_id=? ORDER BY d.folder_id,d.position,d.id", func(s modhost.Scanner) (BackupDocument, error) {
		var d BackupDocument
		var ids []byte
		if err := d.scan(s, &ids); err != nil {
			return d, err
		}
		d.ProjectID = ""
		err := json.Unmarshal(ids, &d.TaskIDs)
		return d, err
	}, pid)
	if err != nil || len(out.Documents) == 0 {
		return err
	}
	byID := make(map[string]*BackupDocument, len(out.Documents))
	for i := range out.Documents {
		d := &out.Documents[i]
		d.Versions = make([]DocumentVersionDetail, 0, d.Version)
		byID[d.ID] = d
	}
	// 按版本表主键依次读取正文，文档本身仍按目录和位置排列。
	rows, err := tx.Query("SELECT "+versionColumns+`,v.content,v.document_id FROM document_versions v
		WHERE v.document_id IN (SELECT id FROM documents WHERE project_id=?)
		ORDER BY v.document_id,v.version`, pid)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var v DocumentVersionDetail
		if err := v.scan(rows, &v.Content, &id); err != nil {
			return err
		}
		d := byID[id]
		d.Versions = append(d.Versions, v)
	}
	return rows.Err()
}

type References struct {
	documents, folders map[string]string
}

// 先还原目录树和内容，再把操作和蓝图里的引用换成新项目的编号。恢复不触发文档事件。
func (r *References) Restore(tx *sql.Tx, pid string, tasks map[int64]int64, backup DocumentBackup) error {
	r.documents = make(map[string]string, len(backup.Documents))
	r.folders = make(map[string]string, len(backup.DocumentFolders))
	children := map[string][]DocumentFolder{}
	for _, f := range backup.DocumentFolders {
		children[f.ParentID] = append(children[f.ParentID], f)
	}
	queue := children[""]
	for len(queue) > 0 {
		f := queue[0]
		if f.ID == "" || r.folders[f.ID] != "" || strings.TrimSpace(f.Name) == "" {
			return errors.New("备份中的文档目录无效或重复")
		}
		r.folders[f.ID] = rand.Text()
		if _, err := tx.Exec("INSERT INTO document_folders(id,project_id,parent_id,name,position) VALUES(?,?,?,?,?)",
			r.folders[f.ID], pid, optional(r.folders[f.ParentID]), f.Name, f.Position); err != nil {
			return err
		}
		queue = append(queue[1:], children[f.ID]...)
	}
	if len(r.folders) != len(backup.DocumentFolders) {
		return errors.New("无法还原备份中的文档目录层级")
	}
	for _, d := range backup.Documents {
		folder := r.folders[d.FolderID]
		if d.ID == "" || r.documents[d.ID] != "" || d.FolderID != "" && folder == "" || d.Version < 1 || int64(len(d.Versions)) != d.Version {
			return fmt.Errorf("文档「%s」缺少目录、版本或编号重复", d.Title)
		}
		var stamps [3]any
		for i, value := range []string{d.CreatedAt, d.UpdatedAt, d.DeletedAt} {
			if i == 2 && value == "" {
				continue
			}
			ts, err := time.Parse(time.RFC3339Nano, value)
			if err != nil {
				return fmt.Errorf("文档「%s」的时间无效", d.Title)
			}
			stamps[i] = ts.UnixMilli()
		}
		id := rand.Text()
		r.documents[d.ID] = id
		if _, err := tx.Exec(`INSERT INTO documents(id,project_id,folder_id,version,position,favorite,created_at,updated_at,deleted_at)
			VALUES(?,?,?,?,?,?,?,?,?)`, id, pid, optional(folder), d.Version, d.Position, d.Favorite, stamps[0], stamps[1], stamps[2]); err != nil {
			return err
		}
		for i, v := range d.Versions {
			ts, err := time.Parse(time.RFC3339Nano, v.CreatedAt)
			if err != nil || v.Version != int64(i+1) || strings.TrimSpace(v.Title) == "" {
				return fmt.Errorf("文档「%s」的第 %d 版无效", d.Title, i+1)
			}
			// 运行记录不在备份内，保留来源，不链接到原项目的执行。
			if _, err = tx.Exec(`INSERT INTO document_versions(document_id,version,title,content,source,created_at)
				VALUES(?,?,?,?,?,?)`, id, v.Version, v.Title, v.Content, v.Source, ts.UnixMilli()); err != nil {
				return err
			}
		}
		for _, old := range d.TaskIDs {
			taskID := tasks[old]
			if taskID == 0 {
				return fmt.Errorf("文档「%s」关联的任务 %d 不在备份中", d.Title, old)
			}
			if _, err := tx.Exec("INSERT INTO document_tasks(document_id,task_id) VALUES(?,?)", id, taskID); err != nil {
				return err
			}
		}
	}
	return nil
}

// 已删除的目录可能仍出现在蓝图或文档快照里。保留原标识，空文本会改指根目录。
func (r References) mapFolderID(ref object, key string) {
	if id, found := r.folders[bp.Text(ref[key])]; found {
		ref[key] = id
	}
}

func (r References) RemapDocument(pid string, obj object) error {
	id := r.documents[bp.Text(obj["id"])]
	if id == "" {
		return fmt.Errorf("备份中找不到文档 %s", bp.Text(obj["title"]))
	}
	obj["id"], obj["projectId"] = id, pid
	r.mapFolderID(obj, "folderId")
	return nil
}

// 文档和目录编号是普通文本，恢复时仅改写专门承载这些编号的引脚。
func ReferencePins(n bp.Node, refs map[bp.Endpoint]string) {
	switch n.Kind {
	case "document.move":
		refs[bp.Endpoint{n.ID, "beforeId"}] = "document"
		fallthrough
	case "document.create", "document.list":
		refs[bp.Endpoint{n.ID, "folderId"}] = "folder"
	}
}

func (r References) RemapID(kind string, ref object, key string) error {
	if kind == "folder" {
		r.mapFolderID(ref, key)
		return nil
	}
	id := r.documents[bp.Text(ref[key])]
	if id == "" {
		return fmt.Errorf("备份中找不到文档 %s", bp.Text(ref[key]))
	}
	ref[key] = id
	return nil
}
