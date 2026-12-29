package board

import (
	"database/sql"
	"encoding/json/v2"
	"errors"
	"strings"
)

type Document struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Title     string `json:"title"`
	FolderID  string `json:"folderId"`
	Version   int64  `json:"version"`
	Position  int    `json:"position"`
	Favorite  bool   `json:"favorite"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
	DeletedAt string `json:"deletedAt,omitempty"`
}

type DocumentDetail struct {
	Document
	Content string  `json:"content"`
	TaskIDs []int64 `json:"taskIds"`
}

type DocumentVersion struct {
	Version      int64  `json:"version"`
	Title        string `json:"title"`
	Source       string `json:"source"`
	RunID        string `json:"runId,omitempty"`
	RunAvailable bool   `json:"runAvailable,omitempty"`
	CreatedAt    string `json:"createdAt"`
}

type DocumentVersionDetail struct {
	DocumentVersion
	Content string `json:"content"`
}

type DocumentFilter struct {
	Query, FolderID         string
	TaskID                  int64
	Root, Deleted, Favorite bool
}

type DocumentChange struct {
	Action      string  `json:"action"`
	Title       *string `json:"title"`
	Content     *string `json:"content"`
	FolderID    string  `json:"folderId"`
	BeforeID    string  `json:"beforeId"`
	Version     int64   `json:"version"`
	BaseVersion int64   `json:"baseVersion"`
	Favorite    *bool   `json:"favorite"`
	TaskID      int64   `json:"taskId"`
	TaskIDs     []int64 `json:"taskIds"`
}

var ErrDocumentConflict = errors.New("文档已有新版本，请对照最新内容后再保存")

const documentColumns = `d.id,d.project_id,v.title,coalesce(d.folder_id,''),d.version,d.position,d.favorite,d.created_at,d.updated_at,d.deleted_at`
const documentTaskIDs = `(SELECT json_group_array(task_id ORDER BY task_id) FROM document_tasks WHERE document_id=d.id)`
const currentDocument = ` FROM documents d JOIN document_versions v ON v.document_id=d.id AND v.version=d.version`

func (d *Document) scan(s scanner, extra ...any) error {
	var created, updated int64
	var deleted sql.NullInt64
	fields := []any{&d.ID, &d.ProjectID, &d.Title, &d.FolderID, &d.Version, &d.Position, &d.Favorite, &created, &updated, &deleted}
	if err := s.Scan(append(fields, extra...)...); err != nil {
		return err
	}
	d.CreatedAt, d.UpdatedAt = stamp(created), stamp(updated)
	if deleted.Valid {
		d.DeletedAt = stamp(deleted.Int64)
	}
	return nil
}

func scanDocument(s scanner) (Document, error) {
	var d Document
	err := d.scan(s)
	return d, err
}

func documentMeta(q queryer, pid, id string) (Document, error) {
	return scanDocument(q.QueryRow("SELECT "+documentColumns+currentDocument+" WHERE d.project_id=? AND d.id=?", pid, id))
}

func document(q queryer, pid, id string) (DocumentDetail, error) {
	var d DocumentDetail
	var ids []byte
	row := q.QueryRow("SELECT "+documentColumns+",v.content,"+documentTaskIDs+
		currentDocument+" WHERE d.project_id=? AND d.id=?", pid, id)
	if err := d.scan(row, &d.Content, &ids); err != nil {
		return d, err
	}
	err := json.Unmarshal(ids, &d.TaskIDs)
	return d, err
}

func (b *Board) Document(pid, id string) (DocumentDetail, error) {
	return document(b.db, pid, id)
}

func documents(q queryer, pid string, f DocumentFilter) ([]Document, error) {
	stmt := "SELECT " + documentColumns + currentDocument + " WHERE d.project_id=? AND (d.deleted_at IS NOT NULL)=?"
	args := []any{pid, f.Deleted}
	if f.FolderID != "" || f.Root {
		stmt += " AND d.folder_id IS ?"
		args = append(args, optional(f.FolderID))
	}
	if f.Favorite {
		stmt += " AND d.favorite=1"
	}
	if f.TaskID != 0 {
		stmt += " AND d.id IN (SELECT document_id FROM document_tasks WHERE task_id=?)"
		args = append(args, f.TaskID)
	}
	if term := strings.TrimSpace(f.Query); term != "" {
		stmt += " AND (instr(lower(v.title),lower(?)) OR instr(lower(v.content),lower(?)))"
		args = append(args, term, term)
	}
	return collect(q, stmt+" ORDER BY d.deleted_at DESC,d.folder_id,d.position,d.id", scanDocument, args...)
}

func (b *Board) Documents(pid string, f DocumentFilter) ([]Document, error) {
	return documents(b.db, pid, f)
}

const versionColumns = `v.version,v.title,v.source,coalesce(v.run_id,''),v.created_at`
const documentHistory = ` FROM document_versions v JOIN documents d ON d.id=v.document_id WHERE d.project_id=? AND d.id=?`

func (v *DocumentVersion) scan(s scanner, extra ...any) error {
	var created int64
	if err := s.Scan(append([]any{&v.Version, &v.Title, &v.Source, &v.RunID, &created}, extra...)...); err != nil {
		return err
	}
	v.CreatedAt = stamp(created)
	return nil
}

func (b *Board) DocumentVersions(pid, id string) ([]DocumentVersion, error) {
	return collect(b.db, "SELECT "+versionColumns+",EXISTS (SELECT 1 FROM runs WHERE id=v.run_id)"+documentHistory+" ORDER BY v.version DESC", func(s scanner) (DocumentVersion, error) {
		var v DocumentVersion
		err := v.scan(s, &v.RunAvailable)
		return v, err
	}, pid, id)
}

func scanDocumentVersionDetail(s scanner) (DocumentVersionDetail, error) {
	var v DocumentVersionDetail
	err := v.scan(s, &v.Content)
	return v, err
}

func documentVersion(q queryer, pid, id string, version int64) (DocumentVersionDetail, error) {
	return scanDocumentVersionDetail(q.QueryRow("SELECT "+versionColumns+",v.content"+documentHistory+" AND v.version=?", pid, id, version))
}

func (b *Board) DocumentVersion(pid, id string, version int64) (DocumentVersionDetail, error) {
	return documentVersion(b.db, pid, id, version)
}

func (b *Board) ChangeDocument(pid, id string, c DocumentChange) (DocumentDetail, error) {
	var out DocumentDetail
	err := b.updateProject(&pid, func(tx *sql.Tx) error {
		var err error
		out, err = b.changeDocument(tx, pid, id, c, Origin{})
		return err
	})
	return out, err
}

// 手动操作和蓝图共用写事务。追加读取当前正文，编辑和历史恢复核对打开时的版本号。
func (b *Board) changeDocument(tx *sql.Tx, pid, id string, c DocumentChange, origin Origin) (DocumentDetail, error) {
	var before DocumentDetail
	var err error
	if c.Action == "create" {
		if id != "" {
			return DocumentDetail{}, errors.New("不能在已有文档上执行新建操作")
		}
		if _, err = project(tx, pid); err != nil {
			return DocumentDetail{}, err
		}
		id = uid()
	} else {
		if c.Action == "edit" || c.Action == "append" {
			before, err = document(tx, pid, id)
		} else {
			before.Document, err = documentMeta(tx, pid, id)
		}
		if err != nil {
			return DocumentDetail{}, err
		}
		if (before.DeletedAt != "") != (c.Action == "restore") {
			return DocumentDetail{}, ErrConflict
		}
		if c.Action == "edit" || c.Action == "restoreVersion" {
			if c.BaseVersion <= 0 {
				return DocumentDetail{}, errors.New("请提供读取文档时的原版本")
			}
			if c.BaseVersion != before.Version {
				return DocumentDetail{}, ErrDocumentConflict
			}
		}
	}
	ts := now()
	d := before
	var kind string
	var deleted any
	var links []int64
	switch c.Action {
	case "create", "edit":
		kind = "document.edited"
		if c.Action == "edit" && c.Title == nil && c.Content == nil {
			return DocumentDetail{}, errors.New("请提供新标题或新正文")
		}
		if c.Title != nil {
			d.Title = strings.TrimSpace(*c.Title)
		}
		if d.Title == "" {
			return DocumentDetail{}, errors.New("请填写文档标题")
		}
		if c.Content != nil {
			d.Content = *c.Content
		}
		if c.Action == "create" {
			kind = "document.created"
			d.FolderID = c.FolderID
			d.Favorite = c.Favorite != nil && *c.Favorite
			links = c.TaskIDs
		}
	case "append":
		if c.Content == nil {
			return DocumentDetail{}, errors.New("请提供追加内容")
		}
		kind = "document.edited"
		d.Content += *c.Content
	case "restoreVersion":
		kind = "document.edited"
		v, err := documentVersion(tx, pid, id, c.Version)
		if err != nil {
			return DocumentDetail{}, err
		}
		d.Title, d.Content = v.Title, v.Content
	case "move":
		if c.FolderID == before.FolderID {
			// 排序值允许有空隙，直接比较下一篇在用文档。末尾用空标识表示。
			var next string
			err = tx.QueryRow(`SELECT id FROM documents WHERE project_id=? AND folder_id IS ?
				AND deleted_at IS NULL AND (position,id)>(?,?) ORDER BY position,id LIMIT 1`,
				pid, optional(c.FolderID), before.Position, id).Scan(&next)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return DocumentDetail{}, err
			}
			if c.BeforeID == next || c.BeforeID == id {
				return document(tx, pid, id)
			}
		}
		kind = "document.moved"
		d.FolderID = c.FolderID
	case "restore":
		kind = "document.restored"
	case "delete":
		kind = "document.deleted"
		deleted = ts
	case "favorite":
		if c.Favorite == nil {
			return DocumentDetail{}, errors.New("请指定是否收藏文档")
		}
		d.Favorite = *c.Favorite
	case "link", "unlink":
		links = []int64{c.TaskID}
	default:
		return DocumentDetail{}, errors.New("不支持此文档操作")
	}
	if kind == "document.created" || kind == "document.edited" {
		if c.Action != "restoreVersion" && d.Title == before.Title && d.Content == before.Content {
			return before, nil
		}
		d.Version++
	}
	if c.Action == "create" || c.Action == "move" || c.Action == "restore" {
		d.Position, err = documentPosition(tx, pid, d.FolderID, c.BeforeID, false)
		if err != nil {
			return DocumentDetail{}, err
		}
	}
	if c.Action == "create" {
		_, err = tx.Exec(`INSERT INTO documents(id,project_id,folder_id,version,position,favorite,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?)`, id, pid, optional(d.FolderID), d.Version, d.Position, d.Favorite, ts, ts)
	} else {
		_, err = tx.Exec(`UPDATE documents SET folder_id=?,version=?,position=?,favorite=?,updated_at=?,deleted_at=? WHERE id=?`,
			optional(d.FolderID), d.Version, d.Position, d.Favorite, ts, deleted, id)
	}
	if err != nil {
		return DocumentDetail{}, err
	}
	if d.Version != before.Version {
		source := "user"
		if origin.RunID != "" {
			source = "blueprint"
		}
		_, err = tx.Exec(`INSERT INTO document_versions(document_id,version,title,content,source,run_id,created_at)
			VALUES(?,?,?,?,?,?,?)`, id, d.Version, d.Title, d.Content, source, optional(origin.RunID), ts)
		if err != nil {
			return DocumentDetail{}, err
		}
	}
	for _, taskID := range links {
		var found bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM cards WHERE project_id=? AND id=?)", pid, taskID).Scan(&found); err != nil {
			return DocumentDetail{}, err
		}
		if !found {
			return DocumentDetail{}, errors.New("请选择当前项目中的任务")
		}
		if c.Action == "unlink" {
			_, err = tx.Exec("DELETE FROM document_tasks WHERE document_id=? AND task_id=?", id, taskID)
		} else {
			_, err = tx.Exec("INSERT OR IGNORE INTO document_tasks(document_id,task_id) VALUES(?,?)", id, taskID)
		}
		if err != nil {
			return DocumentDetail{}, err
		}
	}
	after, err := document(tx, pid, id)
	if err != nil {
		return DocumentDetail{}, err
	}
	if kind != "" {
		payload := object{"after": after.Document}
		if before.ID != "" {
			payload["before"] = before.Document
		}
		if _, err := b.dispatchEvent(tx, pid, kind, "", 0, payload, origin); err != nil {
			return DocumentDetail{}, err
		}
	}
	return after, nil
}
