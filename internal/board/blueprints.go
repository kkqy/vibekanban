package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type Blueprint struct {
	ID            string `json:"id"`
	ProjectID     string `json:"projectId"`
	Name          string `json:"name"`
	Enabled       bool   `json:"enabled"`
	Problem       string `json:"problem,omitempty"`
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
type VersionInfo struct {
	Version   int    `json:"version"`
	CreatedAt string `json:"createdAt"`
}

var ErrBlueprintConflict = errors.New("蓝图已有更新，请先对比最新版本")

type InvalidGraph []bp.Diagnostic

func (e InvalidGraph) Error() string { return e[0].Message }

const headSQL = `SELECT id,project_id,name,enabled,active_version,saved_version,
 (SELECT count(*) FROM runs r WHERE r.blueprint_id=blueprints.id AND ` + liveRuns + `)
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
	list, err := collect(b.db, headSQL+" WHERE project_id=? ORDER BY rowid", scanHead, pid)
	if err != nil {
		return nil, err
	}
	return list, b.checkModules(list)
}

func (b *Board) withModuleProblem(h Blueprint, err error) (Blueprint, error) {
	if err != nil {
		return h, err
	}
	list := []Blueprint{h}
	err = b.checkModules(list)
	return list[0], err
}

func revision(q queryer, id string, version int) (Revision, error) {
	h, err := head(q, id)
	if err != nil {
		return Revision{}, err
	}
	if version == 0 {
		version = h.SavedVersion
	}
	rev, err := loadVersion(q, id, version)
	rev.Blueprint = h
	return rev, err
}

func loadVersion(q queryer, id string, version int) (Revision, error) {
	var rev Revision
	var graph, cat []byte
	var ts int64
	if err := q.QueryRow("SELECT graph_json,catalog_json,created_at FROM blueprint_versions WHERE blueprint_id=? AND version=?", id, version).Scan(&graph, &cat, &ts); err != nil {
		return rev, err
	}
	rev.Version, rev.CreatedAt = version, stamp(ts)
	if err := json.Unmarshal(graph, &rev.Graph); err != nil {
		return rev, err
	}
	err := json.Unmarshal(cat, &rev.Catalog)
	return rev, err
}

func (b *Board) Revision(id string, version int) (Revision, error) {
	rev, err := revision(b.db, id, version)
	rev.Blueprint, err = b.withModuleProblem(rev.Blueprint, err)
	return rev, err
}

func (b *Board) Versions(id string) ([]VersionInfo, error) {
	list, err := collect(b.db, `SELECT version,created_at FROM blueprint_versions
 WHERE blueprint_id=? ORDER BY version DESC`, func(s scanner) (VersionInfo, error) {
		var version int
		var ts int64
		err := s.Scan(&version, &ts)
		return VersionInfo{Version: version, CreatedAt: stamp(ts)}, err
	}, id)
	if err == nil && len(list) == 0 {
		return nil, ErrMissing
	}
	return list, err
}

func (b *Board) plan(q queryer, id string, ver int) (*bp.Plan, error) {
	key := planKey{id, ver}
	if plan := b.plans.get(key); plan != nil {
		return plan, nil
	}
	rev, err := loadVersion(q, id, ver)
	if err != nil {
		return nil, err
	}
	plan, issues := bp.Compile(rev.Graph, rev.Catalog)
	if len(issues) > 0 {
		return nil, InvalidGraph(issues)
	}
	b.plans.put(key, plan)
	return plan, nil
}

func (b *Board) listeners(q queryer, pid string) ([]compiledVersion, error) {
	list, err := collect(q, "SELECT id,active_version FROM blueprints WHERE project_id=? AND enabled=1", func(s scanner) (compiledVersion, error) {
		var l compiledVersion
		err := s.Scan(&l.id, &l.version)
		return l, err
	}, pid)
	if err != nil {
		return nil, err
	}
	// 模块启停只影响新分发，进行中的执行和回放仍使用原版本的编译计划。
	unavailable := b.unavailableModule()
	available := list[:0]
	for _, l := range list {
		l.plan, err = b.plan(q, l.id, l.version)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(l.plan.Modules, unavailable) {
			available = append(available, l)
		}
	}
	return available, nil
}

func (b *Board) Ports(pid string, g bp.Graph, c *bp.Catalog) (map[string]bp.Descriptor, error) {
	if c == nil {
		current, err := catalog(b.db, pid)
		if err != nil {
			return nil, err
		}
		c = &current
	}
	return bp.Layout(g, *c), nil
}

func (b *Board) Validate(pid string, g bp.Graph) ([]bp.Diagnostic, error) {
	c, err := catalog(b.db, pid)
	if err != nil {
		return nil, err
	}
	_, diagnostics := bp.Compile(g, c)
	return append(diagnostics, moduleIssues(g, b.ModuleProblems())...), nil
}

type preparedRevision struct {
	graph, catalog string
	initial        map[string]string
}

func versionVariables(q queryer, id string, version int) ([]bp.Variable, error) {
	var raw []byte
	if err := q.QueryRow(`SELECT coalesce(json_extract(graph_json,'$.variables'),'[]')
 FROM blueprint_versions WHERE blueprint_id=? AND version=?`, id, version).Scan(&raw); err != nil {
		return nil, err
	}
	var vars []bp.Variable
	err := json.Unmarshal(raw, &vars)
	return vars, err
}

func initialValues(vars []bp.Variable) map[string]string {
	values := make(map[string]string)
	for _, v := range vars {
		if !v.Local() {
			values[v.ID] = encode(v.Initial)
		}
	}
	return values
}

// 用户保存时仅串行编辑定义，校验和编码不占用写事务。安装模板时复用项目创建事务的目录。
func prepareRevision(q queryer, h Blueprint, g bp.Graph) (preparedRevision, error) {
	c, err := catalog(q, h.ProjectID)
	if err != nil {
		return preparedRevision{}, err
	}
	if h.SavedVersion != 0 && len(g.Variables) > 0 {
		previous, err := versionVariables(q, h.ID, h.SavedVersion)
		if err != nil {
			return preparedRevision{}, err
		}
		types := make(map[string]string, len(previous))
		for _, v := range previous {
			types[v.ID] = v.Type
		}
		for _, v := range g.Variables {
			if prev, ok := types[v.ID]; ok && prev != v.Type {
				return preparedRevision{}, fmt.Errorf("变量 %s 更换类型需要使用新的标识", v.Name)
			}
		}
	}
	if _, issues := bp.Compile(g, c); len(issues) > 0 {
		return preparedRevision{}, InvalidGraph(issues)
	}
	return preparedRevision{graph: encode(g), catalog: encode(c), initial: initialValues(g.Variables)}, nil
}

func saveRevision(tx *sql.Tx, h *Blueprint, rev preparedRevision) error {
	h.SavedVersion++
	if !h.Busy {
		h.ActiveVersion = h.SavedVersion
	}
	var err error
	if h.SavedVersion == 1 {
		_, err = tx.Exec("INSERT INTO blueprints VALUES(?,?,?,?,1,1)", h.ID, h.ProjectID, h.Name, h.Enabled)
	} else {
		_, err = tx.Exec("UPDATE blueprints SET name=?,enabled=?,active_version=?,saved_version=? WHERE id=?", h.Name, h.Enabled, h.ActiveVersion, h.SavedVersion, h.ID)
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO blueprint_versions VALUES(?,?,?,?,?)", h.ID, h.SavedVersion, rev.graph, rev.catalog, now()); err != nil {
		return err
	}
	if h.Busy {
		return nil
	}
	return initializeVariables(tx, h.ID, rev.initial)
}

func initializeVariables(tx *sql.Tx, id string, initial map[string]string) error {
	for key, value := range initial {
		if _, err := tx.Exec("INSERT OR IGNORE INTO variable_values VALUES(?,?,?,?)", id, key, value, now()); err != nil {
			return err
		}
	}
	return nil
}

func activateIfIdle(tx *sql.Tx, id string) error {
	h, err := head(tx, id)
	if err != nil || h.Busy || h.ActiveVersion == h.SavedVersion {
		return err
	}
	vars, err := versionVariables(tx, id, h.SavedVersion)
	if err != nil {
		return err
	}
	if err := initializeVariables(tx, id, initialValues(vars)); err != nil {
		return err
	}
	_, err = tx.Exec("UPDATE blueprints SET active_version=? WHERE id=?", h.SavedVersion, id)
	return err
}

func (b *Board) CreateBlueprint(pid, name string, enabled bool, g bp.Graph) (Blueprint, error) {
	h := Blueprint{ID: uid(), ProjectID: pid, Name: strings.TrimSpace(name), Enabled: enabled}
	if h.Name == "" {
		return h, errors.New("请填写蓝图名称")
	}
	b.definitions.Lock()
	defer b.definitions.Unlock()
	rev, err := prepareRevision(b.db, h, g)
	if err != nil {
		return h, err
	}
	err = b.updateProject(&pid, func(tx *sql.Tx) error {
		return saveRevision(tx, &h, rev)
	})
	return b.withModuleProblem(h, err)
}

func (b *Board) UpdateBlueprint(id string, name *string, enabled *bool) (Blueprint, error) {
	b.definitions.Lock()
	defer b.definitions.Unlock()
	var h Blueprint
	err := b.updateProject(&h.ProjectID, func(tx *sql.Tx) error {
		var err error
		h, err = head(tx, id)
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
		_, err = tx.Exec("UPDATE blueprints SET name=?,enabled=? WHERE id=?", h.Name, h.Enabled, id)
		return err
	})
	return b.withModuleProblem(h, err)
}

func (b *Board) SaveBlueprint(id string, baseVersion int, g bp.Graph) (Blueprint, error) {
	b.definitions.Lock()
	defer b.definitions.Unlock()
	h := Blueprint{ID: id}
	if err := b.db.QueryRow("SELECT project_id,saved_version FROM blueprints WHERE id=?", id).Scan(&h.ProjectID, &h.SavedVersion); err != nil {
		return h, err
	}
	if baseVersion != h.SavedVersion {
		return h, ErrBlueprintConflict
	}
	rev, err := prepareRevision(b.db, h, g)
	if err != nil {
		return h, err
	}
	err = b.updateProject(&h.ProjectID, func(tx *sql.Tx) error {
		// 编译期间可能有执行开始或结束，按提交时的状态决定是否立即切版。
		var err error
		h, err = head(tx, id)
		if err != nil {
			return err
		}
		return saveRevision(tx, &h, rev)
	})
	return b.withModuleProblem(h, err)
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
		if item.Local() {
			continue
		}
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
	var h Blueprint
	err := b.updateProject(&h.ProjectID, func(tx *sql.Tx) error {
		var err error
		h, err = head(tx, bid)
		if err != nil {
			return err
		}
		p, err := b.plan(tx, bid, h.ActiveVersion)
		if err != nil {
			return err
		}
		if reset {
			v, ok := p.Graph.Variable(id)
			if !ok || v.Local() {
				return ErrMissing
			}
			if _, err = tx.Exec("UPDATE variable_values SET value_json=?,updated_at=? WHERE blueprint_id=? AND variable_id=?", encode(v.Initial), now(), bid, id); err != nil {
				return err
			}
			out, err = variable(tx, bid, id)
			return err
		}
		if value == nil {
			return errors.New("请提供新值")
		}
		if v, ok := p.Graph.Variable(id); ok {
			if typ, err := p.Catalog.FieldType(v.Type, path, true); err == nil && p.Catalog.HasArtifact(typ) {
				return errors.New("产物只能通过发布文件节点生成")
			}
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
	if v.Local() {
		return out, errors.New("局部变量只能在所属执行中赋值")
	}
	current, err := variable(tx, bid, id)
	if err != nil || value == nil {
		return current, err
	}
	current.Value, err = assignValue(p, v, current.Value, path, value)
	if err != nil {
		return out, err
	}
	ts := now()
	current.UpdatedAt = stamp(ts)
	_, err = tx.Exec("UPDATE variable_values SET value_json=?,updated_at=? WHERE blueprint_id=? AND variable_id=?", encode(current.Value), ts, bid, id)
	return current, err
}

func assignValue(p *bp.Plan, v bp.Variable, current any, path []string, value any) (any, error) {
	if value == nil {
		return current, nil
	}
	typ, err := p.Catalog.FieldType(v.Type, path, true)
	if err != nil {
		return nil, err
	}
	if d := p.Catalog.Check(typ, value); d != nil {
		return nil, d
	}
	if len(path) == 0 {
		return value, nil
	}
	if current == nil {
		return nil, errors.New("请先给整个变量赋值，再修改属性")
	}
	// 初始值、分支副本和历史步骤可能共用原对象，只复制被更新的字段路径。
	result := maps.Clone(current.(object))
	parent := result
	parentPath, field := path[:len(path)-1], path[len(path)-1]
	for _, key := range parentPath {
		child := maps.Clone(parent[key].(object))
		parent[key] = child
		parent = child
	}
	if field == "provider" {
		parentType, _ := p.Catalog.FieldType(v.Type, parentPath, true)
		if (parentType == "agent" || parentType == "struct:agent") && parent[field] != value {
			// 专用选项和具名启动方案只属于原客户端，原生模式可跨客户端保留。
			delete(parent, "modelOptions")
			if id := bp.Text(parent["launchId"]); id != "" && id != "native" {
				delete(parent, "launchId")
			}
		}
	}
	parent[field] = value
	return result, nil
}

func (r *Run) localValue(v bp.Variable, branch string) any {
	values := r.State.Locals
	if v.Scope == "branch" {
		values = r.State.Branches[branch]
	}
	if value, ok := values[v.ID]; ok {
		return value
	}
	return v.Initial
}

func (r *Run) assignLocal(p *bp.Plan, v bp.Variable, branch string, path []string, value any) (any, error) {
	next, err := assignValue(p, v, r.localValue(v, branch), path, value)
	if err != nil {
		return nil, err
	}
	if v.Scope == "branch" {
		if r.State.Branches == nil {
			r.State.Branches = map[string]object{}
		}
		if r.State.Branches[branch] == nil {
			r.State.Branches[branch] = object{}
		}
		r.State.Branches[branch][v.ID] = next
	} else {
		if r.State.Locals == nil {
			r.State.Locals = object{}
		}
		r.State.Locals[v.ID] = next
	}
	return next, nil
}
