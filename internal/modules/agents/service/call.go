package service

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
)

// 同一次节点调用的各轮共享会话、耗时和用量。只在最终结果确定后交付业务输出。
func (b *Agents) runCall(ctx context.Context, w *modhost.Action, req agent.Request, session Session, outputs []bp.Field, record object, timeout time.Duration) (object, object, *bp.Diagnostic) {
	n := w.Node
	state := modhost.Continuation{Session: session.ID, Usage: map[string]int64{}, TimeoutNS: int64(timeout)}
	reason := "start"
	if w.Resume != nil {
		state = *w.Resume
		reason = "answer"
		if state.WakeAt != 0 {
			reason = "quota"
		}
		state.Question = ""
		state.Prompt = ""
		state.WakeAt = 0
	}
	// 只把经确认的会话交给续接步骤。首次提问也必须保存绑定。
	bind := func() {
		w.Commit = func(tx *sql.Tx) error { return session.Save(tx, w.Project.ID, time.Now().UnixMilli()) }
	}
	previous, _ := record["reported"].(object)
	reported := object{}
	if previous["model"] != nil {
		reported["model"] = previous["model"]
	}
	record["reported"] = reported
	usage, usageCalls, duration := state.Usage, state.UsageCalls, time.Duration(state.DurationNS)
	if len(usage) > 0 {
		reported["usage"] = usage
		if usageCalls > 0 {
			reported["usageCalls"] = usageCalls
		}
	}
	corrections := state.Corrections
	for {
		state.Round++
		reported["corrections"] = corrections
		native := req.SessionID
		req.Event = func(kind string, data object) {
			if kind == "session" {
				id := bp.Text(data["nativeId"])
				if id == "" || req.SessionID != "" && id != req.SessionID {
					return
				}
				native = id
				data = object{"available": true}
			}
			w.Event(state.Round, session.ID, kind, data)
		}
		roundCtx, cancel := context.WithCancelCause(ctx)
		if req.Interactive {
			req.Control = make(chan agent.Input)
		}
		// 新一轮启动时计入调用次数，耗时和用量只累计已返回的轮次。
		reported["calls"], reported["durationMs"] = state.Round, duration.Milliseconds()
		delete(reported, "status")
		if err := w.Round(roundCtx, cancel, req.Control, reported); err != nil {
			cancel(err)
			reported["status"] = "failed"
			return nil, record, &bp.Diagnostic{Code: "call_failed", NodeID: n.ID, Message: err.Error()}
		}
		req.Event("round_started", object{"reason": reason, "text": req.Prompt, "resumable": native != ""})
		start := time.Now()
		result, err := b.Runner.Run(roundCtx, req)
		extra, interrupted := context.Cause(roundCtx).(modhost.Supplement)
		cancel(nil)
		duration += time.Since(start)
		reported["status"] = "failed"
		reported["durationMs"] = duration.Milliseconds()
		if result.Model != "" {
			reported["model"] = result.Model
		}
		if len(result.Usage) > 0 {
			if _, ok := result.Usage["totalTokens"]; ok {
				usageCalls++
				reported["usageCalls"] = usageCalls
			}
			for name, count := range result.Usage {
				usage[name] += count
			}
			reported["usage"] = usage
		}
		state.Corrections = corrections
		state.UsageCalls = usageCalls
		state.DurationNS = int64(duration)
		if interrupted && native != "" && ctx.Err() == nil {
			session.NativeID = native
			bind()
			req.SessionID = native
			req.Prompt = "用户中止了上一轮并补充要求：" + string(extra) + "。请先核对已有修改，再继续工作。"
			reason = "supplement"
			req.Event("supplement", object{"text": string(extra)})
			continue
		}
		if result.Text != "" {
			req.Event("reply", object{"text": result.Text})
		}
		if err = cmp.Or(ctx.Err(), err); err != nil {
			if errors.Is(err, agent.ErrDisconnected) {
				return nil, record, &bp.Diagnostic{Code: "interrupted", NodeID: n.ID, Message: err.Error() + "。请核对外部结果后决定是否重试"}
			}
			if result.Limit != "" && ctx.Err() == nil {
				message := "客户端报告可用额度已耗尽"
				if result.Limit == "rate" {
					message = "客户端报告临时限流"
				}
				reported["limit"], reported["resetsAt"] = result.Limit, result.ResetsAt
				req.Event("limit", object{"text": message, "limit": result.Limit, "resetsAt": result.ResetsAt})
				out := object{"raw": result.Text}
				if result.SessionID != "" {
					session.NativeID = result.SessionID
					bind()
					out["session"] = object{"id": session.ID}
					switch w.Inputs.Values["onLimit"] {
					case "wait":
						if reset := time.Unix(result.ResetsAt, 0); result.ResetsAt > 0 && reset.After(time.Now()) {
							state.WakeAt = reset.UnixMilli()
							state.Prompt = "服务限制已到恢复时间。请核对现状，继续完成原任务。"
							w.WaitFor = &state
							reported["status"] = "waiting"
							return nil, record, nil
						}
						message += "，客户端未提供可用的恢复时间"
					case "ask":
						state.Question = message + "。准备好后请填写继续要求，也可以结束本次调用。"
						w.WaitFor = &state
						reported["status"] = "waiting"
						return nil, record, nil
					}
				} else {
					message += "，当前会话不可续接"
				}
				return out, record, &bp.Diagnostic{Code: "agent_" + result.Limit, NodeID: n.ID, Message: message + "。" + err.Error()}
			}
			if native != "" && ctx.Err() != nil {
				session.NativeID = native
				bind()
			}
			reason := err.Error()
			if errors.Is(err, context.DeadlineExceeded) {
				reason = "调用超过时限 " + timeout.String()
			}
			out := object{"raw": result.Text}
			if corrections > 0 {
				// 修正报错时沿用上一轮确认的会话，不采纳本轮可能返回的替代标识。
				out["session"] = object{"id": session.ID}
			}
			return out, record, &bp.Diagnostic{Code: "agent_failed", NodeID: n.ID, Message: reason}
		}
		out, summary, d := parseReply(w.Plan.Catalog, n.ID, outputs, result.Text, w.Inputs.Values["allowQuestions"] == true)
		if result.SessionID != "" {
			session.NativeID = result.SessionID
			bind()
			out["session"] = object{"id": session.ID}
		}
		switch {
		case d == nil:
			reported["status"] = "completed"
			if summary != "" {
				reported["summary"] = summary
			}
		case d.Code == "agent_question":
			if result.SessionID == "" {
				d.Code = "agent_blocked"
				d.Message += "。客户端未提供可续接的会话"
				reported["status"] = "blocked"
				break
			}
			state.Question = d.Message
			w.WaitFor = &state
			reported["status"] = "waiting"
			if summary != "" {
				reported["summary"] = summary
			}
			return nil, record, nil
		case d.Code == "agent_blocked":
			reported["status"] = "blocked"
		case d.Code == "output_format" || d.Code == "output_type":
			if result.SessionID == "" {
				d.Message += "。客户端未提供可续接的会话，无法自动修正"
				break
			}
			if corrections >= 2 {
				d.Message = fmt.Sprintf("自动修正 %d 次后仍未得到有效结果。%s", corrections, d.Message)
				break
			}
			corrections++
			req.Log(fmt.Sprintf("第 %d 次自动修正。%s", corrections, d.Message))
			reason = "correction"
			req.SessionID = result.SessionID
			req.Prompt = "上一轮回复未通过检查。" + d.Message + "。请根据已有进度完成剩余工作，不要重复已执行的操作，按要求返回最终结果。"
			continue
		}
		return out, record, d
	}
}
