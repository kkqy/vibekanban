package board

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/kkqy/vibekanban/internal/modules"
	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

type moduleConfig struct {
	Enabled  bool              `json:"enabled"`
	Settings map[string]string `json:"settings"`
}

type moduleSettings map[string]moduleConfig

type ModuleView struct {
	Pages       []nm.Page         `json:"pages"`
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Version     string            `json:"version"`
	Icon        string            `json:"icon"`
	Enabled     bool              `json:"enabled"`
	Problem     string            `json:"problem"`
	Settings    map[string]string `json:"settings"`
	Fields      []nm.Option       `json:"fields"`
	Nodes       []nm.Node         `json:"nodes"`
	Types       []nm.TypeDef      `json:"types"`
	Blueprints  []ModuleBlueprint `json:"blueprints"`
}

type ModuleBlueprint struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName"`
}

func loadModuleSettings(dir string) (moduleSettings, error) {
	var saved moduleSettings
	raw, err := os.ReadFile(filepath.Join(dir, "modules.json"))
	if err == nil {
		if err := json.Unmarshal(raw, &saved); err != nil {
			return nil, fmt.Errorf("读取 modules.json 失败 %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	settings := moduleSettings{}
	for _, m := range modules.All() {
		cfg, ok := saved[m.ID]
		if !ok {
			cfg.Enabled = true
		}
		values := map[string]string{}
		for _, f := range m.Settings {
			values[f.Key] = f.Default
		}
		maps.Copy(values, cfg.Settings)
		cfg.Settings = values
		settings[m.ID] = cfg
	}
	return settings, nil
}

func (settings moduleSettings) problems() map[string]string {
	problems := map[string]string{}
	for _, m := range modules.All() {
		cfg := settings[m.ID]
		if !cfg.Enabled {
			problems[m.ID] = "「" + m.Name + "」模块已停用"
		} else if m.Check != nil {
			if err := m.Check(cfg.Settings); err != nil {
				problems[m.ID] = "「" + m.Name + "」模块不可用，" + err.Error()
			}
		}
	}
	return problems
}

var ErrModuleDisabled = errors.New("模块已停用")

func (b *Board) RegisterModuleRoutes(route, legacy modhost.Route) {
	for id, m := range b.services {
		if m.Register == nil {
			continue
		}
		check := func() error { return b.requireModule(id) }
		m.Register(route.ForModule(check), legacy.ForModule(check))
	}
}

func (b *Board) requireModule(id string) error {
	if b.ModuleEnabled(id) {
		return nil
	}
	return fmt.Errorf("%w，请前往「系统设置 → 模块管理」重新启用", ErrModuleDisabled)
}

func (b *Board) ModuleEnabled(id string) bool {
	return (*b.modules.Load())[id].Enabled
}

type ModulePage struct {
	nm.Page
	ModuleID string `json:"moduleId"`
}

func (b *Board) ModulePages() []ModulePage {
	pages := []ModulePage{}
	for _, m := range modules.All() {
		if !b.ModuleEnabled(m.ID) {
			continue
		}
		for _, page := range m.Pages {
			pages = append(pages, ModulePage{Page: page, ModuleID: m.ID})
		}
	}
	return pages
}

func (b *Board) ModuleProblems() map[string]string {
	return b.modules.Load().problems()
}

// 同一批监听者共享一次依赖检查，没有使用模块的蓝图不触发检查。
func (b *Board) unavailableModule() func(string) bool {
	problems := sync.OnceValue(b.ModuleProblems)
	return func(id string) bool { return problems()[id] != "" }
}

func (b *Board) Modules() ([]ModuleView, error) {
	settings := *b.modules.Load()
	problems := settings.problems()
	views := []ModuleView{}
	index := map[string]int{}
	for _, m := range modules.All() {
		cfg := settings[m.ID]
		view := ModuleView{
			ID: m.ID, Name: m.Name, Description: m.Description, Version: m.Version, Icon: m.Icon,
			Pages: append([]nm.Page{}, m.Pages...), Enabled: cfg.Enabled, Problem: problems[m.ID], Settings: maps.Clone(cfg.Settings),
			Fields: append([]nm.Option{}, m.Settings...), Types: make([]nm.TypeDef, len(m.Types)),
			Nodes: m.Nodes, Blueprints: []ModuleBlueprint{},
		}
		for j, d := range m.Types {
			view.Types[j] = d.Visible()
		}
		index[m.ID] = len(views)
		views = append(views, view)
	}
	// 待生效版本与当前监听版本都计入使用范围，同一张图只展示一次。
	rows, err := b.db.Query(`SELECT b.id,b.name,p.id,p.name,n.value->>'kind'
		FROM blueprints b JOIN projects p ON p.id=b.project_id
		JOIN blueprint_versions v ON v.blueprint_id=b.id AND v.version IN (b.active_version,b.saved_version)
		JOIN json_each(v.graph_json,'$.nodes') n ORDER BY b.rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h ModuleBlueprint
		var kind string
		if err := rows.Scan(&h.ID, &h.Name, &h.ProjectID, &h.ProjectName, &kind); err != nil {
			return nil, err
		}
		if m, _ := modules.Lookup(kind); m != nil {
			v := &views[index[m.ID]]
			if n := len(v.Blueprints); n == 0 || v.Blueprints[n-1].ID != h.ID {
				v.Blueprints = append(v.Blueprints, h)
			}
		}
	}
	return views, rows.Err()
}

func (b *Board) SaveModule(id string, enabled bool, settings map[string]string) (ModuleView, error) {
	all := modules.All()
	i := slices.IndexFunc(all, func(m nm.Module) bool { return m.ID == id })
	if i < 0 {
		return ModuleView{}, ErrMissing
	}
	for key, value := range settings {
		j := slices.IndexFunc(all[i].Settings, func(f nm.Option) bool { return f.Key == key })
		if j < 0 {
			return ModuleView{}, fmt.Errorf("未找到模块设置 %s", key)
		}
		if err := all[i].Settings[j].Validate(value); err != nil {
			return ModuleView{}, err
		}
	}
	b.mu.Lock()
	next := maps.Clone(*b.modules.Load())
	values := maps.Clone(next[id].Settings)
	maps.Copy(values, settings)
	next[id] = moduleConfig{Enabled: enabled, Settings: values}
	if err := b.saveJSON("modules.json", next); err != nil {
		b.mu.Unlock()
		return ModuleView{}, err
	}
	b.modules.Store(&next)
	b.notifyViews(viewChange{global: true})
	b.mu.Unlock()
	views, err := b.Modules()
	if err != nil {
		return ModuleView{}, err
	}
	return views[i], nil
}

// 只读生效版本的节点种类，列出蓝图时无需加载或编译整张图。
func (b *Board) checkModules(list []Blueprint) error {
	problems := b.ModuleProblems()
	if len(problems) == 0 || len(list) == 0 {
		return nil
	}
	rows, err := b.db.Query(`SELECT h.key,n.value->>'kind' FROM json_each(?) h
		JOIN blueprint_versions v ON v.blueprint_id=h.value->>'id' AND v.version=h.value->>'activeVersion'
		JOIN json_each(v.graph_json,'$.nodes') n`, encode(list))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var i int
		var kind string
		if err := rows.Scan(&i, &kind); err != nil {
			return err
		}
		if m, _ := modules.Lookup(kind); m != nil && list[i].Problem == "" {
			list[i].Problem = problems[m.ID]
		}
	}
	return rows.Err()
}

func moduleIssues(g bp.Graph, problems map[string]string) []bp.Diagnostic {
	if len(problems) == 0 {
		return nil
	}
	var issues []bp.Diagnostic
	for _, n := range g.Nodes {
		if m, _ := modules.Lookup(n.Kind); m != nil && problems[m.ID] != "" {
			issues = append(issues, bp.Diagnostic{Code: "module_unavailable", NodeID: n.ID, Message: problems[m.ID]})
		}
	}
	return issues
}

func (b *Board) executeModule(w *work, m *nm.Module, node *nm.Node) (object, *bp.Diagnostic) {
	for _, f := range node.Inputs {
		// 非空输入已经由 ResolveInputs 按引脚类型检查。
		if f.Required && w.inputs.Values[f.ID] == nil {
			return nil, &bp.Diagnostic{Code: "missing_input", NodeID: w.node.ID, PortID: f.ID, Message: "请提供「" + f.Name + "」"}
		}
	}
	// 模块动作只做可重复的查询，沿用取参阶段的重启恢复规则。
	timeout := b.settings.Load().limit
	ctx, cancel := context.WithTimeout(w.ctx, timeout)
	defer cancel()
	out, err := node.Execute(ctx, nm.Execution{
		ProjectDir: w.project.Path, RunID: w.run.ID, StepID: w.step.ID, Kind: node.Kind,
		Inputs: w.inputs.Values, Config: node.ConfigValues(w.node.Config),
		Settings: maps.Clone((*b.modules.Load())[m.ID].Settings),
	})
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("执行超过时限 %s", timeout)
	}
	if err != nil {
		return nil, &bp.Diagnostic{Code: "module_failed", NodeID: w.node.ID, Message: err.Error()}
	}
	for _, f := range node.Outputs {
		if d := w.plan.Catalog.Check(f.Type, out[f.ID], f.Name); d != nil {
			d.NodeID, d.PortID = w.node.ID, f.ID
			return nil, d
		}
	}
	return out, nil
}
