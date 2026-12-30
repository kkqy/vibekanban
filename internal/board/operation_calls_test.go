package board

import (
	"encoding/json/v2"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/kkqy/vibekanban/docs/design"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestOperationExampleSurvivesHistoryCleanup(t *testing.T) {
	dir := testDataDir(t, 1)
	b := must(Open(t.Context(), dir, make(controlledRunner, 1)))
	var backup ProjectBackup
	if err := json.Unmarshal(must(design.Examples.ReadFile("examples/text-to-file.json")), &backup); err != nil {
		t.Fatal(err)
	}
	p := must(b.RestoreProject(t.Context(), RestoreInput{Backup: backup}))
	h := must(b.Blueprints(p.ID))[0]
	op := must(b.Catalog(p.ID)).Operations[0]
	app := must(b.SaveExternalApp("", "导出服务", true, false))
	must(b.UpdateBlueprint(h.ID, nil, new(true)))
	must(b.SaveOperationAccess(op.ID, AccessSettings{Enabled: true, Key: "export", AppIDs: []string{app.ID}, BlueprintID: h.ID, EntryID: "start"}))
	input := CallInput{ExternalID: "job", Args: object{"text": "重启后保留"}}
	id := must(b.StartCall(&app, "export", "once", input)).CallID
	waitRun(t, b, must(b.OperationCall(id)).RunID, "completed")
	must(b.writer.Exec(`UPDATE trigger_events SET created_at=1; UPDATE runs SET finished_at=1; UPDATE steps SET finished_at=1;`))
	if must(b.CleanHistory(1)).Removed.Runs != 1 {
		t.Fatal("示例应只产生一次执行")
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}

	b = must(Open(t.Context(), dir, make(controlledRunner, 1)))
	defer b.Close()
	authenticated := must(b.AuthenticateApp(app.Token))
	receipt := must(b.StartCall(&authenticated, "export", "once", input))
	c := must(b.AppCall(app.ID, id))
	if receipt.CallID != id || receipt.Status != "succeeded" || len(c.Files) != 1 || c.Result["file"] != c.Files[0].ID ||
		!must(b.OperationCall(id)).HistoryCleared || len(must(b.ProjectArtifacts(p.ID))) != 1 {
		t.Fatal("清理后重试应返回原调用及同一份文件", receipt, c)
	}
	copy := must(b.RestoreProject(t.Context(), RestoreInput{Backup: must(b.ExportProject(p.ID))}))
	copied := must(b.Catalog(copy.ID)).Operations[0]
	if copied.OpenKey != "" || len(copied.Outputs) != 1 || len(must(b.OperationAccess(copied.ID)).AppIDs) != 0 ||
		len(must(b.ProjectCalls(copy.ID, ""))) != 0 || len(must(b.ProjectArtifacts(copy.ID))) != 0 {
		t.Fatal("备份恢复只应复制定义", copied)
	}
}

func TestOperationCallUsesActiveEntryUntilIdle(t *testing.T) {
	b, _ := openBoard(t, 2)
	p := sampleProject(t, b)
	op, h := operationGraph(t, b, p.ID, "审核导出", `{"format":1,"nodes":[
		{"id":"event","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
		{"id":"info","kind":"call.info","expand":[{"id":"order","port":"value","path":["externalId"]}]},
		{"id":"report","kind":"call.progress","inputs":{"percent":{"default":45}}},
		{"id":"check","kind":"ui.confirm"},
		{"id":"rejected","kind":"call.error","inputs":{"code":{"default":"REJECTED"},"message":{"default":"未通过审核"}}},
		{"id":"done","kind":"call.return","config":{"operationId":"OPERATION"}}],
		"edges":[
		{"kind":"exec","from":["event","next"],"to":["report","in"]},
		{"kind":"data","from":["info","order"],"to":["report","message"]},
		{"kind":"exec","from":["report","next"],"to":["check","in"]},
		{"kind":"exec","from":["check","confirm"],"to":["done","in"]},
		{"kind":"exec","from":["check","reject"],"to":["rejected","in"]}]}`)
	must(b.SaveOperationAccess(op.ID, AccessSettings{Key: "export", Enabled: true, BlueprintID: h.ID, EntryID: "event"}))
	start := func(order string) OperationCall {
		t.Helper()
		receipt := must(b.StartCall(nil, op.ID, "", CallInput{ExternalID: order, Args: object{}}))
		id := must(b.OperationCall(receipt.CallID)).RunID
		waitRun(t, b, id, "waiting")
		call := must(b.OperationCall(receipt.CallID))
		if call.Status != "waiting" || call.Source != "test" || call.Version != 1 || call.Progress == nil ||
			call.Progress.Percent != 45 || call.Progress.Message != order {
			t.Fatalf("等待时应保留本次调用的版本和进度 %v", call)
		}
		return call
	}
	first := start("001")
	// 新版本移除了原入口。蓝图空闲前，试调仍使用旧入口和旧参数。
	must(b.SaveBlueprint(h.ID, 1, bp.Graph{Format: 1, Nodes: []bp.Node{
		{ID: "changed", Kind: "event.operation.project", Config: object{"operationId": op.ID}},
	}}))
	second := start("002")
	q := must(b.Requests(p.ID, 0, first.RunID, true))[0]
	must(b.Answer(bp.Text(q["id"]), Answer{Action: "submit", Indices: []int{1}}))
	waitRun(t, b, first.RunID, "completed")
	got := must(b.OperationCall(first.CallID))
	if got.Status != "failed" || got.Error == nil || got.Error.Code != "REJECTED" || got.Error.Message != "未通过审核" {
		t.Fatal("应保留蓝图明确返回的业务错误", got)
	}
	if !must(b.OperationAccess(op.ID)).Available {
		t.Fatal("仍有调用等待时不应切版")
	}
	noReply := start("003")
	q = must(b.Requests(p.ID, 0, noReply.RunID, true))[0]
	must(b.Answer(bp.Text(q["id"]), Answer{Action: "cancel"}))
	waitRun(t, b, noReply.RunID, "completed")
	if got := must(b.OperationCall(noReply.CallID)); got.Status != "failed" || got.Error == nil || got.Error.Code != "missing_result" {
		t.Fatal("未连接答复节点的路径不能算作成功", got)
	}
	must(b.Stop(second.RunID))
	if must(b.OperationCall(second.CallID)).Status != "cancelled" || must(b.OperationAccess(op.ID)).Available {
		t.Fatal("停止最后一次调用后应切换到新版本")
	}
	if _, err := b.StartCall(nil, op.ID, "", CallInput{Args: object{}}); !errors.Is(err, ErrOperationUnavailable) {
		t.Fatal("旧入口失效后不能将请求交给其他入口", err)
	}
}

func TestOperationCallWaitsForAllBranches(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "并行导出", `{"format":1,"nodes":[
		{"id":"event","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
		{"id":"fork","kind":"fork","config":{"outputs":["a","b"]}},
		{"id":"done","kind":"call.return","config":{"operationId":"OPERATION"}},
		{"id":"check","kind":"ui.confirm"},
		{"id":"failure","kind":"debug.error","inputs":{"message":{"default":"内部错误详情"}}}],
		"edges":[
		{"kind":"exec","from":["event","next"],"to":["fork","in"]},
		{"kind":"exec","from":["fork","a"],"to":["done","in"]},
		{"kind":"exec","from":["fork","b"],"to":["check","in"]},
		{"kind":"exec","from":["check","confirm"],"to":["failure","in"]}]}`)
	d := must(b.Trigger(op.ID, TriggerInput{}))
	run := waitRun(t, b, d.RunIDs[0], "waiting")
	if c := must(b.OperationCall(d.CallID)); c.Status != "waiting" || c.Result != nil || len(c.Files) != 0 {
		t.Fatal("还有分支等待时不能提前交付", c)
	}
	q := must(b.Requests(p.ID, 0, run.ID, true))[0]
	must(b.Answer(bp.Text(q["id"]), Answer{Action: "submit", Indices: []int{0}}))
	waitRun(t, b, run.ID, "failed")
	c := must(b.OperationCall(d.CallID))
	if c.Status != "failed" || c.Error == nil || c.Error.Code != "execution_failed" || c.Result != nil || must(b.RunDetail(run.ID))["callId"] != d.CallID {
		t.Fatal("其他分支失败时应只保留调用失败信息", c)
	}
	for _, mode := range []string{"resume", "restart"} {
		if _, err := b.Retry(run.ID, mode); !errors.Is(err, ErrConflict) {
			t.Fatal("已结束的调用应重新发起", err)
		}
	}
}

func TestOperationSchemaMapsOnlyPublicFields(t *testing.T) {
	c := bp.Catalog{Types: []bp.TypeDef{{ID: "row", Name: "明细", Kind: "struct", Fields: []bp.Field{
		{ID: "internal", Key: "quantity", Name: "数量", Type: "int"},
	}}}}
	rows := bp.Field{ID: "rows", Key: "items", Name: "明细", Type: "struct:row[]", Required: true}
	op := bp.Operation{Params: []bp.Field{rows,
		{ID: "worker", Name: "执行者", Type: "agent", Required: true, Rule: object{"default": object{"resolve": "projectAgent"}}},
	}, Outputs: []bp.Field{rows}}
	s, example, err := operationSchema(c, op, "export")
	if err != nil || len(s.Params) != 1 || len(s.Types) != 1 || s.Types[0].Fields[0].ID != "quantity" || len(example.Args) != 1 {
		t.Fatal("接口只应公开业务字段", s, example, err)
	}
	args := object{"items": []any{object{"quantity": float64(0)}}}
	input := must(operationArgs(c, op, args))
	if input["rows"].([]any)[0].(object)["internal"] != float64(0) || !reflect.DeepEqual(must(mapAPIValue(c, rows.Type, input["rows"], false, nil)), args["items"]) {
		t.Fatal("嵌套字段应按各自的接口名称双向转换", input)
	}
	if _, err := operationArgs(c, op, object{"items": []any{object{"quantity": "2"}}}); err == nil ||
		!strings.Contains(err.Error(), "items 第 1 项 quantity") || strings.Contains(err.Error(), "internal") {
		t.Fatal("类型错误应按接口字段名定位到数组元素", err)
	}
	for _, invalid := range []object{{}, {"items": []any{}, "worker": object{}}, {"items": []any{object{"internal": float64(2)}}}} {
		if _, err := operationArgs(c, op, invalid); err == nil {
			t.Fatal("不应接受未声明或类型不符的参数", invalid)
		}
	}
}
