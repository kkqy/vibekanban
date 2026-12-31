package board

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules"
	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

func TestModuleAvailabilityAndRunningVersion(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("当前环境没有 Git")
	}
	b, _ := openBoard(t, 1)
	p := must(b.CreateProject(t.Context(), object{"mode": "blank", "name": "仓库", "initGit": true}))
	op, h := operationGraph(t, b, p.ID, "查看仓库", `{"format":1,"nodes":[
		{"id":"event","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
		{"id":"ask","kind":"ui.confirm"},
		{"id":"status","kind":"git.status"},
		{"id":"done","kind":"call.return","config":{"operationId":"OPERATION"}}],
		"edges":[
		{"kind":"exec","from":["event","next"],"to":["ask","in"]},
		{"kind":"exec","from":["ask","confirm"],"to":["status","in"]},
		{"kind":"exec","from":["status","next"],"to":["done","in"]}]}`)
	graph := must(b.Revision(h.ID, 1)).Graph
	other := must(b.CreateBlueprint(p.ID, "独立监听", true, bp.Graph{Format: 1, Nodes: graph.Nodes[:1]}))
	must(b.SaveOperationAccess(op.ID, AccessSettings{Key: "repo", Enabled: true, BlueprintID: h.ID, EntryID: "event"}))
	receipt := must(b.StartCall(nil, op.ID, "", CallInput{}))
	run := must(b.OperationCall(receipt.CallID)).RunID
	waitRun(t, b, run, "waiting")

	view := must(b.SaveModule("git", false, nil))
	if len(view.Blueprints) != 1 || view.Blueprints[0].ID != h.ID || view.Blueprints[0].ProjectName != p.Name {
		t.Fatal("停用范围错误", view.Blueprints)
	}
	if _, err := b.StartCall(nil, op.ID, "", CallInput{}); !errors.Is(err, ErrOperationUnavailable) {
		t.Fatal("不应允许从停用的模块入口发起外部调用", err)
	}
	ids := must(b.Trigger(op.ID, TriggerInput{})).RunIDs
	if len(ids) != 1 || waitRun(t, b, ids[0], "completed").BlueprintID != other.ID {
		t.Fatal("应只触发未使用停用模块的监听者", ids)
	}
	rev := must(b.Revision(h.ID, 0))
	issues := must(b.Validate(p.ID, rev.Graph))
	if !reflect.DeepEqual(rev.Graph, graph) || !rev.Blueprint.Enabled || rev.Blueprint.Problem == "" ||
		len(issues) != 1 || issues[0].Code != "module_unavailable" || issues[0].NodeID != "status" {
		t.Fatal("应保留原图及启用状态，并定位不可用的节点", rev.Blueprint, issues)
	}
	// 保存未使用模块的新图后，等待中的旧版本仍决定入口是否可用。
	next := must(b.SaveBlueprint(h.ID, 1, bp.Graph{Format: 1, Nodes: graph.Nodes[:1]}))
	if next.ActiveVersion != 1 || next.Problem == "" {
		t.Fatal("待生效版本提前改变了模块状态", next)
	}
	q := must(b.Requests(p.ID, 0, run, true))[0]
	must(b.Answer(bp.Text(q["id"]), Answer{Action: "submit", Indices: []int{0}}))
	waitRun(t, b, run, "completed")
	steps := must(b.RunDetail(run))["steps"].([]Step)
	if len(steps) != 4 || steps[2].Phase != "succeeded" || steps[2].NodeID != "status" {
		t.Fatal("停用不应影响等待中的执行和历史回放", steps)
	}
	list := must(b.Blueprints(p.ID))
	i := slices.IndexFunc(list, func(v Blueprint) bool { return v.ID == h.ID })
	if list[i].ActiveVersion != 2 || list[i].Problem != "" {
		t.Fatal("切换至不使用模块的版本后应恢复可用", list[i])
	}
}

func TestModuleSettingsIsolationAndPersistence(t *testing.T) {
	dir := testDataDir(t, 1)
	b := must(Open(t.Context(), dir, make(controlledRunner, 1)))
	other, _ := openBoard(t, 1)
	missing := filepath.Join(dir, "未安装")
	must(b.SaveModule("git", false, map[string]string{"program": missing}))
	if b.ModuleProblems()["git"] == other.ModuleProblems()["git"] {
		t.Fatal("模块停用状态不应影响其他看板")
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b = must(Open(t.Context(), dir, make(controlledRunner, 1)))
	defer b.Close()
	if !strings.Contains(b.ModuleProblems()["git"], "停用") {
		t.Fatal("重启后丢失了停用状态")
	}
	view := must(b.SaveModule("git", true, nil))
	if view.Settings["program"] != missing || !strings.Contains(view.Problem, missing) {
		t.Fatal("重新启用后应保留设置并显示依赖问题", view)
	}
	p := sampleProject(t, b)
	op, h := operationGraph(t, b, p.ID, "仓库状态", `{"format":1,"nodes":[
		{"id":"event","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
		{"id":"status","kind":"git.status"}],
		"edges":[{"kind":"exec","from":["event","next"],"to":["status","in"]}]}`)
	if h.Problem != view.Problem || len(must(b.Trigger(op.ID, TriggerInput{})).RunIDs) != 0 {
		t.Fatal("缺少依赖时不应分发", h)
	}
}

func TestModuleFailureAndRetry(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("当前环境没有 Git")
	}
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "失败出口", `{"format":1,"nodes":[
		{"id":"event","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
		{"id":"diff","kind":"git.diff.versions"},
		{"id":"log","kind":"git.log","inputs":{"count":{"default":-1}}}],
		"edges":[
		{"kind":"exec","from":["event","next"],"to":["diff","in"]},
		{"kind":"exec","from":["diff","fail"],"to":["log","in"]}]}`)
	run := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	waitRun(t, b, run, "failed")
	steps := must(b.RunDetail(run))["steps"].([]Step)
	if len(steps) != 3 || steps[1].Error == nil || steps[1].Error.PortID != "from" ||
		steps[2].Error == nil || steps[2].Error.Code != "module_failed" {
		t.Fatal("缺少输入和动作错误都应推进失败出口", steps)
	}
	must(b.SaveModule("git", false, nil))
	for _, mode := range []string{"restart", "resume"} {
		if _, err := b.Retry(run, mode); err == nil || !strings.Contains(err.Error(), "停用") {
			t.Fatal("停用后不能发起新的重试", err)
		}
	}
	must(b.SaveModule("git", true, nil))
	waitRun(t, b, must(b.Retry(run, "resume")).ID, "failed")
}

func TestModuleOutputAndDeadline(t *testing.T) {
	b, _ := openBoard(t, 1)
	w := &work{ctx: t.Context(), node: bp.Node{ID: "query"}, plan: &bp.Plan{}}
	m := nm.Module{ID: "test"}
	node := nm.Node{
		Outputs: []nm.Field{{ID: "files", Name: "文件", Type: "text[]"}},
		Execute: func(context.Context, nm.Execution) (nm.Values, error) {
			return nm.Values{"files": []int{1}}, nil
		},
	}
	if out, d := b.executeModule(w, &m, &node); out != nil || d == nil || d.NodeID != "query" || d.PortID != "files" {
		t.Fatal("类型错误的输出不能交给下游", out, d)
	}
	settings := b.Settings()
	settings.Timeout = "1ns"
	must(b.SaveSettings(settings))
	node.Execute = func(ctx context.Context, _ nm.Execution) (nm.Values, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("模块动作没有收到时限")
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if _, d := b.executeModule(w, &m, &node); d == nil || !strings.Contains(d.Message, "超过时限") {
		t.Fatal("未按看板时限取消模块动作", d)
	}
}

func TestModuleServiceBindings(t *testing.T) {
	b, _ := openBoard(t, 1)
	for _, m := range modules.All() {
		service := b.services[m.ID]
		for _, n := range m.Nodes {
			switch n.Runtime {
			case "", "event", "operation":
				continue
			case "read":
				if service.Read != nil {
					continue
				}
			case "write":
				if service.Write != nil {
					continue
				}
			case "workspace", "handoff":
				if hostActions[n.Runtime] != nil {
					continue
				}
			case "call", "tool", "invoke":
				if service.Invoke != nil {
					continue
				}
			}
			t.Errorf("节点 %s 缺少 %s 执行入口", n.Kind, n.Runtime)
		}
	}
}
