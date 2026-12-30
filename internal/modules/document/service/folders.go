package service

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"

	"github.com/kkqy/vibekanban/internal/modhost"
)

type DocumentFolder struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

type DocumentFolderChange struct {
	Action   string `json:"action"`
	Name     string `json:"name"`
	ParentID string `json:"parentId"`
	BeforeID string `json:"beforeId"`
}

const folderSQL = "SELECT id,coalesce(parent_id,''),name,position FROM document_folders WHERE project_id=?"

func scanDocumentFolder(s modhost.Scanner) (DocumentFolder, error) {
	var folder DocumentFolder
	err := s.Scan(&folder.ID, &folder.ParentID, &folder.Name, &folder.Position)
	return folder, err
}

func documentFolders(q modhost.Queryer, pid string) ([]DocumentFolder, error) {
	return modhost.Collect(q, folderSQL+" ORDER BY parent_id,position,id", scanDocumentFolder, pid)
}

func (b Store) DocumentFolders(pid string) ([]DocumentFolder, error) {
	return documentFolders(b.db, pid)
}

// 目录和文档在各自的同级列表里排序。插入时只后移目标及其后面的条目。
func documentPosition(tx *sql.Tx, pid, parent, before string, folder bool) (int, error) {
	table, where := "documents", " WHERE project_id=? AND folder_id IS ? AND deleted_at IS NULL"
	if folder {
		table, where = "document_folders", " WHERE project_id=? AND parent_id IS ?"
	}
	if parent != "" {
		var found bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM document_folders WHERE project_id=? AND id=?)", pid, parent).Scan(&found); err != nil {
			return 0, err
		}
		if !found {
			return 0, errors.New("请选择当前项目中的目录")
		}
	}
	var pos int
	if before == "" {
		err := tx.QueryRow("SELECT coalesce(max(position),-1)+1 FROM "+table+where, pid, optional(parent)).Scan(&pos)
		return pos, err
	}
	err := tx.QueryRow("SELECT position FROM "+table+where+" AND id=?", pid, optional(parent), before).Scan(&pos)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errors.New("目标位置不在所选目录中")
	}
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec("UPDATE "+table+" SET position=position+1"+where+" AND position>=?", pid, optional(parent), pos)
	return pos, err
}

func (b Store) ChangeDocumentFolder(pid, id string, c DocumentFolderChange) (DocumentFolder, error) {
	var f DocumentFolder
	err := b.updateProject(&pid, func(tx *sql.Tx) error {
		var err error
		if c.Action == "create" {
			if id != "" {
				return errors.New("不能在已有目录上执行新建操作")
			}
			if err = checkProject(tx, pid); err != nil {
				return err
			}
			f.ID = rand.Text()
		} else {
			f, err = scanDocumentFolder(tx.QueryRow(folderSQL+" AND id=?", pid, id))
			if err != nil {
				return err
			}
		}
		switch c.Action {
		case "delete":
			var occupied bool
			err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM document_folders WHERE parent_id=?)
				OR EXISTS(SELECT 1 FROM documents WHERE folder_id=? AND deleted_at IS NULL)`, id, id).Scan(&occupied)
			if err != nil {
				return err
			}
			if occupied {
				return errors.New("请先移出目录中的文档和子目录")
			}
			_, err = tx.Exec("DELETE FROM document_folders WHERE id=?", id)
			return err
		case "create", "rename":
			f.Name = strings.TrimSpace(c.Name)
			if f.Name == "" {
				return errors.New("请填写目录名称")
			}
			if c.Action == "rename" {
				_, err = tx.Exec("UPDATE document_folders SET name=? WHERE id=?", f.Name, id)
				return err
			}
		case "move":
			var cycle bool
			err = tx.QueryRow(`WITH RECURSIVE parents(id,parent_id) AS (
				SELECT id,parent_id FROM document_folders WHERE id=? AND project_id=?
				UNION ALL SELECT f.id,f.parent_id FROM document_folders f JOIN parents p ON f.id=p.parent_id
			) SELECT EXISTS(SELECT 1 FROM parents WHERE id=?)`, c.ParentID, pid, id).Scan(&cycle)
			if err != nil {
				return err
			}
			if cycle {
				return errors.New("不能把目录移到自身或自己的子目录中")
			}
		default:
			return errors.New("不支持此目录操作")
		}
		f.ParentID = c.ParentID
		f.Position, err = documentPosition(tx, pid, c.ParentID, c.BeforeID, true)
		if err != nil {
			return err
		}
		if c.Action == "create" {
			_, err = tx.Exec("INSERT INTO document_folders(id,project_id,parent_id,name,position) VALUES(?,?,?,?,?)", f.ID, pid, optional(f.ParentID), f.Name, f.Position)
		} else {
			_, err = tx.Exec("UPDATE document_folders SET parent_id=?,position=? WHERE id=?", optional(f.ParentID), f.Position, id)
		}
		return err
	})
	return f, err
}
