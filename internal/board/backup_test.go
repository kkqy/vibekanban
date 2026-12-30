package board

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
)

func TestProjectBackupRestoresWithLocalReferences(t *testing.T) {
	b, runner := openBoard(t, 2)
	p := sampleProject(t, b)
	commands := []ProjectCommand{{Name: "检查", ID: "verify", Program: "检查程序"}}
	must(b.SaveProject(p.ID, object{"concurrency": 1, "commands": commands}))
	must(b.Agents.SetKey("SECRET", "不能导出的密钥", false))
	first := must(b.ChangeTask(p.ID, 0, object{"title": "已完成", "status": "done"}, false)).Task
	second := must(b.ChangeTask(p.ID, 0, object{"title": "另一项", "status": "done"}, false)).Task
	c := must(b.Catalog(p.ID))
	typ := "struct:" + c.Types[1].ID + "[]"
	must(b.ChangeTask("", first.ID, object{"archived": true, "content": typ}, false))
	must(b.ChangeTask("", second.ID, object{"beforeId": first.ID}, false))
	op := must(b.SaveOperation(p.ID, "", bp.Operation{Name: "查看任务", Target: "project", Params: []bp.Field{
		{ID: "card", Name: "卡片", Type: "task", Rule: object{"default": object{"resolve": "task", "taskId": float64(first.ID)}}},
		{ID: "items", Name: "建议", Type: typ, Rule: object{"optional": true}},
	}}, false))
	g := bp.Graph{Format: 1, Nodes: []bp.Node{
		{ID: "e", Kind: "event.operation.project", Config: object{"operationId": op.ID}},
		{ID: "log", Kind: "debug.log", Config: object{"type": typ}},
		{ID: "cmd", Kind: "project.command", Config: object{"commandId": "verify"}},
		{ID: "read", Kind: "task.history", Inputs: map[string]object{"task": {"default": object{"resolve": "task", "taskId": float64(second.ID)}}}},
	}, Composites: []bp.Composite{{ID: "g", Name: "组合", Members: []string{"log"}, Ports: []bp.Boundary{
		{ID: "p", Name: "输入", Kind: "data", Direction: "in", Type: typ, Targets: []bp.Endpoint{{"log", "value"}}},
	}}}}
	h := must(b.CreateBlueprint(p.ID, "查看任务", true, g))
	g.Nodes[1].Label = op.ID
	must(b.SaveBlueprint(h.ID, h.SavedVersion, g))
	backup := must(b.ExportProject(p.ID))
	raw := encode(backup)
	if strings.Contains(raw, p.Path) || strings.Contains(raw, "不能导出的密钥") || len(backup.Blueprints) != 3 {
		t.Fatal("备份不应包含原目录、密钥和旧版本")
	}
	restored := must(b.RestoreProject(t.Context(), RestoreInput{Backup: backup}))
	if restored.ID == p.ID || restored.Name != p.Name+"-2" || restored.DefaultProfileID != p.DefaultProfileID || restored.Concurrency != 1 || !reflect.DeepEqual(restored.Commands, commands) {
		t.Fatal("项目设置未保留", restored)
	}
	tasks := must(cards(b.db, restored.ID, true))
	if len(tasks) != 2 || tasks[0].Title != second.Title || tasks[1].ArchivedAt == "" || tasks[1].Content != typ || tasks[1].ID == first.ID {
		t.Fatal("排序、归档或正文错误", tasks)
	}
	cloned := must(b.Catalog(restored.ID))
	got := cloned.Operations[1]
	newType := "struct:" + cloned.Types[1].ID + "[]"
	if cloned.Operations[0].BuiltinKey != "inventory" || got.ID == op.ID || got.Params[1].Type != newType || newType == typ || numberID(got.Params[0].Rule["default"].(object)["taskId"]) != tasks[1].ID {
		t.Fatal("操作参数没有重新关联", got)
	}
	heads := must(b.Blueprints(restored.ID))
	if len(heads) != 3 {
		t.Fatal("额外安装了模板", heads)
	}
	for _, h := range heads {
		if h.Enabled || h.SavedVersion != 1 {
			t.Fatal("恢复后不应监听或包含旧版本", h)
		}
	}
	graph := must(b.Revision(heads[2].ID, 1)).Graph
	if graph.Nodes[0].Str("operationId") != got.ID || graph.Nodes[1].Label != op.ID || graph.Nodes[1].Str("type") != newType || graph.Composites[0].Ports[0].Type != newType || numberID(graph.Nodes[3].Inputs["task"]["default"].(object)["taskId"]) != tasks[0].ID {
		t.Fatal("蓝图的引用或原文错误", graph)
	}
	var events int
	if err := b.db.QueryRow("SELECT count(*) FROM trigger_events WHERE project_id=?", restored.ID).Scan(&events); err != nil || events != 0 || len(runner) != 0 {
		t.Fatal("恢复触发了事件", events, err)
	}
	dir := t.TempDir()
	again := must(b.RestoreProject(t.Context(), RestoreInput{Backup: backup, Path: dir}))
	if again.Path != dir || again.ID == restored.ID {
		t.Fatal(again)
	}
}

func TestProjectBackupRejectsMissingReferencesWithoutPartialProject(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	backup := must(b.ExportProject(p.ID))
	if _, err := b.RestoreProject(t.Context(), RestoreInput{Backup: backup, Path: p.Path}); !errors.Is(err, ErrProjectConflict) {
		t.Fatal("覆盖了原目录", err)
	}
	backup.Project.DefaultProfileID = "不存在的代理"
	if _, err := b.RestoreProject(t.Context(), RestoreInput{Backup: backup}); err == nil || !strings.Contains(err.Error(), "代理") {
		t.Fatal("未提示代理缺失", err)
	}
	backup.Project.DefaultProfileID = p.DefaultProfileID
	backup.Blueprints[0].Graph.Nodes = append(backup.Blueprints[0].Graph.Nodes, bp.Node{ID: "missing", Kind: "event.operation.project", Config: object{"operationId": "other"}})
	if _, err := b.RestoreProject(t.Context(), RestoreInput{Backup: backup, Name: "失败恢复"}); err == nil || !strings.Contains(err.Error(), "操作") {
		t.Fatal("允许导入无效操作引用", err)
	}
	if _, err := os.Stat(filepath.Join(b.Settings().ProjectsDir, "失败恢复")); !errors.Is(err, os.ErrNotExist) || len(must(b.Projects())) != 1 {
		t.Fatal("恢复失败后仍有残留目录或项目", err)
	}
}

func TestProjectBackupRemapsExplicitTaskNumbers(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	card := must(b.ChangeTask(p.ID, 0, object{"title": "关联任务", "status": "done"}, false)).Task
	old := float64(card.ID)
	g := bp.Graph{Format: 1, Nodes: []bp.Node{
		{ID: "direct", Kind: "task.get", Inputs: map[string]object{"id": {"default": old}}},
		{ID: "wired", Kind: "task.get"},
		{ID: "number", Kind: "constant", Config: object{"type": "int", "value": old}},
		{ID: "quantity", Kind: "constant", Config: object{"type": "int", "value": old}},
	}, Edges: []bp.Edge{{Kind: "data", From: bp.Endpoint{"number", "value"}, To: bp.Endpoint{"wired", "id"}}},
		Composites: []bp.Composite{{ID: "lookup", Name: "查找", Members: []string{"direct"}, Ports: []bp.Boundary{
			{ID: "input", Name: "任务编号", Direction: "in", Kind: "data", Type: "int", Rule: object{"default": old}, Targets: []bp.Endpoint{{"direct", "id"}}},
		}}}}
	must(b.CreateBlueprint(p.ID, "任务编号", false, g))
	backup := must(b.ExportProject(p.ID))
	restored := must(b.RestoreProject(t.Context(), RestoreInput{Backup: backup}))
	id := float64(must(cards(b.db, restored.ID, true))[0].ID)
	graph := must(b.ExportProject(restored.ID)).Blueprints[len(backup.Blueprints)-1].Graph
	if graph.Nodes[0].Inputs["id"]["default"] != id || graph.Composites[0].Ports[0].Rule["default"] != id || graph.Nodes[2].Config["value"] != id || graph.Nodes[3].Config["value"] != old {
		t.Fatal("任务编号应指向新卡片，同值的普通数字应保留", graph)
	}
	backup.Tasks = []Task{}
	if _, err := b.RestoreProject(t.Context(), RestoreInput{Backup: backup}); err == nil || !strings.Contains(err.Error(), "找不到任务") {
		t.Fatal("未拒绝缺失的任务编号", err)
	}
}

func TestProjectBackupBindsProfilesAcrossBoards(t *testing.T) {
	source, _ := openBoard(t, 1)
	p := sampleProject(t, source)
	primary := must(service.LoadProfile(source.db, p.DefaultProfileID))
	primary.Value["instructions"] = "不能随备份导出的全局指令"
	review := must(source.Agents.SaveProfile("", service.Profile{Name: "审查", Value: primary.Value}))
	worker := must(source.Agents.SaveProfile("", service.Profile{Name: "开发", Value: primary.Value}))
	must(source.Agents.SaveProfile("", service.Profile{Name: "未引用", Value: primary.Value}))
	must(source.SaveOperation(p.ID, "", bp.Operation{Name: "审查任务", Target: "project", Params: []bp.Field{
		{ID: "worker", Name: "助手", Type: "agent", Rule: object{"default": object{"resolve": "profile", "profileId": review.ID}}},
	}}, false))
	must(source.CreateBlueprint(p.ID, "执行", false, bp.Graph{Format: 1, Nodes: []bp.Node{
		{ID: "configured", Kind: "agent.profile", Config: object{"profileId": worker.ID}},
		{ID: "call", Kind: "agent.call", Inputs: map[string]object{"agent": {"default": object{"resolve": "profile", "profileId": review.ID}}}},
	}}))
	backup := must(source.ExportProject(p.ID))
	raw := encode(backup)
	if !reflect.DeepEqual(backup.ProfileNames, map[string]string{primary.ID: primary.Name, review.ID: review.Name, worker.ID: worker.Name}) ||
		strings.Contains(raw, "不能随备份导出的全局指令") {
		t.Fatal("只能导出已引用的全局代理名称", backup.ProfileNames)
	}

	target, _ := openBoard(t, 1)
	newPrimary := must(target.Agents.SaveProfile("", primary))
	newReview := must(target.Agents.SaveProfile("", review))
	newWorker := must(target.Agents.SaveProfile("", worker))
	input := RestoreInput{Backup: backup, ProfileBindings: map[string]string{}}
	for _, pair := range [][2]string{{primary.ID, newPrimary.ID}, {review.ID, newReview.ID}, {worker.ID, newWorker.ID}} {
		if _, err := target.RestoreProject(t.Context(), input); err == nil || !strings.Contains(err.Error(), "代理") {
			t.Fatal("缺少映射时不能自动使用同名代理", err)
		}
		if _, err := os.Stat(filepath.Join(target.Settings().ProjectsDir, p.Name)); !errors.Is(err, os.ErrNotExist) || len(must(target.Projects())) != 0 {
			t.Fatal("恢复失败后仍有残留目录或项目", err)
		}
		input.ProfileBindings[pair[0]] = pair[1]
	}
	restored := must(target.RestoreProject(t.Context(), input))
	cloned := must(target.ExportProject(restored.ID))
	nodes := cloned.Blueprints[len(cloned.Blueprints)-1].Graph.Nodes
	if restored.DefaultProfileID != newPrimary.ID || cloned.Operations[1].Params[0].Rule["default"].(object)["profileId"] != newReview.ID ||
		nodes[0].Str("profileId") != newWorker.ID || nodes[1].Inputs["agent"]["default"].(object)["profileId"] != newReview.ID {
		t.Fatal("项目、操作参数或蓝图的代理引用未替换", cloned.ProfileNames)
	}
	if encode(backup) != raw {
		t.Fatal("恢复时改写了原始备份")
	}
}
