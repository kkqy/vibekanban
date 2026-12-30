package board

import (
	"testing"

	"github.com/kkqy/vibekanban/internal/modules/agents/service"
)

func TestSettingsWakeQueueAndKeepActiveCall(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "并发调整", `{"format":1,"nodes":[
      {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
      {"id":"a","kind":"agent.call","inputs":{"prompt":{"default":"验证"}}}],
      "edges":[{"kind":"exec","from":["e","next"],"to":["a","in"]}]}`)
	must(b.Agents.SetKey("TEST_KEY", "first", false))
	r1 := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	first := runner.next(t)
	r2 := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	must(b.Agents.SetKey("TEST_KEY", "second", false))
	s := b.Settings()
	s.Concurrency = 2
	s.DefaultAgent = "codex"
	must(b.SaveSettings(s))
	second := runner.next(t)
	if b.ActiveAgents() != 2 || first.Keys["TEST_KEY"] != "first" || second.Keys["TEST_KEY"] != "second" || first.Agent != second.Agent {
		t.Fatal("应立即唤醒排队调用，保留运行中调用的密钥和现有项目的默认客户端")
	}
	first.summary("完成")
	second.summary("完成")
	waitRun(t, b, r1, "completed")
	waitRun(t, b, r2, "completed")
	created := must(b.SaveProject("", object{"name": "新项目", "path": t.TempDir()}))
	if must(service.LoadProfile(b.db, created.DefaultProfileID)).Value["provider"] != "codex" {
		t.Fatal("新项目未应用最新默认客户端")
	}
}
