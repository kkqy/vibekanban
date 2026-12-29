package board

import (
	"slices"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestProjectBackupRestoresDocumentReferences(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	root := must(b.ChangeDocumentFolder(p.ID, "", DocumentFolderChange{Action: "create", Name: "产品"}))
	f := must(b.ChangeDocumentFolder(p.ID, "", DocumentFolderChange{Action: "create", Name: "验收", ParentID: root.ID}))
	task := must(b.ChangeTask(p.ID, 0, object{"title": "检查需求", "status": "done"}, false)).Task
	doc := must(b.ChangeDocument(p.ID, "", DocumentChange{Action: "create", Title: new("规格"), Content: new("草稿"), FolderID: f.ID, Favorite: new(true), TaskIDs: []int64{task.ID}}))
	ref := bp.Decode[object](doc.Document)
	must(b.ChangeDocument(p.ID, doc.ID, DocumentChange{Action: "edit", BaseVersion: 1, Title: new("新标题"), Content: new(f.ID)}))
	trash := must(b.ChangeDocument(p.ID, "", DocumentChange{Action: "create", Title: new("旧版"), FolderID: f.ID}))
	must(b.ChangeDocument(p.ID, trash.ID, DocumentChange{Action: "delete"}))
	must(b.SaveOperation(p.ID, "", bp.Operation{Name: "检查", Target: "document", Params: []bp.Field{
		{ID: "refs", Name: "参考文档", Type: "document[]", Rule: object{"default": []any{ref}}},
	}}, false))
	g := bp.Graph{Format: 1, Variables: []bp.Variable{{ID: "spec", Name: "需求", Type: "document", Initial: ref}}, Nodes: []bp.Node{
		{ID: "ref", Kind: "constant", Config: object{"type": "document", "value": ref}},
		{ID: "move", Kind: "document.move", Inputs: map[string]object{"document": {"default": ref}, "folderId": {"default": f.ID}, "beforeId": {"default": trash.ID}}},
		{ID: "folder", Kind: "constant", Config: object{"type": "text", "value": f.ID}},
		{ID: "list", Kind: "document.list"},
		{ID: "text", Kind: "constant", Config: object{"type": "text", "value": f.ID}},
	}, Edges: []bp.Edge{{Kind: "data", From: bp.Endpoint{"folder", "value"}, To: bp.Endpoint{"list", "folderId"}}}}
	must(b.CreateBlueprint(p.ID, "整理", false, g))
	backup := must(b.ExportProject(p.ID))
	raw := encode(backup)
	restored := must(b.RestoreProject(t.Context(), RestoreInput{Backup: backup}))
	clone := must(b.ExportProject(restored.ID))
	if len(clone.Documents) != 2 || len(clone.DocumentFolders) != 2 || len(clone.Tasks) != 1 || encode(backup) != raw {
		t.Fatal("文档、目录、任务没有完整保留或备份被改写")
	}
	for i, item := range clone.Documents {
		original := backup.Documents[i]
		if item.ID == original.ID || !slices.Equal(item.Versions, original.Versions) {
			t.Fatal("恢复后重新导出时文档顺序或版本归属不符", item)
		}
	}
	d := must(b.Documents(restored.ID, DocumentFilter{}))[0]
	link := must(b.Document(restored.ID, d.ID))
	deleted := must(b.Documents(restored.ID, DocumentFilter{Deleted: true}))[0]
	if d.ID == doc.ID || d.FolderID == f.ID || deleted.FolderID != d.FolderID || d.Version != 2 || d.Title != "新标题" || !d.Favorite ||
		link.Content != f.ID || must(b.DocumentVersion(restored.ID, d.ID, 1)).Content != "草稿" ||
		!slices.Equal(link.TaskIDs, []int64{clone.Tasks[0].ID}) || link.TaskIDs[0] == task.ID {
		t.Fatal("恢复时丢失了历史、关联或改写了正文", link, deleted)
	}
	if clone.DocumentFolders[1].ID != d.FolderID || clone.DocumentFolders[1].ParentID != clone.DocumentFolders[0].ID {
		t.Fatal("目录层级不匹配", clone.DocumentFolders)
	}
	graph := clone.Blueprints[len(clone.Blueprints)-1].Graph
	pins := graph.Nodes[1].Inputs
	for _, v := range []any{clone.Operations[1].Params[0].Rule["default"].([]any)[0], graph.Variables[0].Initial, graph.Nodes[0].Config["value"], pins["document"]["default"]} {
		m := v.(object)
		if m["id"] != d.ID || m["projectId"] != restored.ID || m["folderId"] != d.FolderID {
			t.Fatal("文档引用未重映射", m)
		}
	}
	if pins["folderId"]["default"] != d.FolderID || pins["beforeId"]["default"] != deleted.ID || graph.Nodes[2].Config["value"] != d.FolderID || graph.Nodes[4].Config["value"] != f.ID {
		t.Fatal("仅专用于文档和目录的标识应被重新映射", graph.Nodes)
	}
	var events int
	if err := b.db.QueryRow("SELECT count(*) FROM trigger_events WHERE project_id=?", restored.ID).Scan(&events); err != nil || events != 0 {
		t.Fatal("恢复不应触发事件", events, err)
	}
}

func TestProjectBackupKeepsDeletedFolderReferences(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	old := must(b.ChangeDocumentFolder(p.ID, "", DocumentFolderChange{Action: "create", Name: "验收"}))
	doc := must(b.ChangeDocument(p.ID, "", DocumentChange{Action: "create", Title: new("报告"), FolderID: old.ID}))
	g := bp.Graph{Format: 1, Nodes: []bp.Node{
		{ID: "list", Kind: "document.list", Inputs: map[string]object{"folderId": {"default": old.ID}}},
		{ID: "ref", Kind: "constant", Config: object{"type": "document", "value": bp.Decode[object](doc.Document)}},
	}}
	must(b.CreateBlueprint(p.ID, "验收资料", true, g))
	other := must(b.ChangeDocumentFolder(p.ID, "", DocumentFolderChange{Action: "create", Name: old.Name}))
	must(b.ChangeDocument(p.ID, doc.ID, DocumentChange{Action: "move", FolderID: other.ID}))
	must(b.ChangeDocumentFolder(p.ID, old.ID, DocumentFolderChange{Action: "delete"}))

	backup := must(b.ExportProject(p.ID))
	restored, err := b.RestoreProject(t.Context(), RestoreInput{Backup: backup})
	if err != nil {
		t.Fatal("蓝图引用已删除的空目录不应阻止恢复项目", err)
	}
	heads := must(b.Blueprints(restored.ID))
	h := heads[len(heads)-1]
	nodes := must(b.Revision(h.ID, 1)).Graph.Nodes
	ref := nodes[1].Config["value"].(object)
	if h.Enabled || nodes[0].Inputs["folderId"]["default"] != old.ID || ref["folderId"] != old.ID {
		t.Fatal("应保留失效引用并停用蓝图，不能改指根目录或同名目录", h, nodes)
	}
	folders := must(b.DocumentFolders(restored.ID))
	current := must(b.Document(restored.ID, bp.Text(ref["id"])))
	if len(folders) != 1 || current.FolderID != folders[0].ID || current.FolderID == other.ID {
		t.Fatal("实际文档应关联到恢复后的现有目录", folders, current)
	}
}
