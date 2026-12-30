package board

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/kkqy/vibekanban/docs/design"
	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/kkqy/vibekanban/internal/modules/agents"
	"github.com/kkqy/vibekanban/internal/modules/document"
)

func TestUpgradeKeepsOperationEvents(t *testing.T) {
	for _, version := range []int{6, 7, 8, 9} {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			dir := testDataDir(t, 1)
			db := must(sql.Open("sqlite", filepath.Join(dir, "board.db")))
			must(db.Exec(agents.Schema + design.BaseSchema + strings.Join(migrations[5:version+1], "\n") + `
	INSERT INTO projects(id,name,path,created_at,updated_at) VALUES('p','项目','.',1,2);
	INSERT INTO operations VALUES('op','p','盘点','project','inventory',1,'[]');
	INSERT INTO trigger_events(id,project_id,kind,source,operation_id,payload_json,created_at,root_id)
		VALUES('e','p','operation','user','op','{"args":{}}',2,'e');
	`))
			if version >= 7 {
				must(db.Exec(document.Module().Schema + `
	INSERT INTO documents(id,project_id,version,position,created_at,updated_at) VALUES('d','p',1,0,1,2);
	INSERT INTO document_versions(document_id,version,title,content,source,created_at) VALUES('d',1,'旧文档','已有正文','user',1);
	`))
			}
			must(db.Exec(fmt.Sprintf("PRAGMA user_version=%d", version)))
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}

			b := must(Open(t.Context(), dir, make(controlledRunner)))
			defer b.Close()
			if version >= 7 && must(b.Document("p", "d")).Content != "已有正文" {
				t.Fatal("升级时应沿用既有文档和版本")
			}
			var preserved bool
			err := b.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM operations o JOIN trigger_events e ON e.operation_id=o.id
		WHERE o.id='op' AND o.project_id='p' AND o.name='盘点' AND o.target='project' AND o.builtin_key='inventory'
		AND o.pinned=1 AND o.params_json='[]' AND o.outputs_json='[]' AND e.id='e' AND e.root_id='e' AND e.payload_json='{"args":{}}')
		AND NOT EXISTS(SELECT 1 FROM operation_access)
		AND (SELECT user_version FROM pragma_user_version)=? AND NOT EXISTS(SELECT 1 FROM pragma_foreign_key_check)
 AND (SELECT count(*) FROM sqlite_schema WHERE type='index' AND name IN ('steps_live','events_parent_step','runs_retry'))=3`, schemaVersion).Scan(&preserved)
			if err != nil || !preserved {
				t.Fatal("升级后原有操作和事件应保持关联", err)
			}
			must(b.writer.Exec("INSERT INTO operations(id,project_id,name,target,params_json) VALUES('doc','p','处理文档','document','[]')"))
			if _, err := b.writer.Exec("DELETE FROM operations WHERE id='op'"); err == nil {
				t.Fatal("升级后仍需检查事件引用的操作")
			}
		})
	}
}

func TestDocumentEditConflictAndHistory(t *testing.T) {
	b, _ := openBoard(t, 1)
	pid := sampleProject(t, b).ID
	d := must(b.ChangeDocument(pid, "", DocumentChange{Action: "create", Title: new("首版"), Content: new("原文")}))
	must(b.ChangeDocument(pid, d.ID, DocumentChange{Action: "edit", BaseVersion: d.Version, Title: new("第二版"), Content: new("")}))
	for _, action := range []string{"edit", "restoreVersion"} {
		if _, err := b.ChangeDocument(pid, d.ID, DocumentChange{Action: action, Version: 1, BaseVersion: 1, Content: new("过期草稿")}); !errors.Is(err, ErrDocumentConflict) {
			t.Fatal("旧版本不应覆盖当前内容", action, err)
		}
	}
	restored := must(b.ChangeDocument(pid, d.ID, DocumentChange{Action: "restoreVersion", Version: 1, BaseVersion: 2}))
	v2 := must(b.DocumentVersion(pid, d.ID, 2))
	if restored.Version != 3 || restored.Title != d.Title || restored.Content != d.Content || v2.Content != "" || v2.Title != "第二版" {
		t.Fatal("恢复应写入新版本并保留旧快照", restored, v2)
	}
	var appends sync.WaitGroup
	for _, part := range []string{"甲", "乙"} {
		appends.Go(func() {
			if _, err := b.ChangeDocument(pid, d.ID, DocumentChange{Action: "append", Content: &part}); err != nil {
				t.Error(err)
			}
		})
	}
	appends.Wait()
	current := must(b.Document(pid, d.ID))
	if current.Version != 5 || (current.Content != "原文甲乙" && current.Content != "原文乙甲") {
		t.Fatal("追加必须基于最新内容", current)
	}
	versions := must(b.DocumentVersions(pid, d.ID))
	events := must(collect(b.db, eventSQL+" WHERE project_id=? ORDER BY rowid", scanEvent, pid))
	if len(versions) != 5 || versions[0].Version != 5 || versions[4].Source != "user" || len(events) != 5 || strings.Contains(encode(events), `"content"`) ||
		events[0]["kind"] != "document.created" || events[1]["kind"] != "document.edited" || numberID(events[1]["before"].(object)["version"]) != 1 || numberID(events[1]["after"].(object)["version"]) != 2 {
		t.Fatal("版本和事件应一致，事件不应带正文", versions, events)
	}
}

func TestDocumentHistorySurvivesRunCleanup(t *testing.T) {
	b, _ := openBoard(t, 1)
	pid := sampleProject(t, b).ID
	op, _ := operationGraph(t, b, pid, "记录结果", `{"format":1,"nodes":[{"id":"start","kind":"event.operation.project","config":{"operationId":"OPERATION"}}]}`)
	runID := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	waitRun(t, b, runID, "completed")
	w := modhost.Mutation{ProjectID: pid, RunID: runID, Kind: "document.create", Inputs: object{"title": "验收", "content": "通过"}, Outputs: object{}}
	if err := b.update(func(tx *sql.Tx) error {
		return b.services[document.ID].Write(tx, &w)
	}); err != nil {
		t.Fatal(err)
	}
	d := w.Outputs["document"].(Document)
	if !must(b.DocumentVersions(pid, d.ID))[0].RunAvailable {
		t.Fatal("运行记录保留期间应能从版本列表跳转")
	}
	must(b.writer.Exec(`UPDATE trigger_events SET created_at=1; UPDATE runs SET finished_at=1; UPDATE steps SET finished_at=1;`))
	if removed := must(b.CleanHistory(1)).Removed; removed.Runs != 1 {
		t.Fatal("应清理运行记录", removed)
	}
	if v := must(b.DocumentVersion(pid, d.ID, 1)); v.Source != "blueprint" || v.RunID != runID || v.Content != "通过" {
		t.Fatal("文档版本和来源应独立保留", v)
	}
	if v := must(b.DocumentVersions(pid, d.ID))[0]; v.RunAvailable || v.RunID != runID {
		t.Fatal("清理后应保留来源编号，移除跳转", v)
	}
}

func TestDocumentTreeAndTrash(t *testing.T) {
	b, _ := openBoard(t, 1)
	pid := sampleProject(t, b).ID
	root := must(b.ChangeDocumentFolder(pid, "", DocumentFolderChange{Action: "create", Name: "设计"}))
	child := must(b.ChangeDocumentFolder(pid, "", DocumentFolderChange{Action: "create", Name: "原型", ParentID: root.ID}))
	if _, err := b.ChangeDocumentFolder(pid, root.ID, DocumentFolderChange{Action: "move", ParentID: child.ID}); err == nil {
		t.Fatal("不应移入子目录")
	}
	must(b.ChangeDocumentFolder(pid, child.ID, DocumentFolderChange{Action: "move", BeforeID: root.ID}))
	if folders := must(b.DocumentFolders(pid)); folders[0].ID != child.ID || folders[1].ID != root.ID {
		t.Fatal(folders)
	}
	a := must(b.ChangeDocument(pid, "", DocumentChange{Action: "create", Title: new("方案"), FolderID: root.ID}))
	d := must(b.ChangeDocument(pid, "", DocumentChange{Action: "create", Title: new("草图"), Content: new("完成 95%")}))
	must(b.ChangeDocument(pid, d.ID, DocumentChange{Action: "move", FolderID: root.ID, BeforeID: a.ID}))
	if docs := must(b.Documents(pid, DocumentFilter{FolderID: root.ID})); len(docs) != 2 || docs[0].ID != d.ID {
		t.Fatal("跨目录放置位置错误", docs)
	}
	if _, err := b.ChangeDocumentFolder(pid, root.ID, DocumentFolderChange{Action: "delete"}); err == nil {
		t.Fatal("不能删除非空目录")
	}
	must(b.ChangeDocument(pid, d.ID, DocumentChange{Action: "favorite", Favorite: new(true)}))
	if docs := must(b.Documents(pid, DocumentFilter{Query: "%", Favorite: true})); len(docs) != 1 || docs[0].ID != d.ID {
		t.Fatal("应按原文搜索标题和正文", docs)
	}
	must(b.ChangeDocument(pid, d.ID, DocumentChange{Action: "delete"}))
	if docs := must(b.Documents(pid, DocumentFilter{Deleted: true})); len(docs) != 1 || docs[0].ID != d.ID || len(must(b.Documents(pid, DocumentFilter{}))) != 1 {
		t.Fatal("回收站与文档列表应分开", docs)
	}
	if _, err := b.ChangeDocument(pid, d.ID, DocumentChange{Action: "append", Content: new("修改")}); !errors.Is(err, ErrConflict) {
		t.Fatal("回收站文档不能编辑", err)
	}
	must(b.ChangeDocument(pid, a.ID, DocumentChange{Action: "move"}))
	must(b.ChangeDocumentFolder(pid, root.ID, DocumentFolderChange{Action: "delete"}))
	restored := must(b.ChangeDocument(pid, d.ID, DocumentChange{Action: "restore"}))
	if restored.DeletedAt != "" || restored.FolderID != "" || restored.Version != 1 || restored.Content != d.Content || !restored.Favorite {
		t.Fatal("原目录删除后应恢复到根目录，保留历史和收藏", restored)
	}
}

func TestDocumentMoveOnlyDispatchesWhenOrderChanges(t *testing.T) {
	b, _ := openBoard(t, 1)
	pid := sampleProject(t, b).ID
	create := func(title string) DocumentDetail {
		return must(b.ChangeDocument(pid, "", DocumentChange{Action: "create", Title: &title, Content: new("原文")}))
	}
	first, middle, last := create("甲"), create("乙"), create("丙")
	must(b.ChangeDocument(pid, middle.ID, DocumentChange{Action: "delete"}))
	// 回收站中的乙不参与排序，甲和丙仍是相邻文档。
	for _, move := range []struct {
		doc    DocumentDetail
		before string
	}{{first, last.ID}, {last, ""}, {first, first.ID}} {
		got := must(b.ChangeDocument(pid, move.doc.ID, DocumentChange{Action: "move", BeforeID: move.before}))
		if got.Document != move.doc.Document || got.Content != move.doc.Content {
			t.Fatal("原位移动应返回未改动的文档", got)
		}
	}
	if docs := must(b.Documents(pid, DocumentFilter{})); !slices.Equal(docs, []Document{first.Document, last.Document}) {
		t.Fatal("原位移动不应改变任何同级排序值", docs)
	}
	must(b.ChangeDocument(pid, last.ID, DocumentChange{Action: "move", BeforeID: first.ID}))
	events := must(collect(b.db, eventSQL+" WHERE kind='document.moved'", scanEvent))
	if len(events) != 1 || events[0]["after"].(object)["id"] != last.ID {
		t.Fatal("只有丙移到甲之前才应分发移动事件", events)
	}
}

func TestDocumentTaskLinksStayInProject(t *testing.T) {
	b, _ := openBoard(t, 1)
	pid := sampleProject(t, b).ID
	other := must(b.SaveProject("", object{"name": "另一项目", "path": t.TempDir()})).ID
	card := func(p string) int64 {
		return must(b.ChangeTask(p, 0, object{"title": "验收", "status": "done"}, false)).Task.ID
	}
	first, second, foreign := card(pid), card(pid), card(other)
	if _, err := b.ChangeDocument(pid, "", DocumentChange{Action: "create", Title: new("错误关联"), TaskIDs: []int64{first, foreign}}); err == nil || len(must(b.Documents(pid, DocumentFilter{}))) != 0 {
		t.Fatal("跨项目关联应整体回滚", err)
	}
	d := must(b.ChangeDocument(pid, "", DocumentChange{Action: "create", Title: new("验收"), TaskIDs: []int64{first}}))
	must(b.ChangeDocument(pid, "", DocumentChange{Action: "create", Title: new("补充"), TaskIDs: []int64{second}}))
	linked := must(b.ChangeDocument(pid, d.ID, DocumentChange{Action: "link", TaskID: second}))
	if !slices.Equal(linked.TaskIDs, []int64{first, second}) || len(must(b.Documents(pid, DocumentFilter{TaskID: second}))) != 2 {
		t.Fatal("文档和任务应可多对多关联", linked)
	}
	if _, err := b.Document(other, d.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("不可跨项目读取", err)
	}
	must(b.ChangeDocument(pid, d.ID, DocumentChange{Action: "unlink", TaskID: first}))
	must(b.ChangeTask(pid, second, nil, true))
	if current := must(b.Document(pid, d.ID)); len(current.TaskIDs) != 0 || current.Version != 1 {
		t.Fatal("删除任务应解除关联，保留文档及版本", current)
	}
}
