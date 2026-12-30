package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/kkqy/vibekanban/docs/design"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	docs "github.com/kkqy/vibekanban/internal/modules/document/service"
)

const opSQL = "SELECT id,name,target,pinned,coalesce(builtin_key,''),params_json,outputs_json FROM operations"

func scanOperation(s scanner) (bp.Operation, error) {
	var o bp.Operation
	var raw, outputs []byte
	if err := s.Scan(&o.ID, &o.Name, &o.Target, &o.Pinned, &o.BuiltinKey, &raw, &outputs); err != nil {
		return o, err
	}
	if err := json.Unmarshal(raw, &o.Params); err != nil {
		return o, err
	}
	err := json.Unmarshal(outputs, &o.Outputs)
	return o, err
}

func catalog(q queryer, pid string) (bp.Catalog, error) {
	var c bp.Catalog
	var err error
	c.Types, err = collect(q, "SELECT definition_json FROM type_defs WHERE project_id=? ORDER BY rowid", func(s scanner) (bp.TypeDef, error) {
		var d bp.TypeDef
		var raw []byte
		if err := s.Scan(&raw); err != nil {
			return d, err
		}
		err := json.Unmarshal(raw, &d)
		return d, err
	}, pid)
	if err != nil {
		return c, err
	}
	c.Operations, err = collect(q, opSQL+" WHERE project_id=? ORDER BY pinned DESC,rowid", scanOperation, pid)
	return c, err
}

func (b *Board) Catalog(pid string) (bp.Catalog, error) {
	c, err := catalog(b.db, pid)
	if err != nil {
		return c, err
	}
	plans, err := b.listeners(b.db, pid)
	if err != nil {
		return c, err
	}
	// 开放设置属于项目，不进入蓝图版本和项目备份。
	rows, err := b.db.Query(`SELECT a.operation_id,a.api_key FROM operation_access a
		JOIN operations o ON o.id=a.operation_id WHERE o.project_id=? AND a.enabled=1`, pid)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	keys := map[string]string{}
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return c, err
		}
		keys[id] = key
	}
	for i := range c.Operations {
		c.Operations[i].OpenKey = keys[c.Operations[i].ID]
		for _, p := range plans {
			c.Operations[i].ListenerCount += len(p.plan.Entries["operation:"+c.Operations[i].ID])
		}
	}
	return c, rows.Err()
}

func insertType(tx *sql.Tx, pid string, t bp.TypeDef) error {
	_, err := tx.Exec("INSERT INTO type_defs VALUES(?,?,?,?,?)", t.ID, pid, t.Name, t.Kind, encode(t))
	return err
}

func (b *Board) SaveType(pid, id string, t bp.TypeDef) (bp.TypeDef, error) {
	b.definitions.Lock()
	defer b.definitions.Unlock()
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		return t, errors.New("请填写类型名称")
	}
	err := b.updateProject(&pid, func(tx *sql.Tx) error {
		var old bp.TypeDef
		if id != "" {
			var raw []byte
			if err := tx.QueryRow("SELECT project_id,definition_json FROM type_defs WHERE id=?", id).Scan(&pid, &raw); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &old); err != nil {
				return err
			}
		}
		c, err := catalog(tx, pid)
		if err != nil {
			return err
		}
		if err := checkType(c, t); err != nil {
			return err
		}
		if id == "" || !sameSignature(old, t) {
			t.ID = uid()
			return insertType(tx, pid, t)
		}
		t.ID = id
		_, err = tx.Exec("UPDATE type_defs SET name=?,definition_json=? WHERE id=?", t.Name, encode(t), id)
		return err
	})
	return t, err
}

func checkType(c bp.Catalog, t bp.TypeDef) error {
	switch t.Kind {
	case "struct":
		if len(t.Fields) == 0 {
			return errors.New("请至少添加一个字段")
		}
		if err := c.CheckFields(t.Fields, false); err != nil {
			return err
		}
		if err := checkFieldKeys(t.Fields); err != nil {
			return err
		}
	case "enum":
		if len(t.Members) == 0 || !slices.Contains([]string{"text", "bool", "int", "decimal"}, t.Base) {
			return errors.New("请设置枚举类型和成员")
		}
		for i, m := range t.Members {
			if m.Name == "" || m.ID == "" || c.Check(t.Base, m.Value) != nil {
				return fmt.Errorf("枚举成员 %d 无效", i+1)
			}
			if slices.ContainsFunc(t.Members[:i], func(prev bp.Member) bool { return prev.ID == m.ID || prev.Value == m.Value }) {
				return errors.New("枚举成员标识和值不能重复")
			}
		}
	default:
		return errors.New("未知类型定义")
	}
	return nil
}

func sameSignature(a, b bp.TypeDef) bool {
	if a.Kind != b.Kind || a.Base != b.Base || len(a.Fields) != len(b.Fields) || len(a.Members) != len(b.Members) {
		return false
	}
	for _, f := range a.Fields {
		if !slices.ContainsFunc(b.Fields, func(x bp.Field) bool { return x.ID == f.ID && x.Type == f.Type }) {
			return false
		}
	}
	for _, m := range a.Members {
		if !slices.ContainsFunc(b.Members, func(x bp.Member) bool { return x.ID == m.ID && reflect.DeepEqual(x.Value, m.Value) }) {
			return false
		}
	}
	return true
}

func writeOperation(tx *sql.Tx, pid string, op bp.Operation) error {
	if op.Outputs == nil {
		op.Outputs = []bp.Field{}
	}
	_, err := tx.Exec(`INSERT INTO operations(id,project_id,name,target,builtin_key,pinned,params_json,outputs_json) VALUES(?,?,?,?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET name=excluded.name,pinned=excluded.pinned,params_json=excluded.params_json,outputs_json=excluded.outputs_json`, op.ID, pid, op.Name, op.Target, optional(op.BuiltinKey), op.Pinned, encode(op.Params), encode(op.Outputs))
	return err
}

func (b *Board) SaveOperation(pid, id string, op bp.Operation, reset bool) (bp.Operation, error) {
	b.definitions.Lock()
	defer b.definitions.Unlock()
	err := b.updateProject(&pid, func(tx *sql.Tx) error {
		op.ID, op.BuiltinKey, op.ListenerCount, op.OpenKey = uid(), "", 0, ""
		if id != "" {
			old, err := scanOperation(tx.QueryRow(opSQL+" WHERE id=?", id))
			if err != nil {
				return err
			}
			if err = tx.QueryRow("SELECT project_id FROM operations WHERE id=?", id).Scan(&pid); err != nil {
				return err
			}
			if reset {
				if old.BuiltinKey != "inventory" {
					return errors.New("只能恢复内置操作")
				}
				op = exampleCatalog().Operations[0]
				op.Pinned = old.Pinned
			}
			if old.Target != op.Target {
				return errors.New("已有操作不能切换触发对象")
			}
			op.ID, op.BuiltinKey = id, old.BuiltinKey
			if !reset {
				renewChangedPins(op.Params, old.Params)
				renewChangedPins(op.Outputs, old.Outputs)
			}
		}
		c, err := catalog(tx, pid)
		if err != nil {
			return err
		}
		if err := checkOperation(c, &op); err != nil {
			return err
		}
		for _, f := range op.Params {
			if v, ok := f.Rule["default"]; ok && c.HasDocument(f.Type) {
				doc, err := docs.ResolveDocumentValue(tx, pid, c, f.Type, v, nil)
				if err != nil {
					return fmt.Errorf("%s %w", f.Name, err)
				}
				f.Rule["default"] = doc
			}
		}
		return writeOperation(tx, pid, op)
	})
	return op, err
}

// 类型变化时为引脚换标识，旧连线需由编辑者重新确认。
func renewChangedPins(fields, previous []bp.Field) {
	for i, f := range fields {
		if slices.ContainsFunc(previous, func(v bp.Field) bool { return v.ID == f.ID && v.Type != f.Type }) {
			fields[i].ID = uid()
		}
	}
}

func checkFieldKeys(fields []bp.Field) error {
	seen := map[string]bool{}
	for i, f := range fields {
		fields[i].Key = strings.TrimSpace(f.Key)
		k := fields[i].ExternalKey()
		if seen[k] {
			return fmt.Errorf("接口字段名 %s 重复", k)
		}
		seen[k] = true
	}
	return nil
}

func checkOperation(c bp.Catalog, op *bp.Operation) error {
	op.Name = strings.TrimSpace(op.Name)
	if op.Name == "" || !slices.Contains([]string{"project", "task", "document"}, op.Target) {
		return errors.New("请填写操作名称并选择项目、任务或文档")
	}
	if op.Params == nil {
		op.Params = []bp.Field{}
	}
	if op.Outputs == nil {
		op.Outputs = []bp.Field{}
	}
	if err := c.CheckFields(op.Params, true); err != nil {
		return err
	}
	if err := c.CheckFields(op.Outputs, false); err != nil {
		return err
	}
	if err := checkFieldKeys(op.Params); err != nil {
		return err
	}
	if err := checkFieldKeys(op.Outputs); err != nil {
		return err
	}
	for _, f := range op.Params {
		if f.ID == "next" || f.ID == "in" || op.Target != "project" && f.ID == op.Target {
			return fmt.Errorf("参数标识 %s 已由事件使用", f.ID)
		}
		if c.HasArtifact(f.Type) {
			return fmt.Errorf("%s 不能接收产物，产物由蓝图发布后返回", f.Name)
		}
	}
	for i, f := range op.Outputs {
		if f.ID == "in" || !publicType(c, f.Type, true) {
			return fmt.Errorf("请检查返回值 %s 的标识和类型", f.Name)
		}
		op.Outputs[i].Rule = nil
		op.Outputs[i].Required = false
	}
	return nil
}

func (b *Board) CopyOperation(id, target string, defaults map[string]int64, documentDefaults map[string]string) (bp.Operation, error) {
	b.definitions.Lock()
	defer b.definitions.Unlock()
	var result bp.Operation
	err := b.updateProject(&target, func(tx *sql.Tx) error {
		var source string
		if err := tx.QueryRow("SELECT project_id FROM operations WHERE id=?", id).Scan(&source); err != nil {
			return err
		}
		c, err := catalog(tx, source)
		if err != nil {
			return err
		}
		result, _ = c.Operation(id)
		result.ID, result.BuiltinKey = uid(), ""
		if source != target && documentDefaults == nil {
			documentDefaults = map[string]string{}
		}
		mapping := map[string]string{}
		var copyType func(string) (string, error)
		copyType = func(typ string) (string, error) {
			if elem, ok := strings.CutSuffix(typ, "[]"); ok {
				mapped, err := copyType(elem)
				return mapped + "[]", err
			}
			if (bp.Catalog{}).Known(typ) {
				return typ, nil
			}
			if m, ok := mapping[typ]; ok {
				return m, nil
			}
			def, ok := c.Type(typ)
			if !ok {
				return "", fmt.Errorf("找不到类型 %s", typ)
			}
			def.ID = uid()
			next := def.Kind + ":" + def.ID
			mapping[typ] = next
			def.Fields = slices.Clone(def.Fields)
			for i, f := range def.Fields {
				mapped, err := copyType(f.Type)
				if err != nil {
					return "", err
				}
				def.Fields[i].Type = mapped
			}
			return next, insertType(tx, target, def)
		}
		for i, f := range result.Params {
			result.Params[i].Type, err = copyType(f.Type)
			if err != nil {
				return err
			}
			if f.Type == "task" && f.Rule["default"] != nil {
				t, err := task(tx, defaults[f.ID])
				if err != nil || t.ProjectID != target {
					return fmt.Errorf("请为 %s 选择目标项目的任务", f.Name)
				}
				f.Rule["default"] = object{"resolve": "task", "taskId": t.ID}
			}
			if v, ok := f.Rule["default"]; ok && c.HasDocument(f.Type) {
				doc, err := docs.ResolveDocumentValue(tx, target, c, f.Type, v, documentDefaults)
				if err != nil {
					return fmt.Errorf("请为 %s 选择目标项目的文档", f.Name)
				}
				f.Rule["default"] = doc
			}
		}
		for i, f := range result.Outputs {
			result.Outputs[i].Type, err = copyType(f.Type)
			if err != nil {
				return err
			}
		}
		return writeOperation(tx, target, result)
	})
	return result, err
}

func exampleCatalog() bp.Catalog {
	var c bp.Catalog
	data, _ := design.Examples.ReadFile("examples/catalog.json")
	if err := json.Unmarshal(data, &c); err != nil {
		panic(err)
	}
	return c
}

// 模板中的演示 ID 映射为当前项目的本地定义，图内的节点和引脚 ID 保持不变。
func (b *Board) installTemplates(tx *sql.Tx, pid string) error {
	c := exampleCatalog()
	priority, suggestion := c.Types[0], c.Types[1]
	priority.ID, suggestion.ID = uid(), uid()
	for i, f := range suggestion.Fields {
		if f.Type == "enum:priority" {
			suggestion.Fields[i].Type = "enum:" + priority.ID
		}
	}
	for _, d := range []bp.TypeDef{priority, suggestion} {
		if err := insertType(tx, pid, d); err != nil {
			return err
		}
	}
	inventory := c.Operations[0]
	inventory.ID = uid()
	if err := writeOperation(tx, pid, inventory); err != nil {
		return err
	}
	for _, t := range []struct{ file, name string }{{"default-development", "默认开发"}, {"inventory", "项目盘点"}} {
		data, err := design.Examples.ReadFile("examples/" + t.file + ".json")
		if err != nil {
			return err
		}
		body := strings.NewReplacer("struct:suggestion", "struct:"+suggestion.ID, `"inventory"`, encode(inventory.ID)).Replace(string(data))
		var g bp.Graph
		if err := json.Unmarshal([]byte(body), &g); err != nil {
			return err
		}
		h := Blueprint{ID: uid(), ProjectID: pid, Name: t.name, Enabled: true}
		rev, err := prepareRevision(tx, h, g)
		if err != nil {
			return err
		}
		if err := saveRevision(tx, &h, rev); err != nil {
			return err
		}
	}
	return nil
}
