package board

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestArtifactSourceMustBeProjectFile(t *testing.T) {
	b, _ := openBoard(t, 1)
	dir := t.TempDir()
	p := Project{Path: filepath.Join(dir, "项目")}
	if err := os.Mkdir(p.Path, 0700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "项目外.txt")
	if err := os.WriteFile(other, []byte("外部文件"), 0600); err != nil {
		t.Fatal(err)
	}
	paths := []string{".", "../项目外.txt", other}
	if err := os.Symlink(other, filepath.Join(p.Path, "链接")); err == nil {
		paths = append(paths, "链接")
	}
	for _, path := range paths {
		w := &work{project: p, ctx: t.Context(), inputs: bp.Evaluation{Values: object{"path": path, "name": "文件"}}}
		if _, err := b.copyArtifact(w); err == nil {
			t.Fatal("不能发布目录或项目外的文件", path)
		}
	}
}

func TestArtifactCommitAndHistoryCleanup(t *testing.T) {
	dir := testDataDir(t, 1)
	b := must(Open(t.Context(), dir, make(controlledRunner, 1)))
	defer b.Close()
	p := sampleProject(t, b)
	if err := os.Mkdir(filepath.Join(p.Path, "输出"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Path, "输出", "结果.txt"), []byte("原始内容"), 0644); err != nil {
		t.Fatal(err)
	}
	op, _ := operationGraph(t, b, p.ID, "发布文件", `{"format":1,"nodes":[
		{"id":"start","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
		{"id":"publish","kind":"artifact.publish","inputs":{"path":{"default":"输出/结果.txt"}}}],
		"edges":[{"kind":"exec","from":["start","next"],"to":["publish","in"]}]}`)
	run := waitRun(t, b, must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0], "completed")
	before := must(b.ProjectArtifacts(p.ID))
	if len(before) != 1 || before[0].HistoryCleared {
		t.Fatal("发布后应能查看执行记录", before)
	}
	must(b.writer.Exec("UPDATE trigger_events SET created_at=1 WHERE id=?", run.EventID))
	must(b.writer.Exec("UPDATE runs SET finished_at=1 WHERE id=?", run.ID))
	must(b.writer.Exec("UPDATE steps SET finished_at=1 WHERE run_id=?", run.ID))
	if must(b.CleanHistory(1)).Removed.Runs != 1 {
		t.Fatal("历史执行未被清理")
	}
	list := must(b.ProjectArtifacts(p.ID))
	if len(list) != 1 || !list[0].HistoryCleared || list[0].RunID != run.ID || list[0].Name != "结果.txt" || list[0].TaskIDs == nil {
		t.Fatal("清理历史后仍应能找到产物和来源", list)
	}
	artifact, file, err := b.OpenArtifact(before[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if !artifact.HistoryCleared || artifact.RunID != run.ID || string(must(io.ReadAll(file))) != "原始内容" {
		t.Fatal("清理历史后，原下载地址应保留来源编号和文件内容", artifact)
	}

	// 产物已登记，写回步骤时事务失败，步骤和文件都不能留下第二份引用。
	must(b.writer.Exec(`CREATE TRIGGER reject_publish BEFORE UPDATE ON steps
		WHEN NEW.node_id='publish' AND NEW.phase='succeeded' BEGIN SELECT RAISE(ABORT,'拒绝发布'); END`))
	failed := waitRun(t, b, must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0], "failed")
	var id string
	if err := b.db.QueryRow(`SELECT coalesce(json_extract(outputs_json,'$.artifact.id'),'')
		FROM steps WHERE run_id=? AND node_id='publish'`, failed.ID).Scan(&id); err != nil || id != "" || len(must(b.ProjectArtifacts(p.ID))) != 1 {
		t.Fatal("回滚后仍有产物引用", id, err)
	}
	t.Cleanup(func() {
		files := must(os.ReadDir(filepath.Join(dir, "artifacts")))
		if len(files) != 1 || files[0].Name() != list[0].ID {
			t.Fatal("回滚后遗留未登记的文件", files)
		}
	})
}
