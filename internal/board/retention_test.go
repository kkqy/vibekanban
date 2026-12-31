package board

import (
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestRetentionKeepsWholeChainsAndReferencedVersions(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	g := must(b.CreateBlueprint(p.ID, "保留历史", false, bp.Graph{Format: 1}))
	// v1 仅由过期执行引用，v2 仍有执行，v3 生效，v4 最近保存。
	for v := 2; v <= 4; v++ {
		must(b.writer.Exec(`INSERT INTO blueprint_versions SELECT blueprint_id,?,graph_json,catalog_json,1
			FROM blueprint_versions WHERE blueprint_id=? AND version=1`, v, g.ID))
	}
	must(b.writer.Exec("UPDATE blueprint_versions SET created_at=1 WHERE blueprint_id=?", g.ID))
	must(b.writer.Exec("UPDATE blueprints SET active_version=3,saved_version=4 WHERE id=?", g.ID))
	must(b.writer.Exec(`INSERT INTO sessions VALUES('keep',?,'{"agent":{"provider":"codex"}}',1,1)`, p.ID))
	card := must(must(b.writer.Exec(`INSERT INTO cards(project_id,title,content,status,position,created_at,updated_at)
		VALUES(?,'保留卡片','','todo',0,1,1)`, p.ID)).LastInsertId())
	must(b.writer.Exec("INSERT INTO task_sessions VALUES(?,'开发','keep')", card))
	for _, root := range []string{"old", "live", "recent"} {
		must(b.writer.Exec(`INSERT INTO trigger_events(id,project_id,kind,source,payload_json,created_at,root_id)
			VALUES(?,?,'task.added','user','{}',1,?)`, root, p.ID, root))
		version := 2
		if root == "old" {
			version = 1
		}
		must(b.writer.Exec(`INSERT INTO runs(id,event_id,blueprint_id,version,entry_id,status,checkpoint_json,created_at,finished_at)
			VALUES(?,?,?,?,'start','completed','{}',1,1)`, root, root, g.ID, version))
		must(b.writer.Exec("INSERT INTO run_tasks VALUES(?,?)", root, card))
		stepID := must(must(b.writer.Exec(`INSERT INTO steps(run_id,branch_id,node_id,input_port,phase,context_json,created_at,finished_at)
			VALUES(?,'a','start','in','succeeded','{}',1,1)`, root)).LastInsertId())
		must(b.writer.Exec("INSERT INTO interactions(id,step_id,state,prompt_json,created_at,answered_at) VALUES(?,?,'submitted','{}',1,1)", root, stepID))
		must(b.writer.Exec("INSERT INTO agent_call_state(step_id,session_ref,round) VALUES(?,'keep',1)", stepID))
		must(b.writer.Exec("INSERT INTO agent_call_events(step_id,round,kind,payload_json,created_at) VALUES(?,1,'message','{}',1)", stepID))
		logTime := int64(1)
		if root == "recent" {
			logTime = now()
		}
		must(b.writer.Exec("INSERT INTO run_logs(step_id,kind,message,created_at) VALUES(?,'progress','日志',?)", stepID, logTime))
		must(b.writer.Exec(`INSERT INTO trigger_events(id,project_id,kind,source,parent_run_id,parent_step_id,payload_json,created_at,root_id)
			VALUES(?,?,'task.changed','blueprint',?,?,'{}',1,?)`, root+"-child", p.ID, root, stepID, root))
	}
	must(b.writer.Exec(`INSERT INTO runs(id,event_id,blueprint_id,version,entry_id,status,checkpoint_json,created_at)
		VALUES('waiting','live-child',?,2,'ask','waiting','{}',1)`, g.ID))
	must(b.writer.Exec(`INSERT INTO runs(id,event_id,blueprint_id,version,entry_id,status,checkpoint_json,created_at,finished_at,retry_of)
		VALUES('retry','old',?,1,'start','completed','{}',1,1,'old')`, g.ID))
	want := HistoryCounts{Events: 2, Runs: 2, Steps: 1, Logs: 1, Interactions: 1, Versions: 1}
	stats := must(b.Storage(30))
	if stats.DatabaseBytes == 0 || stats.WALBytes == 0 || stats.Eligible != want {
		t.Fatal(stats)
	}
	if _, err := b.CleanHistory(0); err == nil {
		t.Fatal("不能按零天清理")
	}
	after := must(b.CleanHistory(30))
	if *after.Removed != want || after.Eligible != (HistoryCounts{}) || after.Records.Events != 4 ||
		after.Records.Runs != 3 || after.Records.Versions != stats.Records.Versions-1 {
		t.Fatal(after)
	}
	if len(must(b.Versions(g.ID))) != 3 || len(must(b.TaskDetail(card, true))["sessions"].([]object)) != 1 {
		t.Fatal("应保留使用中的版本、卡片和会话")
	}
	for _, table := range []string{"agent_call_events", "agent_call_state"} {
		var count int
		if err := b.db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 2 {
			t.Fatal(table, err, count)
		}
	}
	if *must(b.CleanHistory(30)).Removed != (HistoryCounts{}) {
		t.Fatal("不能重复清理")
	}
}

func TestRetentionOnOpen(t *testing.T) {
	dir := testDataDir(t, 1)
	open := func() *Board { return must(Open(t.Context(), dir, make(controlledRunner, 1))) }
	b := open()
	p := sampleProject(t, b)
	must(b.writer.Exec(`INSERT INTO trigger_events(id,project_id,kind,source,payload_json,created_at,root_id)
		VALUES('old',?,'task.added','user','{}',1,'old')`, p.ID))
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b = open()
	if must(b.Storage(0)).Records.Events != 1 {
		t.Fatal("默认关闭自动清理")
	}
	settings := b.Settings()
	settings.RetentionDays = 7
	must(b.SaveSettings(settings))
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b = open()
	defer b.Close()
	if must(b.Storage(7)).Records.Events != 0 {
		t.Fatal("启动时未清理无执行的过期事件")
	}
}
