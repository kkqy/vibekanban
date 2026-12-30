// Package blueprint 负责蓝图的类型、节点目录、编译和按需取值。
package blueprint

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
)

type Values = map[string]any

type Graph struct {
	Format     int         `json:"format"`
	Variables  []Variable  `json:"variables"`
	Nodes      []Node      `json:"nodes"`
	Edges      []Edge      `json:"edges"`
	Groups     []Group     `json:"groups"`
	Composites []Composite `json:"composites"`
}

type Group struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Members []string `json:"members"`
}

type Composite struct {
	Group
	Ports []Boundary `json:"ports"`
}

type Boundary struct {
	Port
	Targets []Endpoint `json:"targets"`
	Hidden  bool       `json:"hidden"`
}

type Variable struct {
	Scope   string `json:"scope,omitempty"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Initial any    `json:"initial"`
}

// 展开字段仍从原始输出取值，独立的引脚 ID 用于改名、连线和组合。
type Projection struct {
	ID   string   `json:"id"`
	Port string   `json:"port"`
	Path []string `json:"path"`
}

func (v Variable) Local() bool { return v.Scope == "run" || v.Scope == "branch" }

type Node struct {
	Expand []Projection      `json:"expand,omitempty"`
	ID     string            `json:"id"`
	Kind   string            `json:"kind"`
	At     [2]float64        `json:"at"`
	Label  string            `json:"label,omitempty"`
	Config Values            `json:"config,omitempty"`
	Inputs map[string]Values `json:"inputs,omitempty"`
}

type Endpoint [2]string

type Edge struct {
	Kind string   `json:"kind"`
	From Endpoint `json:"from"`
	To   Endpoint `json:"to"`
}

type Catalog struct {
	Types      []TypeDef   `json:"types"`
	Operations []Operation `json:"operations"`
}

type Field struct {
	ID          string `json:"id"`
	Key         string `json:"key,omitempty"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitzero"`
	Rule        Values `json:"rule,omitempty"`
}

// ExternalKey 用于调用方的输入和结果，蓝图内的连线仍使用字段 ID。
func (f Field) ExternalKey() string { return cmp.Or(f.Key, f.ID) }

type TypeDef struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Base    string   `json:"base,omitempty"`
	Fields  []Field  `json:"fields,omitempty"`
	Members []Member `json:"members,omitempty"`
}

type Member struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Value any    `json:"value"`
}

type Operation struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Target        string  `json:"target"`
	Pinned        bool    `json:"pinned"`
	BuiltinKey    string  `json:"builtinKey,omitempty"`
	OpenKey       string  `json:"openKey,omitempty"`
	Params        []Field `json:"params"`
	Outputs       []Field `json:"outputs"`
	ListenerCount int     `json:"listenerCount"`
}

type Diagnostic struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	NodeID   string `json:"nodeId,omitempty"`
	PortID   string `json:"portId,omitempty"`
	Path     []any  `json:"path,omitempty"`
	Expected string `json:"expected,omitempty"`
}

func (d Diagnostic) Error() string { return d.Message }

func Text(v any) string { s, _ := v.(string); return s }

func (n Node) Str(key string) string { return Text(n.Config[key]) }

func (n Node) IsAgentCall() bool { return n.Kind == "agent.call" || n.Kind == "session.continue" }

// ChoiceLimits 让蓝图检查和请求表单沿用相同的数量规则。多选默认至少一项，显式填写 0 时可不选。
func (n Node) ChoiceLimits() (int, int) {
	if n.Kind == "ui.choose.single" {
		return 1, 1
	}
	lo, hi := 1, math.MaxInt
	if value, ok := n.Config["min"]; ok {
		lo = Decode[int](value)
	}
	if value, ok := n.Config["max"]; ok {
		hi = Decode[int](value)
	}
	return lo, hi
}

// 图配置和运行值使用同一种 JSON 表示，只在需要具名字段时解码。
func Decode[T any](v any) T {
	var out T
	if v == nil {
		return out
	}
	b, err := json.Marshal(v)
	if err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func (n Node) Fields(key string) []Field { return Decode[[]Field](n.Config[key]) }
func (n Node) Path() []string            { return Decode[[]string](n.Config["path"]) }

func (c Catalog) Operation(id string) (Operation, bool) {
	for _, op := range c.Operations {
		if op.ID == id {
			return op, true
		}
	}
	return Operation{}, false
}

func (g Graph) Variable(id string) (Variable, bool) {
	for _, v := range g.Variables {
		if v.ID == id {
			return v, true
		}
	}
	return Variable{}, false
}

var builtins = []TypeDef{
	{ID: "taskRun", Name: "任务执行", Kind: "struct", Fields: []Field{
		{ID: "id", Name: "执行标识", Type: "text"},
		{ID: "blueprintId", Name: "蓝图标识", Type: "text"},
		{ID: "version", Name: "版本", Type: "int"},
		{ID: "status", Name: "执行状态", Type: "text"},
		{ID: "eventId", Name: "事件标识", Type: "text"},
		{ID: "createdAt", Name: "创建时间", Type: "text"},
		{ID: "finishedAt", Name: "结束时间", Type: "text"},
	}},
	{ID: "taskResult", Name: "任务成果", Kind: "struct", Fields: []Field{
		{ID: "runId", Name: "执行标识", Type: "text"},
		{ID: "stepId", Name: "步骤编号", Type: "int"},
		{ID: "nodeId", Name: "节点标识", Type: "text"},
		{ID: "text", Name: "内容", Type: "text"},
		{ID: "files", Name: "文件", Type: "text[]"},
		{ID: "outputs", Name: "完整输出", Type: "text"},
		{ID: "finishedAt", Name: "产出时间", Type: "text"},
	}},
	{ID: "boardStats", Name: "任务统计", Kind: "struct", Fields: []Field{
		{ID: "todo", Name: "未完成", Type: "int"},
		{ID: "doing", Name: "进行中", Type: "int"},
		{ID: "done", Name: "已完成", Type: "int"},
		{ID: "total", Name: "合计", Type: "int"},
	}},
	{ID: "projectInfo", Name: "项目信息", Kind: "struct", Fields: []Field{
		{ID: "name", Name: "项目名称", Type: "text"},
		{ID: "path", Name: "项目路径", Type: "text"},
		{ID: "description", Name: "项目说明", Type: "text"},
	}},
	{ID: "callInfo", Name: "调用信息", Kind: "struct", Fields: []Field{
		{ID: "callId", Name: "调用标识", Type: "text"},
		{ID: "source", Name: "调用来源", Type: "text"},
		{ID: "appId", Name: "应用标识", Type: "text"},
		{ID: "appName", Name: "应用名称", Type: "text"},
		{ID: "externalId", Name: "外部标识", Type: "text"},
	}},
	{ID: "artifact", Name: "产物", Kind: "struct", Fields: []Field{
		{ID: "id", Name: "产物标识", Type: "text"},
		{ID: "projectId", Name: "项目标识", Type: "text"},
		{ID: "runId", Name: "执行标识", Type: "text"},
		{ID: "name", Name: "文件名", Type: "text"},
		{ID: "size", Name: "字节数", Type: "int"},
		{ID: "sha256", Name: "SHA-256", Type: "text"},
		{ID: "taskIds", Name: "关联任务编号", Type: "int[]"},
		{ID: "createdAt", Name: "发布时间", Type: "text"},
	}},
	{ID: "runInfo", Name: "执行信息", Kind: "struct", Fields: []Field{
		{ID: "id", Name: "执行标识", Type: "text"},
		{ID: "branchId", Name: "分支标识", Type: "text"},
		{ID: "blueprintId", Name: "蓝图标识", Type: "text"},
		{ID: "version", Name: "版本", Type: "int"},
		{ID: "projectId", Name: "项目标识", Type: "text"},
		{ID: "eventId", Name: "事件标识", Type: "text"},
		{ID: "event", Name: "事件类型", Type: "text"},
		{ID: "source", Name: "来源", Type: "enum:source"},
		{ID: "triggeredAt", Name: "触发时间", Type: "text"},
		{ID: "createdAt", Name: "创建时间", Type: "text"},
	}},
	{ID: "provider", Name: "代理类型", Kind: "enum", Base: "text", Members: []Member{
		{"codex", "Codex", "codex"}, {"claude", "Claude Code", "claude"}, {"gemini", "Gemini CLI", "gemini"}, {"opencode", "OpenCode", "opencode"}, {"api", "内置代理", "api"},
	}},
	{ID: "status", Name: "任务状态", Kind: "enum", Base: "text", Members: []Member{
		{"todo", "未完成", "todo"}, {"doing", "进行中", "doing"}, {"done", "已完成", "done"},
	}},
	{ID: "source", Name: "事件来源", Kind: "enum", Base: "text", Members: []Member{
		{"user", "用户", "user"}, {"blueprint", "蓝图", "blueprint"},
	}},
	{ID: "agent", Name: "代理", Kind: "struct", Fields: []Field{
		{ID: "provider", Name: "代理类型", Type: "enum:provider"}, {ID: "model", Name: "模型", Type: "text"},
		{ID: "instructions", Name: "常用指令", Type: "text"}, {ID: "mcpIds", Name: "MCP 服务", Type: "text[]"}, {ID: "skillIds", Name: "技能", Type: "text[]"},
	}},
	{ID: "document", Name: "文档", Kind: "struct", Fields: []Field{
		{ID: "id", Name: "文档标识", Type: "text"}, {ID: "projectId", Name: "项目标识", Type: "text"},
		{ID: "title", Name: "标题", Type: "text"}, {ID: "folderId", Name: "目录标识", Type: "text"},
		{ID: "version", Name: "版本", Type: "int"}, {ID: "position", Name: "位置", Type: "int"},
		{ID: "favorite", Name: "已收藏", Type: "bool"}, {ID: "createdAt", Name: "创建时间", Type: "text"},
		{ID: "updatedAt", Name: "更新时间", Type: "text"}, {ID: "deletedAt", Name: "删除时间", Type: "text"},
	}},
	{ID: "task", Name: "任务", Kind: "struct", Fields: []Field{
		{ID: "id", Name: "编号", Type: "int"}, {ID: "projectId", Name: "项目编号", Type: "text"},
		{ID: "title", Name: "标题", Type: "text"}, {ID: "content", Name: "内容", Type: "text"}, {ID: "status", Name: "状态", Type: "enum:status"},
		{ID: "position", Name: "位置", Type: "int"}, {ID: "createdAt", Name: "创建时间", Type: "text"}, {ID: "updatedAt", Name: "更新时间", Type: "text"},
		{ID: "completedAt", Name: "完成时间", Type: "text"}, {ID: "archivedAt", Name: "归档时间", Type: "text"},
	}},
}

func Builtins() []TypeDef { return builtins }

func (c Catalog) Type(typ string) (TypeDef, bool) {
	for _, defs := range [][]TypeDef{builtins, c.Types} {
		for _, d := range defs {
			if (d.ID == "document" || d.ID == "artifact") && typ != d.ID {
				continue
			}
			if d.Kind+":"+d.ID == typ || (typ == "task" || typ == "agent" || typ == "document" || typ == "artifact") && d.ID == typ {
				return d, true
			}
		}
	}
	return TypeDef{}, false
}

func (c Catalog) Known(typ string) bool {
	for strings.HasSuffix(typ, "[]") {
		typ = strings.TrimSuffix(typ, "[]")
	}
	switch typ {
	case "text", "int", "decimal", "bool", "session":
		return true
	}
	_, ok := c.Type(typ)
	return ok
}

func (c Catalog) HasSession(typ string) bool {
	return c.contains(typ, "session")
}

func (c Catalog) HasArtifact(typ string) bool {
	return c.contains(typ, "artifact")
}

// 数组和自定义结构体可以传递运行时引用，但不能用字面量创建引用。
func (c Catalog) runtimeReference(typ string) string {
	if c.HasSession(typ) {
		return "会话"
	}
	if c.HasArtifact(typ) {
		return "产物"
	}
	return ""
}

func (c Catalog) HasDocument(typ string) bool {
	return c.contains(typ, "document")
}

func (c Catalog) contains(typ, target string) bool {
	for strings.HasSuffix(typ, "[]") {
		typ = strings.TrimSuffix(typ, "[]")
	}
	if typ == target {
		return true
	}
	if !strings.HasPrefix(typ, "struct:") {
		return false
	}
	def, _ := c.Type(typ)
	return slices.ContainsFunc(def.Fields, func(f Field) bool { return c.contains(f.Type, target) })
}

func (c Catalog) field(typ, key string, write bool) (Field, error) {
	if typ == "session" {
		return Field{}, fmt.Errorf("会话引用没有可编辑字段，请使用「获取会话代理」读取代理")
	}
	if write && typ == "document" {
		return Field{}, fmt.Errorf("文档属性只读，请使用文档节点修改")
	}
	if write && typ == "artifact" {
		return Field{}, fmt.Errorf("产物属性只读")
	}
	if write && typ == "task" && !slices.Contains([]string{"title", "content", "status"}, key) {
		return Field{}, fmt.Errorf("任务字段 %s 只读", key)
	}
	def, _ := c.Type(typ)
	idx := slices.IndexFunc(def.Fields, func(f Field) bool { return f.ID == key })
	if idx < 0 {
		return Field{}, fmt.Errorf("%s 中没有属性 %s", typ, key)
	}
	return def.Fields[idx], nil
}

func (c Catalog) FieldType(typ string, path []string, write bool) (string, error) {
	for _, key := range path {
		field, err := c.field(typ, key, write)
		if err != nil {
			return "", err
		}
		typ = field.Type
	}
	return typ, nil
}

// Check 逐层检查值，保留出错数组下标和字段标识。
func (c Catalog) Check(typ string, v any, path ...any) *Diagnostic {
	ok := false
	switch typ {
	case "session":
		ref, _ := v.(Values)
		ok = len(ref) == 1 && Text(ref["id"]) != ""
	case "text":
		_, ok = v.(string)
	case "bool":
		_, ok = v.(bool)
	case "decimal":
		_, ok = v.(float64)
	case "int":
		n, num := v.(float64)
		ok = num && math.Trunc(n) == n && math.Abs(n) <= 9007199254740991
	default:
		if element, array := strings.CutSuffix(typ, "[]"); array {
			var items []any
			items, ok = v.([]any)
			for i, item := range items {
				if err := c.Check(element, item, append(path, i)...); err != nil {
					return err
				}
			}
		} else if d, found := c.Type(typ); found {
			if d.Kind == "enum" {
				ok = slices.ContainsFunc(d.Members, func(m Member) bool { return reflect.DeepEqual(m.Value, v) })
			} else {
				var obj Values
				obj, ok = v.(Values)
				if ok && typ == "artifact" {
					ok = len(obj) == len(d.Fields) && Text(obj["id"]) != "" && Text(obj["projectId"]) != "" && Text(obj["runId"]) != ""
				}
				if ok && typ == "document" {
					// 引用只携带元数据，正文由「读取文档」单独输出。
					_, deleted := obj["deletedAt"]
					size := len(d.Fields)
					if !deleted {
						size--
					}
					ok = len(obj) == size && Text(obj["id"]) != "" && Text(obj["projectId"]) != ""
				}
				if ok {
					for _, f := range d.Fields {
						value, present := obj[f.ID]
						if !present && (typ == "task" && (f.ID == "completedAt" || f.ID == "archivedAt") || typ == "document" && f.ID == "deletedAt") {
							continue
						}
						if err := c.Check(f.Type, value, append(path, f.ID)...); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	if ok {
		return nil
	}
	var where []string
	for _, s := range path {
		if idx, number := s.(int); number {
			where = append(where, fmt.Sprintf("第 %d 项", idx+1))
		} else {
			where = append(where, fmt.Sprint(s))
		}
	}
	label := "值"
	if len(where) > 0 {
		label = strings.Join(where, ".")
	}
	why := "类型不符"
	if v == nil {
		why = "未提供"
	}
	return &Diagnostic{Code: "type_mismatch", Path: path, Expected: typ, Message: fmt.Sprintf("%s %s，期望 %s", label, why, typ)}
}

func (c Catalog) CheckRule(typ string, rule Values) error {
	v, has := rule["default"]
	if len(rule) != 1 || (!has && rule["optional"] != true) {
		return fmt.Errorf("请选择「设置默认值」或「不设置默认值」")
	}
	if !has {
		return nil
	}
	if ref := c.runtimeReference(typ); ref != "" {
		return fmt.Errorf("%s只能在运行时提供，不能设置默认值", ref)
	}
	if obj, ok := v.(Values); ok {
		if typ == "agent" && (obj["resolve"] == "projectAgent" || obj["resolve"] == "profile" && Text(obj["profileId"]) != "") {
			return nil
		}
		if typ == "task" && obj["resolve"] == "task" && c.Check("int", obj["taskId"]) == nil {
			return nil
		}
	}
	if d := c.Check(typ, v); d != nil {
		return d
	}
	return nil
}

func (c Catalog) CheckFields(fields []Field, params bool) error {
	ids := map[string]bool{}
	for _, f := range fields {
		if f.ID == "" || strings.TrimSpace(f.Name) == "" || ids[f.ID] || !c.Known(f.Type) {
			return fmt.Errorf("请核对字段名称、标识和类型 %s", f.Name)
		}
		ids[f.ID] = true
		if params {
			if err := c.CheckRule(f.Type, f.Rule); err != nil {
				return fmt.Errorf("%s %w", f.Name, err)
			}
		}
	}
	return nil
}
