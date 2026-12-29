package board

import (
	"reflect"
	"slices"
	"testing"
)

func TestReplayKeepsActiveArrivalsAndErrorSources(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	op, h := operationGraph(t, b, p.ID, "并行核对", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"fork","kind":"fork","config":{"outputs":["one","two","three"]}},
 {"id":"ask","kind":"ui.confirm"},{"id":"delay","kind":"delay","inputs":{"seconds":{"default":3600}}},
 {"id":"a","kind":"ui.show"},{"id":"b","kind":"ui.show"},{"id":"x","kind":"ui.show"},{"id":"y","kind":"ui.show"}],
 "edges":[
 {"kind":"exec","from":["e","next"],"to":["fork","in"]},
 {"kind":"exec","from":["fork","one"],"to":["ask","in"]},
 {"kind":"exec","from":["fork","two"],"to":["ask","in"]},
 {"kind":"exec","from":["fork","three"],"to":["delay","in"]}],
 "composites":[{"id":"pair","name":"组合","members":["a","y"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	waitRun(t, b, id, "waiting")
	// a 先后因 x、y 出错又成功，b 也因 y 出错。摘要可合并重复错误，分页仍应逐一可查。
	must(b.writer.Exec(`INSERT INTO steps(run_id,branch_id,node_id,input_port,phase,context_json,created_at,finished_at,error_json) VALUES
 (?1,'other','a','in','failed','{}',1,1,'{"nodeId":"x"}'),
 (?1,'other','a','in','failed','{}',2,2,'{"nodeId":"x"}'),
 (?1,'other','a','in','failed','{}',3,3,'{"nodeId":"y"}'),
 (?1,'other','b','in','failed','{}',4,4,'{"nodeId":"y"}'),
 (?1,'other','a','in','succeeded','{}',5,5,NULL)`, id))
	full := must(b.RunDetail(id))
	all := full["steps"].([]Step)
	summary := must(b.RunSummary(id))
	want := slices.Delete(slices.Clone(all), 5, 6)
	if len(all) != 10 || summary["stepCount"] != 10 || summary["errorCount"] != 4 || !reflect.DeepEqual(summary["canvasSteps"], want) {
		t.Fatal("动作、错误来源或未结束步骤有遗漏", summary)
	}
	if len(summary["branches"].([]object)) != 3 || len(full["branches"].([]object)) != 5 ||
		all[2].RequestID == "" || all[3].RequestID == "" || all[4].WakeAt == 0 {
		t.Fatal("应保留两个待回答步骤和一个定时唤醒步骤", summary)
	}
	must(b.Stop(id))
	g := must(b.Revision(h.ID, 1)).Graph
	g.Composites = nil
	must(b.SaveBlueprint(h.ID, 1, g))

	page := must(b.RunSteps(id, StepFilter{NodeID: "pair", Errors: true, Cursor: "after", StepID: all[6].ID, Limit: 2}))
	if !reflect.DeepEqual(page["items"], all[7:9]) || page["hasBefore"] != true || page["hasAfter"] != false {
		t.Fatal("旧组合内动作和错误来源重合时应只计一次", page)
	}
	page = must(b.RunSteps(id, StepFilter{NodeID: "x", Limit: 2}))
	if !reflect.DeepEqual(page["items"], all[5:7]) || page["hasBefore"] != false || page["hasAfter"] != false {
		t.Fatal("应可按来源查看全部重复错误", page)
	}
}
