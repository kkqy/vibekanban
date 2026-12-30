package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
)

func ActiveDocumentMeta(q modhost.Queryer, pid, id string) (Document, error) {
	doc, err := documentMeta(q, pid, id)
	if errors.Is(err, sql.ErrNoRows) || doc.DeletedAt != "" {
		return Document{}, errors.New("请选择当前项目中未删除的文档")
	}
	return doc, err
}

func BindDocumentParams(q modhost.Queryer, pid string, c bp.Catalog, fields []bp.Field, values object) error {
	for _, f := range fields {
		if v, ok := values[f.ID]; ok && c.HasDocument(f.Type) {
			resolved, err := ResolveDocumentValue(q, pid, c, f.Type, v, nil)
			if err != nil {
				return fmt.Errorf("%s %w", f.Name, err)
			}
			values[f.ID] = resolved
		}
	}
	return nil
}

// 只沿文档字段替换快照，保留原图和已执行步骤的值。跨项目复制时先按旧标识查找新文档。
func ResolveDocumentValue(q modhost.Queryer, pid string, c bp.Catalog, typ string, v any, mapping map[string]string) (any, error) {
	if typ == "document" {
		ref := v.(object)
		id := bp.Text(ref["id"])
		if mapping != nil {
			id = mapping[id]
		}
		doc, err := ActiveDocumentMeta(q, pid, id)
		if err != nil {
			return nil, err
		}
		return bp.Decode[object](doc), nil
	}
	if elem, ok := strings.CutSuffix(typ, "[]"); ok {
		items := slices.Clone(v.([]any))
		for i, item := range items {
			value, err := ResolveDocumentValue(q, pid, c, elem, item, mapping)
			if err != nil {
				return nil, err
			}
			items[i] = value
		}
		return items, nil
	}
	obj := maps.Clone(v.(object))
	def, _ := c.Type(typ)
	for _, f := range def.Fields {
		if c.HasDocument(f.Type) {
			value, err := ResolveDocumentValue(q, pid, c, f.Type, obj[f.ID], mapping)
			if err != nil {
				return nil, err
			}
			obj[f.ID] = value
		}
	}
	return obj, nil
}

func (b Store) read(_ context.Context, p modhost.Project, n bp.Node, in object) (any, error) {
	var filter DocumentFilter
	switch n.Kind {
	case "document.list":
		filter.FolderID = bp.Text(in["folderId"])
		filter.Root = in["folderId"] == ""
	case "document.search":
		filter.Query = bp.Text(in["query"])
		if strings.TrimSpace(filter.Query) == "" {
			return nil, errors.New("请填写搜索文本")
		}
	case "task.documents":
		t, _ := in["task"].(object)
		if err := b.db.QueryRow("SELECT id FROM cards WHERE id=? AND project_id=?", t["id"], p.ID).Scan(&filter.TaskID); err != nil {
			return nil, errors.New("请选择当前项目的任务")
		}
	}
	list, err := b.Documents(p.ID, filter)
	return bp.Decode[[]any](list), err
}

func (b Store) write(tx *sql.Tx, w *modhost.Mutation) error {
	pid, kind, in, out := w.ProjectID, w.Kind, w.Inputs, w.Outputs
	ref, _ := in["document"].(object)
	id := bp.Text(ref["id"])
	if kind != "document.create" && id == "" {
		return errors.New("请提供目标文档")
	}
	if kind == "document.read" {
		// 正文、版本和引用取自同一次读取，后续步骤只使用本步骤的输出。
		doc, err := document(tx, pid, id)
		if errors.Is(err, sql.ErrNoRows) || doc.DeletedAt != "" {
			return errors.New("找不到文档或文档已移入回收站")
		}
		if err != nil {
			return err
		}
		out["document"], out["content"], out["version"] = doc.Document, doc.Content, doc.Version
		return nil
	}
	change := bp.Decode[DocumentChange](in)
	_, change.Action, _ = strings.CutLast(kind, ".")
	switch kind {
	case "document.edit":
		if in["baseVersion"] == nil {
			change.BaseVersion = bp.Decode[int64](ref["version"])
		}
	case "document.move":
		if in["folderId"] == nil {
			return errors.New("请选择目标目录")
		}
	case "task.document.link", "task.document.unlink":
		t, _ := in["task"].(object)
		change.TaskID = bp.Decode[int64](t["id"])
		if change.TaskID <= 0 {
			return errors.New("请提供目标任务")
		}
	}
	doc, err := b.changeDocument(tx, pid, id, change, w.RunID, w.StepID)
	if errors.Is(err, ErrDocumentConflict) {
		w.Exit = "conflict"
		w.Diagnostic = &bp.Diagnostic{Code: "document_conflict", Message: err.Error()}
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("未找到当前项目中的目标文档")
	}
	if err != nil {
		return err
	}
	out["document"] = doc.Document
	return nil
}
