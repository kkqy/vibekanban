package board

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type ProjectBackup struct {
	Format  int     `json:"format"`
	Project Project `json:"project"`
	bp.Catalog
	Blueprints      []BackupBlueprint `json:"blueprints"`
	Tasks           []Task            `json:"tasks"`
	DocumentFolders []DocumentFolder  `json:"documentFolders,omitempty"`
	Documents       []BackupDocument  `json:"documents,omitempty"`
	ProfileNames    map[string]string `json:"profileNames,omitempty"`
	profileBindings map[string]string
}

type BackupBlueprint struct {
	Name  string   `json:"name"`
	Graph bp.Graph `json:"graph"`
}

type RestoreInput struct {
	Backup          ProjectBackup     `json:"backup"`
	Name            string            `json:"name"`
	Path            string            `json:"path"`
	ProfileBindings map[string]string `json:"profileBindings,omitempty"`
}

// 在同一读快照中导出定义、任务和文档，不复制工作目录、运行记录和会话。
func (b *Board) ExportProject(id string) (ProjectBackup, error) {
	out := ProjectBackup{Format: 1}
	tx, err := b.db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	out.Project, err = project(tx, id)
	if err != nil {
		return out, err
	}
	out.Project.ID, out.Project.Path = "", ""
	out.Catalog, err = catalog(tx, id)
	if err != nil {
		return out, err
	}
	out.Tasks, err = cards(tx, id, true)
	if err != nil {
		return out, err
	}
	for i := range out.Tasks {
		out.Tasks[i].ProjectID = ""
	}
	if err := out.exportDocuments(tx, id); err != nil {
		return out, err
	}
	out.Blueprints, err = collect(tx, `SELECT b.name,v.graph_json FROM blueprints b
		JOIN blueprint_versions v ON v.blueprint_id=b.id AND v.version=b.saved_version
		WHERE b.project_id=? ORDER BY b.rowid`, func(s scanner) (BackupBlueprint, error) {
		var item BackupBlueprint
		var raw []byte
		if err := s.Scan(&item.Name, &raw); err != nil {
			return item, err
		}
		err := json.Unmarshal(raw, &item.Graph)
		return item, err
	}, id)
	if err != nil {
		return out, err
	}
	out.ProfileNames = map[string]string{}
	r := backupRefs{tx: tx, catalog: out.Catalog, exportNames: out.ProfileNames}
	if out.Project.DefaultProfileID != "" {
		if err := r.profile(out.Project.DefaultProfileID); err != nil {
			return out, err
		}
	}
	for _, op := range out.Operations {
		for _, f := range op.Params {
			if err := r.value(f.Type, f.Rule["default"]); err != nil {
				return out, err
			}
		}
	}
	for _, item := range out.Blueprints {
		if err := r.graph(item.Graph); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (b *Board) RestoreProject(ctx context.Context, input RestoreInput) (Project, error) {
	backup := input.Backup
	p := backup.Project
	if backup.Format != 1 || strings.TrimSpace(p.Name) == "" || p.Commands == nil || backup.Tasks == nil || backup.Blueprints == nil || backup.Types == nil || backup.Operations == nil {
		return Project{}, errors.New("备份格式不支持或内容不完整，请选择项目导出的 JSON 文件")
	}
	// 重映射时修改的是副本，同一份备份可以恢复到多个项目。
	backup.profileBindings = input.ProfileBindings
	if p.DefaultProfileID != "" {
		p.DefaultProfileID = cmp.Or(input.ProfileBindings[p.DefaultProfileID], p.DefaultProfileID)
	}
	backup.Catalog = bp.Decode[bp.Catalog](backup.Catalog)
	backup.Blueprints = bp.Decode[[]BackupBlueprint](backup.Blueprints)
	// 路径和项目名由本次恢复指定。其余选项沿用创建项目时的校验。
	options := object{"name": input.Name, "path": input.Path, "description": p.Description, "commands": p.Commands,
		"concurrency": p.Concurrency, "defaultProfileId": p.DefaultProfileID}
	return b.createProject(ctx, options, &backup)
}

// 只替换有明确类型的引用。正文、命令参数、模板和节点标识等字符串保持原样。
type backupRefs struct {
	tx                    *sql.Tx
	project               Project
	catalog               bp.Catalog
	types, operations     map[string]string
	tasks                 map[int64]int64
	documents, folders    map[string]string
	exportNames, bindings map[string]string
}

// 导出时只查询本项目引用的代理名称。恢复时仅采用明确的映射，不按同名匹配。
func (r backupRefs) profile(id string) error {
	if _, found := r.exportNames[id]; found {
		return nil
	}
	var name string
	err := r.tx.QueryRow("SELECT name FROM agent_profiles WHERE id=?", id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		if r.exportNames == nil {
			return fmt.Errorf("找不到代理配置 %s，请为它选择当前看板中的配置", id)
		}
		// 原配置已删除时保留编号，恢复时仍可手动选择。
		name = id
	} else if err != nil {
		return err
	}
	if r.exportNames != nil {
		r.exportNames[id] = name
	}
	return nil
}

func (r backupRefs) profileRef(ref object) error {
	id := bp.Text(ref["profileId"])
	if mapped := r.bindings[id]; mapped != "" {
		id = mapped
		ref["profileId"] = id
	}
	return r.profile(id)
}

func (backup ProjectBackup) restore(tx *sql.Tx, p Project) error {
	r := backupRefs{tx: tx, project: p, bindings: backup.profileBindings, types: map[string]string{}, operations: map[string]string{}, tasks: map[int64]int64{}}
	for _, task := range backup.Tasks {
		if task.ID <= 0 || r.tasks[task.ID] != 0 || strings.TrimSpace(task.Title) == "" || !slices.Contains([]string{"todo", "doing", "done"}, task.Status) ||
			(task.Status == "done") != (task.CompletedAt != "") || task.Position < 0 || task.ContentVersion < 1 {
			return fmt.Errorf("备份中的任务 %d 无效或重复", task.ID)
		}
		var stamps [4]any
		for i, value := range []string{task.CreatedAt, task.UpdatedAt, task.CompletedAt, task.ArchivedAt} {
			if i >= 2 && value == "" {
				continue
			}
			t, err := time.Parse(time.RFC3339Nano, value)
			if err != nil {
				return fmt.Errorf("任务 %d 的时间无效", task.ID)
			}
			stamps[i] = t.UnixMilli()
		}
		var id int64
		if err := tx.QueryRow(`INSERT INTO cards(project_id,title,content,status,position,created_at,updated_at,completed_at,archived_at,content_version)
			VALUES(?,?,?,?,?,?,?,?,?,?) RETURNING id`, p.ID, task.Title, task.Content, task.Status, task.Position,
			stamps[0], stamps[1], stamps[2], stamps[3], task.ContentVersion).Scan(&id); err != nil {
			return err
		}
		r.tasks[task.ID] = id
	}
	if err := r.restoreDocuments(backup); err != nil {
		return err
	}
	// 类型按定义顺序导出，每项仅可引用内置类型和先前已经通过校验的类型。
	for _, d := range backup.Types {
		old := d.Kind + ":" + d.ID
		if d.ID == "" || strings.TrimSpace(d.Name) == "" || r.types[old] != "" || (bp.Catalog{}).Known(old) {
			return fmt.Errorf("备份中的类型 %s 无效或重复", d.Name)
		}
		d.ID = uid()
		for i, f := range d.Fields {
			d.Fields[i].Type = r.mapType(f.Type)
		}
		if err := checkType(r.catalog, d); err != nil {
			return fmt.Errorf("类型 %s 无效，%w", d.Name, err)
		}
		if err := insertType(tx, p.ID, d); err != nil {
			return err
		}
		r.types[old] = d.Kind + ":" + d.ID
		r.catalog.Types = append(r.catalog.Types, d)
	}
	for _, op := range backup.Operations {
		if op.ID == "" || r.operations[op.ID] != "" || op.BuiltinKey != "" && (op.BuiltinKey != "inventory" || op.Target != "project") {
			return fmt.Errorf("备份中的操作 %s 无效或重复", op.Name)
		}
		r.operations[op.ID] = uid()
		op.ID, op.ListenerCount, op.OpenKey = r.operations[op.ID], 0, ""
		for i, f := range op.Outputs {
			op.Outputs[i].Type = r.mapType(f.Type)
		}
		for i, f := range op.Params {
			op.Params[i].Type = r.mapType(f.Type)
			if err := r.value(op.Params[i].Type, f.Rule["default"]); err != nil {
				return fmt.Errorf("操作 %s 参数 %s 无效，%w", op.Name, f.Name, err)
			}
		}
		if err := checkOperation(r.catalog, &op); err != nil {
			return fmt.Errorf("操作 %s 无效，%w", op.Name, err)
		}
		if err := writeOperation(tx, p.ID, op); err != nil {
			return err
		}
		r.catalog.Operations = append(r.catalog.Operations, op)
	}
	for _, item := range backup.Blueprints {
		h := Blueprint{ID: uid(), ProjectID: p.ID, Name: strings.TrimSpace(item.Name)}
		if h.Name == "" {
			return errors.New("备份中的蓝图缺少名称")
		}
		if err := r.graph(item.Graph); err != nil {
			return fmt.Errorf("蓝图 %s 无效，%w", h.Name, err)
		}
		rev, err := prepareRevision(tx, h, item.Graph)
		if err != nil {
			return fmt.Errorf("蓝图 %s 无效，%w", h.Name, err)
		}
		if err := saveRevision(tx, &h, rev); err != nil {
			return err
		}
	}
	return nil
}

func (r backupRefs) mapType(typ string) string {
	base := strings.TrimRight(typ, "[]")
	if mapped := r.types[base]; mapped != "" {
		return mapped + typ[len(base):]
	}
	return typ
}

func (r backupRefs) mapTaskID(ref object, key string) error {
	old := numberID(ref[key])
	id, found := r.tasks[old]
	if !found {
		return fmt.Errorf("备份中找不到任务 %d", old)
	}
	ref[key] = float64(id)
	return nil
}

// 已删除的目录可能仍出现在蓝图或文档快照里。保留原标识，空文本会改指根目录。
func (r backupRefs) mapFolderID(ref object, key string) {
	if id, found := r.folders[bp.Text(ref[key])]; found {
		ref[key] = id
	}
}

func (r backupRefs) value(typ string, v any) error {
	if element, ok := strings.CutSuffix(typ, "[]"); ok {
		items, _ := v.([]any)
		for _, item := range items {
			if err := r.value(element, item); err != nil {
				return err
			}
		}
		return nil
	}
	obj, ok := v.(object)
	if !ok {
		return nil
	}
	switch typ {
	case "document":
		if r.exportNames != nil {
			return nil
		}
		id := r.documents[bp.Text(obj["id"])]
		if id == "" {
			return fmt.Errorf("备份中找不到文档 %s", bp.Text(obj["title"]))
		}
		obj["id"], obj["projectId"] = id, r.project.ID
		r.mapFolderID(obj, "folderId")
	case "task", "struct:task":
		if r.exportNames != nil {
			return nil
		}
		if obj["resolve"] == "task" {
			return r.mapTaskID(obj, "taskId")
		}
		obj["projectId"] = r.project.ID
		return r.mapTaskID(obj, "id")
	case "agent":
		if obj["resolve"] == "profile" {
			return r.profileRef(obj)
		}
	default:
		def, _ := r.catalog.Type(typ)
		for _, field := range def.Fields {
			if err := r.value(field.Type, obj[field.ID]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r backupRefs) graph(g bp.Graph) error {
	// 编号引脚是普通整数或文本。组合输入或常量仅在专供同类编号时才改写。
	refs := map[bp.Endpoint]string{}
	for _, n := range g.Nodes {
		if r.exportNames != nil {
			break
		}
		switch n.Kind {
		case "task.get":
			refs[bp.Endpoint{n.ID, "id"}] = "task"
		case "document.move":
			refs[bp.Endpoint{n.ID, "beforeId"}] = "document"
			fallthrough
		case "document.create", "document.list":
			refs[bp.Endpoint{n.ID, "folderId"}] = "folder"
		}
	}
	targets := map[bp.Endpoint][]bp.Endpoint{}
	for _, edge := range g.Edges {
		targets[edge.From] = append(targets[edge.From], edge.To)
	}
	remapID := func(pins []bp.Endpoint, ref object, key string) error {
		if len(pins) == 0 || ref[key] == nil || ref[key] == "" {
			return nil
		}
		kind := refs[pins[0]]
		if kind == "" || slices.ContainsFunc(pins, func(pin bp.Endpoint) bool { return refs[pin] != kind }) {
			return nil
		}
		if kind == "task" {
			return r.mapTaskID(ref, key)
		}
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
	for i, v := range g.Variables {
		g.Variables[i].Type = r.mapType(v.Type)
		if err := r.value(g.Variables[i].Type, v.Initial); err != nil {
			return err
		}
	}
	for _, group := range g.Composites {
		for i, port := range group.Ports {
			group.Ports[i].Type = r.mapType(port.Type)
			if err := remapID(port.Targets, port.Rule, "default"); err != nil {
				return err
			}
			if err := r.value(group.Ports[i].Type, port.Rule["default"]); err != nil {
				return err
			}
		}
	}
	for _, n := range g.Nodes {
		switch n.Kind {
		case "event.operation.project", "event.operation.task", "event.operation.document",
			"operation.emit.project", "operation.emit.task", "operation.emit.document", "call.return":
			if r.exportNames != nil {
				break
			}
			id := r.operations[n.Str("operationId")]
			if id == "" {
				return errors.New("引用了备份中没有的操作")
			}
			n.Config["operationId"] = id
		case "agent.profile":
			if err := r.profileRef(n.Config); err != nil {
				return err
			}
		case "project.command":
			if r.exportNames == nil && !slices.ContainsFunc(r.project.Commands, func(c ProjectCommand) bool { return c.ID == n.Str("commandId") }) {
				return fmt.Errorf("找不到项目命令 %s", n.Str("commandId"))
			}
		}
		for _, key := range []string{"type", "itemType", "keyType", "outputType", "of"} {
			if typ := n.Str(key); typ != "" {
				n.Config[key] = r.mapType(typ)
			}
		}
		bindings, _ := n.Config["inputTypes"].(object)
		for key, typ := range bindings {
			bindings[key] = r.mapType(bp.Text(typ))
		}
		for _, key := range []string{"args", "outputs", "fields"} {
			fields, _ := n.Config[key].([]any)
			for _, value := range fields {
				field, _ := value.(object)
				if typ := bp.Text(field["type"]); typ != "" {
					mapped := r.mapType(typ)
					field["type"] = mapped
					rule, _ := field["rule"].(object)
					if err := r.value(mapped, rule["default"]); err != nil {
						return err
					}
				}
			}
		}
		if n.Kind == "constant" {
			if err := remapID(targets[bp.Endpoint{n.ID, "value"}], n.Config, "value"); err != nil {
				return err
			}
			if err := r.value(n.Str("type"), n.Config["value"]); err != nil {
				return err
			}
		}
		if len(n.Inputs) > 0 {
			desc, err := bp.Describe(n, g, r.catalog)
			if err != nil {
				return err
			}
			for _, pin := range desc.Ports {
				if pin.Direction == "in" {
					if err := remapID([]bp.Endpoint{{n.ID, pin.ID}}, n.Inputs[pin.ID], "default"); err != nil {
						return err
					}
					if err := r.value(pin.Type, n.Inputs[pin.ID]["default"]); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
