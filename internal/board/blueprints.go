package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type Blueprint struct {
	ID            string `json:"id"`
	ProjectID     string `json:"projectId"`
	Name          string `json:"name"`
	Enabled       bool   `json:"enabled"`
	ActiveVersion int    `json:"activeVersion"`
	SavedVersion  int    `json:"savedVersion"`
	Busy          bool   `json:"busy"`
	ActiveRuns    int    `json:"activeRuns"`
}
type Revision struct {
	Blueprint Blueprint  `json:"blueprint"`
	Version   int        `json:"version"`
	Graph     bp.Graph   `json:"graph"`
	Catalog   bp.Catalog `json:"catalog"`
	CreatedAt string     `json:"createdAt"`
}

type InvalidGraph []bp.Diagnostic

func (e InvalidGraph) Error() string { return e[0].Message }

const headSQL = `SELECT id,project_id,name,enabled,active_version,saved_version,
 (SELECT count(*) FROM runs WHERE blueprint_id=blueprints.id AND finished_at IS NULL)
 FROM blueprints`

func scanHead(s scanner) (Blueprint, error) {
	var b Blueprint
	err := s.Scan(&b.ID, &b.ProjectID, &b.Name, &b.Enabled, &b.ActiveVersion, &b.SavedVersion, &b.ActiveRuns)
	b.Busy = b.ActiveRuns > 0
	return b, err
}

func head(q queryer, id string) (Blueprint, error) {
	return scanHead(q.QueryRow(headSQL+" WHERE id=?", id))
}
func (b *Board) Blueprints(pid string) ([]Blueprint, error) {
	return collect(b.db, headSQL+" WHERE project_id=? ORDER BY rowid", scanHead, pid)
}
func revision(q queryer, id string, version int) (Revision, error) {
	var rev Revision
	var err error
	rev.Blueprint, err = head(q, id)
	if err != nil {
		return rev, err
	}
	if version == 0 {
		version = rev.Blueprint.SavedVersion
	}
	var graph, cat []byte
	var ts int64
	if err = q.QueryRow("SELECT graph_json,catalog_json,created_at FROM blueprint_versions WHERE blueprint_id=? AND version=?", id, version).Scan(&graph, &cat, &ts); err != nil {
		return rev, err
	}
	rev.Version, rev.CreatedAt = version, stamp(ts)
	if err = json.Unmarshal(graph, &rev.Graph); err != nil {
		return rev, err
	}
	err = json.Unmarshal(cat, &rev.Catalog)
	return rev, err
}

func (b *Board) Revision(id string, version int) (Revision, error) {
	return revision(b.db, id, version)
}

type planKey struct {
	id      string
	version int
}
type listener struct {
	planKey
	plan *bp.Plan
}

func (b *Board) plan(q queryer, id string, ver int) (*bp.Plan, error) {
	key := planKey{id, ver}
	if v, ok := b.plans.Load(key); ok {
		return v.(*bp.Plan), nil
	}
	rev, err := revision(q, id, ver)
	if err != nil {
		return nil, err
	}
	plan, issues := bp.Compile(rev.Graph, rev.Catalog)
	if len(issues) > 0 {
		return nil, InvalidGraph(issues)
	}
	b.plans.Store(key, plan)
	return plan, nil
}

func (b *Board) listeners(q queryer, pid string) ([]listener, error) {
	list, err := collect(q, "SELECT id,active_version FROM blueprints WHERE project_id=? AND enabled=1", func(s scanner) (listener, error) {
		var l listener
		err := s.Scan(&l.id, &l.version)
		return l, err
	}, pid)
	if err != nil {
		return nil, err
	}
	for i, l := range list {
		list[i].plan, err = b.plan(q, l.id, l.version)
		if err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (b *Board) Validate(pid string, g bp.Graph) (*bp.Plan, []bp.Diagnostic, error) {
	c, err := catalog(b.db, pid)
	if err != nil {
		return nil, nil, err
	}
	p, diagnostics := bp.Compile(g, c)
	return p, diagnostics, nil
}

func saveRevision(tx *sql.Tx, h Blueprint, version int, g bp.Graph, c bp.Catalog) error {
	if _, issues := bp.Compile(g, c); len(issues) > 0 {
		return InvalidGraph(issues)
	}
	if _, err := tx.Exec("INSERT INTO blueprint_versions VALUES(?,?,?,?,?)", h.ID, version, encode(g), encode(c), now()); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE blueprints SET saved_version=? WHERE id=?", version, h.ID); err != nil {
		return err
	}
	if h.Busy {
		return nil
	}
	return activate(tx, h.ID, version, g)
}

func activate(tx *sql.Tx, id string, version int, g bp.Graph) error {
	for _, v := range g.Variables {
		if _, err := tx.Exec("INSERT OR IGNORE INTO variable_values VALUES(?,?,?,?)", id, v.ID, encode(v.Initial), now()); err != nil {
			return err
		}
	}
	_, err := tx.Exec("UPDATE blueprints SET active_version=? WHERE id=?", version, id)
	return err
}

func activateIfIdle(tx *sql.Tx, id string) error {
	h, err := head(tx, id)
	if err != nil || h.Busy || h.ActiveVersion == h.SavedVersion {
		return err
	}
	rev, err := revision(tx, id, h.SavedVersion)
	if err != nil {
		return err
	}
	return activate(tx, id, h.SavedVersion, rev.Graph)
}

func (b *Board) createBlueprint(tx *sql.Tx, pid, name string, enabled bool, g bp.Graph) (Blueprint, error) {
	h := Blueprint{ID: uid(), ProjectID: pid, Name: strings.TrimSpace(name), Enabled: enabled, ActiveVersion: 1, SavedVersion: 1}
	if h.Name == "" {
		return h, errors.New("请填写蓝图名称")
	}
	c, err := catalog(tx, pid)
	if err != nil {
		return h, err
	}
	if _, err = tx.Exec("INSERT INTO blueprints VALUES(?,?,?,?,1,1)", h.ID, pid, h.Name, enabled); err != nil {
		return h, err
	}
	return h, saveRevision(tx, h, 1, g, c)
}

func (b *Board) CreateBlueprint(pid, name string, enabled bool, g bp.Graph) (Blueprint, error) {
	var h Blueprint
	err := b.update(func(tx *sql.Tx) error {
		var err error
		h, err = b.createBlueprint(tx, pid, name, enabled, g)
		return err
	})
	return h, err
}

func (b *Board) UpdateBlueprint(id string, name *string, enabled *bool, g *bp.Graph) (Blueprint, error) {
	var result Blueprint
	err := b.update(func(tx *sql.Tx) error {
		h, err := head(tx, id)
		if err != nil {
			return err
		}
		if name != nil {
			h.Name = strings.TrimSpace(*name)
			if h.Name == "" {
				return errors.New("请填写蓝图名称")
			}
		}
		if enabled != nil {
			h.Enabled = *enabled
		}
		if _, err = tx.Exec("UPDATE blueprints SET name=?,enabled=? WHERE id=?", h.Name, h.Enabled, id); err != nil {
			return err
		}
		if g != nil {
			c, err := catalog(tx, h.ProjectID)
			if err != nil {
				return err
			}
			old, err := revision(tx, id, h.SavedVersion)
			if err != nil {
				return err
			}
			for _, v := range g.Variables {
				if prev, ok := old.Graph.Variable(v.ID); ok && prev.Type != v.Type {
					return fmt.Errorf("变量 %s 更换类型需要使用新的标识", v.Name)
				}
			}
			if err = saveRevision(tx, h, h.SavedVersion+1, *g, c); err != nil {
				return err
			}
		}
		result, err = head(tx, id)
		return err
	})
	return result, err
}

type VariableValue struct {
	VariableID string `json:"variableId"`
	Value      any    `json:"value"`
	UpdatedAt  string `json:"updatedAt"`
}

func variable(q queryer, bid, id string) (VariableValue, error) {
	v := VariableValue{VariableID: id}
	var raw []byte
	var ts int64
	if err := q.QueryRow("SELECT value_json,updated_at FROM variable_values WHERE blueprint_id=? AND variable_id=?", bid, id).Scan(&raw, &ts); err != nil {
		return v, err
	}
	v.UpdatedAt = stamp(ts)
	err := json.Unmarshal(raw, &v.Value)
	return v, err
}

func (b *Board) Variables(id string) ([]VariableValue, error) {
	h, err := head(b.db, id)
	if err != nil {
		return nil, err
	}
	p, err := b.plan(b.db, id, h.ActiveVersion)
	if err != nil {
		return nil, err
	}
	list := []VariableValue{}
	for _, item := range p.Graph.Variables {
		v, err := variable(b.db, id, item.ID)
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, nil
}

func (b *Board) SetVariable(bid, id string, path []string, value any, reset bool) (VariableValue, error) {
	var out VariableValue
	err := b.update(func(tx *sql.Tx) error {
		h, err := head(tx, bid)
		if err != nil {
			return err
		}
		p, err := b.plan(tx, bid, h.ActiveVersion)
		if err != nil {
			return err
		}
		if reset {
			v, ok := p.Graph.Variable(id)
			if !ok {
				return ErrMissing
			}
			path, value = nil, v.Initial
		}
		if value == nil {
			return errors.New("请提供新值")
		}
		out, err = writeVariable(tx, p, bid, id, path, value)
		return err
	})
	return out, err
}

// 属性更新始终读取写事务内的最新值，返回值由当前步骤独立持有。
func writeVariable(tx *sql.Tx, p *bp.Plan, bid, id string, path []string, value any) (VariableValue, error) {
	var out VariableValue
	v, ok := p.Graph.Variable(id)
	if !ok {
		return out, ErrMissing
	}
	current, err := variable(tx, bid, id)
	if err != nil || value == nil {
		return current, err
	}
	typ, err := p.Catalog.FieldType(v.Type, path, true)
	if err != nil {
		return out, err
	}
	if d := p.Catalog.Check(typ, value); d != nil {
		return out, d
	}
	if len(path) == 0 {
		current.Value = value
	} else {
		parent := current.Value
		for _, key := range path[:len(path)-1] {
			parent = parent.(object)[key]
		}
		parent.(object)[path[len(path)-1]] = value
	}
	ts := now()
	current.UpdatedAt = stamp(ts)
	_, err = tx.Exec("UPDATE variable_values SET value_json=?,updated_at=? WHERE blueprint_id=? AND variable_id=?", encode(current.Value), ts, bid, id)
	return current, err
}
