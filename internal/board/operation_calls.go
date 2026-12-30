package board

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type CallReceipt struct {
	CallID string `json:"callId"`
	Status string `json:"status"`
}

type callOrigin struct {
	source, appID, appName, externalID string
	idempotencyKey                     string
	hash                               []byte
	blueprint, entry                   string
}

var (
	ErrIdempotencyConflict = errors.New("相同幂等键已用于另一个请求")
	ErrCallInput           = errors.New("请检查操作参数")
)

// 试调和外部调用共用参数转换、事件分发和结果选择。一次写事务内完成去重和入队。
func (b *Board) StartCall(app *ExternalApp, key, idempotencyKey string, input CallInput) (CallReceipt, error) {
	var response CallReceipt
	var pid string
	err := b.updateProject(&pid, func(tx *sql.Tx) error {
		id := key
		origin := callOrigin{source: "test", externalID: input.ExternalID}
		if app != nil {
			var err error
			id, err = grantID(tx, app.ID, key)
			if err != nil {
				return err
			}
			origin.source, origin.appID, origin.appName = "external", app.ID, app.Name
			if idempotencyKey != "" {
				origin.idempotencyKey = idempotencyKey
				digest := sha256.Sum256([]byte(encode(input)))
				origin.hash = digest[:]
				var prev []byte
				err := tx.QueryRow(`SELECT event_id,request_hash FROM operation_calls
                 WHERE app_id=? AND operation_id=? AND idempotency_key=?`, app.ID, id, idempotencyKey).Scan(&response.CallID, &prev)
				if err == nil {
					if !bytes.Equal(prev, digest[:]) {
						return ErrIdempotencyConflict
					}
					record, err := scanCall(tx.QueryRow(callListSQL+" WHERE c.event_id=?", response.CallID))
					response.Status, pid = record.Status, record.ProjectID
					return err
				}
				if !errors.Is(err, sql.ErrNoRows) {
					return err
				}
			}
		}
		target, err := b.endpoint(tx, id)
		if err != nil {
			return err
		}
		pid = target.pid
		origin.blueprint, origin.entry = target.blueprint, target.entry
		values, err := operationArgs(target.catalog, target.op, input.Args)
		if err != nil {
			if errors.Is(err, ErrOperationUnavailable) {
				return err
			}
			return fmt.Errorf("%w，%v", ErrCallInput, err)
		}
		d, err := b.emit(tx, pid, target.catalog, target.op, TriggerInput{Args: values}, Origin{}, origin)
		if err != nil {
			return err
		}
		response = CallReceipt{CallID: d.CallID, Status: "queued"}
		return nil
	})
	return response, err
}

// 按入口挑选答复者，不能依赖多个监听者的遍历顺序。
// 未开放的普通操作沿用原来的事件语义，只有带返回值或答复节点时才跟踪调用。
func (b *Board) trackCall(tx *sql.Tx, pid string, op bp.Operation, d Dispatch, origin callOrigin) (string, error) {
	external := origin.blueprint != ""
	if !external {
		if len(d.RunIDs) == 0 {
			return "", nil
		}
		s, err := readAccess(tx, op.ID)
		if err != nil {
			return "", err
		}
		if s.BlueprintID != "" {
			origin.blueprint, origin.entry = s.BlueprintID, s.EntryID
		}
	}
	var selected Run
	runs, err := collect(tx, `SELECT id,blueprint_id,version,entry_id FROM runs WHERE event_id=?`, func(s scanner) (Run, error) {
		var r Run
		err := s.Scan(&r.ID, &r.BlueprintID, &r.Version, &r.EntryID)
		return r, err
	}, d.EventID)
	if err != nil {
		return "", err
	}
	for _, r := range runs {
		if origin.blueprint != "" {
			if r.BlueprintID == origin.blueprint && r.EntryID == origin.entry {
				selected = r
				break
			}
			continue
		}
		plan, err := b.plan(tx, r.BlueprintID, r.Version)
		if err != nil {
			return "", err
		}
		if hasReply(plan, r.EntryID, op.ID) || len(op.Outputs) > 0 && len(runs) == 1 {
			if selected.ID != "" {
				return "", errors.New("多个入口可以返回操作结果，请只保留一个负责答复的入口")
			}
			selected = r
		}
	}
	if selected.ID == "" {
		if external {
			return "", ErrOperationUnavailable
		}
		return "", nil
	}
	ts := now()
	_, err = tx.Exec(`INSERT INTO operation_calls(event_id,run_id,project_id,operation_id,operation_name,blueprint_id,version,
       source,app_id,app_name,external_id,idempotency_key,request_hash,created_at,updated_at)
       VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		d.EventID, selected.ID, pid, op.ID, op.Name, selected.BlueprintID, selected.Version,
		origin.source, optional(origin.appID), origin.appName, origin.externalID, optional(origin.idempotencyKey), origin.hash, ts, ts)
	return d.EventID, err
}

func (b *Board) callInfo(eventID string) (object, error) {
	var id, source, appID, appName, externalID string
	err := b.db.QueryRow(`SELECT coalesce(c.event_id,''),coalesce(c.source,e.source),coalesce(c.app_id,''),
       coalesce(c.app_name,''),coalesce(c.external_id,'') FROM trigger_events e
       LEFT JOIN operation_calls c ON c.event_id=e.id WHERE e.id=?`, eventID).Scan(&id, &source, &appID, &appName, &externalID)
	return object{"callId": id, "source": source, "appId": appID, "appName": appName, "externalId": externalID}, err
}

func callAction(tx *sql.Tx, r *Run, p *bp.Plan, n bp.Node, in object) error {
	var opID string
	err := tx.QueryRow(`SELECT operation_id FROM operation_calls WHERE run_id=? AND finished_status IS NULL
       AND result_json IS NULL AND error_json IS NULL`, r.ID).Scan(&opID)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("当前入口没有待答复的调用，或已返回结果")
	}
	if err != nil {
		return err
	}
	switch n.Kind {
	case "call.progress":
		percent, ok := in["percent"].(float64)
		if !ok || percent < 0 || percent > 100 {
			return errors.New("进度应在 0 到 100 之间")
		}
		_, err = tx.Exec("UPDATE operation_calls SET progress_json=?,updated_at=? WHERE run_id=?", encode(CallProgress{int(percent), bp.Text(in["message"])}), now(), r.ID)
		return err
	case "call.error":
		problem := CallError{strings.TrimSpace(bp.Text(in["code"])), strings.TrimSpace(bp.Text(in["message"]))}
		if problem.Code == "" || problem.Message == "" {
			return errors.New("请提供错误代码和说明")
		}
		_, err = tx.Exec("UPDATE operation_calls SET error_json=?,updated_at=? WHERE run_id=?", encode(problem), now(), r.ID)
		return err
	}
	op, ok := p.Catalog.Operation(opID)
	if !ok || n.Str("operationId") != opID {
		return errors.New("返回节点与当前操作不匹配")
	}
	result := object{}
	files := []CallFile{}
	added := map[string]bool{}
	addFile := func(id string) error {
		if added[id] {
			return nil
		}
		a, err := artifactByID(tx, id)
		if err != nil || a.ProjectID != r.ProjectID || a.RunID != r.ID {
			return errors.New("只能返回本次执行发布的产物")
		}
		added[id] = true
		files = append(files, CallFile{ID: a.ID, Name: a.Name, Size: a.Size, SHA256: a.SHA256})
		return nil
	}
	for _, f := range op.Outputs {
		if issue := p.Catalog.Check(f.Type, in[f.ID], f.Name); issue != nil {
			return issue
		}
		v, err := mapAPIValue(p.Catalog, f.Type, in[f.ID], false, addFile)
		if err != nil {
			return fmt.Errorf("返回值 %s %w", f.Name, err)
		}
		result[f.ExternalKey()] = v
	}
	_, err = tx.Exec("UPDATE operation_calls SET result_json=?,files_json=?,updated_at=? WHERE run_id=?", encode(result), encode(files), now(), r.ID)
	return err
}

// 先等负责答复的执行整体退出。其他分支的未处理错误优先于已经写入的结果。
func finishCall(tx *sql.Tx, r *Run) error {
	_, err := tx.Exec(`UPDATE operation_calls SET finished_status=?,updated_at=?,
       task_ids_json=(SELECT json_group_array(task_id) FROM run_tasks WHERE run_id=?)
       WHERE run_id=? AND finished_status IS NULL`, r.Status, now(), r.ID, r.ID)
	return err
}

type CallProgress struct {
	Percent int    `json:"percent"`
	Message string `json:"message"`
}

type CallError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type CallFile struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	DownloadURL string `json:"downloadUrl,omitempty"`
}

type PublicCall struct {
	CallReceipt
	ExternalID string        `json:"externalId,omitempty"`
	Progress   *CallProgress `json:"progress,omitempty"`
	Result     object        `json:"result,omitzero"`
	Files      []CallFile    `json:"files,omitzero"`
	Error      *CallError    `json:"error,omitempty"`
}

type OperationCall struct {
	PublicCall
	ProjectID      string  `json:"projectId"`
	OperationID    string  `json:"operationId"`
	OperationName  string  `json:"operationName"`
	EventID        string  `json:"eventId"`
	RunID          string  `json:"runId"`
	BlueprintID    string  `json:"blueprintId"`
	Version        int     `json:"version"`
	Source         string  `json:"source"`
	AppID          string  `json:"appId,omitempty"`
	AppName        string  `json:"appName,omitempty"`
	TaskIDs        []int64 `json:"taskIds,omitzero"`
	HistoryCleared bool    `json:"historyCleared,omitzero"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

const callColumns = `SELECT c.event_id,c.run_id,c.project_id,c.operation_id,c.operation_name,c.blueprint_id,c.version,
    c.source,coalesce(c.app_id,''),c.app_name,c.external_id,c.created_at,c.updated_at,c.progress_json,c.error_json,
    coalesce(c.finished_status,r.status),c.result_json IS NOT NULL,r.id IS NULL,`
const callFrom = ` FROM operation_calls c LEFT JOIN runs r ON r.id=c.run_id`
const callListSQL = callColumns + "NULL,NULL,NULL" + callFrom
const callSQL = callColumns + `c.result_json,c.files_json,coalesce(c.task_ids_json,
    (SELECT json_group_array(task_id) FROM run_tasks WHERE run_id=c.run_id))` + callFrom

func scanCall(s scanner) (OperationCall, error) {
	var c OperationCall
	var created, updated int64
	var progress, problem, result, files, tasks []byte
	var hasResult bool
	if err := s.Scan(&c.EventID, &c.RunID, &c.ProjectID, &c.OperationID, &c.OperationName, &c.BlueprintID, &c.Version,
		&c.Source, &c.AppID, &c.AppName, &c.ExternalID, &created, &updated, &progress, &problem, &c.Status, &hasResult, &c.HistoryCleared, &result, &files, &tasks); err != nil {
		return c, err
	}
	c.CallID, c.CreatedAt, c.UpdatedAt = c.EventID, stamp(created), stamp(updated)
	if progress != nil {
		if err := json.Unmarshal(progress, &c.Progress); err != nil {
			return c, err
		}
	}
	if tasks != nil {
		c.Files = []CallFile{}
		if err := json.Unmarshal(tasks, &c.TaskIDs); err != nil {
			return c, err
		}
	}
	switch c.Status {
	case "stopped":
		c.Status = "cancelled"
	case "failed":
		c.Error = &CallError{"execution_failed", "蓝图执行失败"}
	case "completed":
		switch {
		case problem != nil:
			c.Status = "failed"
			if err := json.Unmarshal(problem, &c.Error); err != nil {
				return c, err
			}
		case !hasResult:
			c.Status = "failed"
			c.Error = &CallError{"missing_result", "蓝图没有返回操作结果"}
		default:
			c.Status = "succeeded"
			if result != nil {
				if err := json.Unmarshal(result, &c.Result); err != nil {
					return c, err
				}
				if err := json.Unmarshal(files, &c.Files); err != nil {
					return c, err
				}
			}
		}
	}
	return c, nil
}

func (b *Board) ProjectCalls(pid, opID string) ([]OperationCall, error) {
	stmt, args := callListSQL+" WHERE c.project_id=?", []any{pid}
	if opID != "" {
		stmt += " AND c.operation_id=?"
		args = append(args, opID)
	}
	return collect(b.db, stmt+" ORDER BY c.created_at DESC,c.event_id DESC", scanCall, args...)
}

func (b *Board) OperationCall(id string) (OperationCall, error) {
	record, err := scanCall(b.db.QueryRow(callSQL+" WHERE c.event_id=?", id))
	for i, file := range record.Files {
		record.Files[i].DownloadURL = "/api/v1/artifacts/" + file.ID + "/download"
	}
	return record, err
}

func (b *Board) AppCall(appID, id string) (PublicCall, error) {
	record, err := scanCall(b.db.QueryRow(callSQL+` JOIN operation_grants g ON g.operation_id=c.operation_id AND g.app_id=c.app_id
        JOIN operation_access a ON a.operation_id=c.operation_id WHERE c.event_id=? AND c.app_id=? AND a.enabled=1`, id, appID))
	for i, file := range record.Files {
		record.Files[i].DownloadURL = "/api/open/v1/calls/" + record.CallID + "/files/" + file.ID
	}
	return record.PublicCall, err
}
