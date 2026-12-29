package board

import (
	"encoding/json/v2"
	"strings"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestDocumentReadSnapshotAndEditConflict(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	doc := must(b.ChangeDocument(p.ID, "", DocumentChange{Action: "create", Title: new("说明"), Content: new("旧正文")}))
	op := must(b.SaveOperation(p.ID, "", bp.Operation{Name: "修订", Target: "document"}, false))
	body := `{"format":1,"nodes":[
	{"id":"start","kind":"event.operation","config":{"operationId":"OPERATION"}},
	{"id":"read","kind":"document.read"},
	{"id":"append","kind":"document.append","inputs":{"content":{"default":"＋追加"}}},
	{"id":"edit","kind":"document.edit","inputs":{"content":{"default":"过期稿"}}},
	{"id":"previous","kind":"ui.show"},
	{"id":"user","kind":"event.document","config":{"event":"document.edited","source":"user"}},
	{"id":"auto","kind":"event.document","config":{"event":"document.edited","source":"blueprint"}},
	{"id":"emit","kind":"operation.emit","config":{"operationId":"NOTICE"}}],
	"edges":[
	{"kind":"exec","from":["start","next"],"to":["read","in"]},
	{"kind":"data","from":["start","document"],"to":["read","document"]},
	{"kind":"exec","from":["read","next"],"to":["append","in"]},
	{"kind":"data","from":["read","document"],"to":["append","document"]},
	{"kind":"exec","from":["append","next"],"to":["edit","in"]},
	{"kind":"data","from":["read","document"],"to":["edit","document"]},
	{"kind":"data","from":["read","version"],"to":["edit","baseVersion"]},
	{"kind":"exec","from":["edit","conflict"],"to":["previous","in"]},
	{"kind":"data","from":["read","content"],"to":["previous","text"]},
	{"kind":"exec","from":["auto","next"],"to":["emit","in"]},
	{"kind":"data","from":["auto","after"],"to":["emit","document"]}]}`
	notice := must(b.SaveOperation(p.ID, "", bp.Operation{Name: "通知", Target: "document"}, false))
	var g bp.Graph
	if err := json.Unmarshal([]byte(strings.NewReplacer("OPERATION", op.ID, "NOTICE", notice.ID).Replace(body)), &g); err != nil {
		t.Fatal(err)
	}
	must(b.CreateBlueprint(p.ID, "修订", true, g))
	id := must(b.Trigger(op.ID, TriggerInput{DocumentID: doc.ID})).RunIDs[0]
	waitRun(t, b, id, "completed")
	current := must(b.Document(p.ID, doc.ID))
	if current.Content != "旧正文＋追加" || current.Version != 2 {
		t.Fatal("过期稿覆盖了最新正文", current)
	}
	run := must(b.RunDetail(id))
	steps := run["steps"].([]Step)
	if len(steps) != 5 || steps[3].ExitPort != "conflict" || steps[4].NodeID != "previous" {
		t.Fatal("应沿版本冲突出口继续", steps)
	}
	output := bp.Decode[object](must(b.StepDetail(id, steps[4].ID))["outputs"])
	if output["text"] != "旧正文" {
		t.Fatal("同一步骤的正文被重新读取", output)
	}
	children := run["childEventIds"].([]string)
	if len(children) != 1 {
		t.Fatal("冲突不应触发编辑事件", children)
	}
	event := must(b.Event(children[0]))
	runs := event["runs"].([]Run)
	if len(runs) != 1 || runs[0].EntryID != "auto" {
		t.Fatal("编辑事件来源过滤不正确", runs)
	}
	e := event["event"].(object)
	before, after := e["before"].(object), e["after"].(object)
	if before["version"] != float64(1) || after["version"] != float64(2) || before["content"] != nil || after["content"] != nil {
		t.Fatal("变更前后应只保留文档元数据", e)
	}
	waitRun(t, b, runs[0].ID, "completed")
	next := must(b.RunDetail(runs[0].ID))["childEventIds"].([]string)[0]
	emitted := must(b.Event(next))["event"].(object)
	if emitted["operationId"] != notice.ID || emitted["document"].(object)["id"] != doc.ID || len(emitted["args"].(object)) != 0 {
		t.Fatal("目标文档应与普通参数分开传递", emitted)
	}
}

func TestDocumentOperationRemapsNestedDefaults(t *testing.T) {
	b, _ := openBoard(t, 1)
	source := sampleProject(t, b)
	target := must(b.SaveProject("", object{"name": "新项目", "path": t.TempDir()}))
	first := must(b.ChangeDocument(source.ID, "", DocumentChange{Action: "create", Title: new("甲")}))
	other := must(b.ChangeDocument(target.ID, "", DocumentChange{Action: "create", Title: new("乙")}))
	typ := must(b.SaveType(source.ID, "", bp.TypeDef{Name: "资料", Kind: "struct", Fields: []bp.Field{
		{ID: "refs", Name: "引用", Type: "document[]"},
	}}))
	value := object{"refs": []any{bp.Decode[object](first.Document)}}
	op := must(b.SaveOperation(source.ID, "", bp.Operation{Name: "对照", Target: "document", Params: []bp.Field{
		{ID: "input", Name: "资料", Type: "struct:" + typ.ID, Rule: object{"default": value}},
	}}, false))
	if _, err := b.CopyOperation(op.ID, target.ID, nil, nil); err == nil {
		t.Fatal("跨项目复制应重新选择默认文档")
	}
	copied := must(b.CopyOperation(op.ID, target.ID, nil, map[string]string{first.ID: other.ID}))
	if _, err := b.Trigger(copied.ID, TriggerInput{DocumentID: first.ID}); err == nil {
		t.Fatal("不能在其他项目中触发文档操作")
	}
	if _, err := b.Trigger(copied.ID, TriggerInput{DocumentID: other.ID, Args: object{"input": value}}); err == nil {
		t.Fatal("不能在结构体内传入其他项目的文档")
	}
	must(b.ChangeDocument(target.ID, other.ID, DocumentChange{Action: "edit", Title: new("最新标题"), BaseVersion: other.Version}))
	d := must(b.Trigger(copied.ID, TriggerInput{DocumentID: other.ID}))
	event := must(b.Event(d.EventID))["event"].(object)
	doc := event["args"].(object)["input"].(object)["refs"].([]any)[0].(object)
	if doc["id"] != other.ID || doc["title"] != "最新标题" || doc["projectId"] != target.ID {
		t.Fatal("默认值应按目标文档标识取触发时的快照", doc)
	}
	must(b.ChangeDocument(target.ID, other.ID, DocumentChange{Action: "delete"}))
	if _, err := b.Trigger(copied.ID, TriggerInput{DocumentID: other.ID}); err == nil {
		t.Fatal("不能触发回收站中文档的操作")
	}
}

func TestRestoreInventoryKeepsLegacyFileInput(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	op := must(b.Catalog(p.ID)).Operations[0]
	for _, h := range must(b.Blueprints(p.ID)) {
		if h.Name != "项目盘点" {
			continue
		}
		legacy := bp.Graph{Format: 1, Nodes: []bp.Node{
			{ID: "start", Kind: "event.operation", Config: object{"operationId": op.ID}},
			{ID: "file", Kind: "file.read"},
		}, Edges: []bp.Edge{{Kind: "data", From: bp.Endpoint{"start", "path"}, To: bp.Endpoint{"file", "path"}}}}
		must(b.SaveBlueprint(h.ID, h.SavedVersion, legacy))
	}
	reset := must(b.SaveOperation("", op.ID, bp.Operation{}, true))
	if len(reset.Params) != 2 || reset.Params[0].ID != "path" || reset.Params[0].Rule["default"] != "docs/prd.md" {
		t.Fatal("旧蓝图只读取文件路径，恢复操作不应提供无效的文档选项", reset.Params)
	}
}

func TestInventoryUsesDocumentWithoutFileAndLinksBothTaskLists(t *testing.T) {
	b, runner := openBoard(t, 2)
	p := sampleProject(t, b)
	doc := must(b.ChangeDocument(p.ID, "", DocumentChange{Action: "create", Title: new("需求"), Content: new("用户可以按日期查询和导出订单")}))
	op := must(b.Catalog(p.ID)).Operations[0]
	id := must(b.Trigger(op.ID, TriggerInput{Args: object{"requirements": bp.Decode[object](doc.Document)}})).RunIDs[0]
	call := runner.next(t)
	if !strings.Contains(call.Prompt, doc.Content) {
		t.Fatal("项目盘点没有读取所选文档", call.Prompt)
	}
	call.outputs(`{"implemented":[{"title":"查询","content":"按日期查询","priority":"normal","files":[]}],"planned":[{"title":"导出","content":"下载订单","priority":"high","files":[]}]}`)
	waitRun(t, b, id, "completed")
	tasks := must(cards(b.db, p.ID, false))
	if len(tasks) != 2 || tasks[0].Status != "todo" || tasks[1].Status != "done" {
		t.Fatal("盘点结果应分别创建未完成和已完成任务", tasks)
	}
	for _, task := range tasks {
		refs := must(documentList(b.db, p.ID, "task.documents", object{"task": bp.Decode[object](task)})).([]any)
		if len(refs) != 1 || refs[0].(object)["id"] != doc.ID || refs[0].(object)["content"] != nil {
			t.Fatal("任务应能反查到来源文档的引用", task, refs)
		}
	}
	if got := must(b.Document(p.ID, doc.ID)).TaskIDs; len(got) != 2 {
		t.Fatal("文档应同时关联两组任务", got)
	}
}

func TestDocumentEditRequiresOriginalVersionAndPreservesOmittedContent(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "修改标题", `{"format":1,"nodes":[
	{"id":"start","kind":"event.operation","config":{"operationId":"OPERATION"}},
	{"id":"create","kind":"document.create","inputs":{"title":{"default":"原题"},"content":{"default":"不变"}},"expand":[{"id":"version","port":"document","path":["version"]}]},
	{"id":"invalid","kind":"document.edit","inputs":{"content":{"default":"缺少版本"}}},
	{"id":"rename","kind":"document.edit","inputs":{"title":{"default":"新题"}}}],
	"edges":[
	{"kind":"exec","from":["start","next"],"to":["create","in"]},
	{"kind":"exec","from":["create","next"],"to":["invalid","in"]},
	{"kind":"data","from":["create","document"],"to":["invalid","document"]},
	{"kind":"exec","from":["invalid","fail"],"to":["rename","in"]},
	{"kind":"data","from":["create","document"],"to":["rename","document"]},
	{"kind":"data","from":["create","version"],"to":["rename","baseVersion"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	waitRun(t, b, id, "completed")
	steps := must(b.RunDetail(id))["steps"].([]Step)
	if len(steps) != 4 || steps[2].ExitPort != "fail" || steps[3].ExitPort != "next" {
		t.Fatal("原版本缺失应走失败出口，补齐后可编辑", steps)
	}
	doc := must(b.Document(p.ID, must(b.Documents(p.ID, DocumentFilter{}))[0].ID))
	if doc.Title != "新题" || doc.Content != "不变" || doc.Version != 2 {
		t.Fatal("只更新标题时应保留正文", doc)
	}
}

func TestDocumentListDistinguishesRootFromAllFolders(t *testing.T) {
	b, _ := openBoard(t, 1)
	pid := sampleProject(t, b).ID
	folder := must(b.ChangeDocumentFolder(pid, "", DocumentFolderChange{Action: "create", Name: "设计"}))
	root := must(b.ChangeDocument(pid, "", DocumentChange{Action: "create", Title: new("根目录文档")}))
	child := must(b.ChangeDocument(pid, "", DocumentChange{Action: "create", Title: new("子目录文档"), FolderID: folder.ID}))
	all := must(documentList(b.db, pid, "document.list", nil)).([]any)
	top := must(documentList(b.db, pid, "document.list", object{"folderId": ""})).([]any)
	inside := must(documentList(b.db, pid, "document.list", object{"folderId": folder.ID})).([]any)
	if len(all) != 2 || len(top) != 1 || top[0].(object)["id"] != root.ID || len(inside) != 1 || inside[0].(object)["id"] != child.ID {
		t.Fatal("省略目录应查全部，显式空目录只查根目录", all, top, inside)
	}
}
