package modhost

import (
	"context"
	"database/sql"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules/command"
	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

// Project 是本次取参使用的项目快照。
type Project struct {
	Commands         []command.Spec `json:"commands"`
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	Path             string         `json:"path"`
	Description      string         `json:"description"`
	Concurrency      int            `json:"concurrency"`
	DefaultProfileID string         `json:"defaultProfileId,omitempty"`
}

// Mutation 与步骤共用事务，业务节点可指定后继出口并给出诊断。
type Mutation struct {
	ProjectID, RunID, Kind string
	StepID                 int64
	Inputs, Outputs        bp.Values
	Exit                   string
	Diagnostic             *bp.Diagnostic
}

// Service 绑定到单个看板实例。需要持久化、调用外部进程或提供管理页面的模块按需登记。
type Service struct {
	Register func(route, legacy Route)
	Read     func(ctx context.Context, p Project, n bp.Node, in bp.Values) (any, error)
	Write    func(tx *sql.Tx, w *Mutation) error
	Invoke   func(context.Context, *Action) (bp.Values, bp.Values, *bp.Diagnostic)
	Wait     func()
}

// Continuation 保存进程退出后再次进入同一节点所需的会话、用量和时限。
type Continuation struct {
	Session     string
	Round       int
	Corrections int
	TimeoutNS   int64
	DurationNS  int64
	Usage       map[string]int64
	UsageCalls  int
	Prompt      string
	Question    string
	WakeAt      int64
}

type Supplement string

func (s Supplement) Error() string { return string(s) }

// Action 由宿主为每个长任务创建。Begin 在调用前持久化请求，Commit 与步骤结果一起提交。
type Action struct {
	Round      func(context.Context, context.CancelCauseFunc, chan agent.Input, bp.Values) error
	StepID     int64
	Resume     *Continuation
	WaitFor    *Continuation
	Event      func(round int, session, kind string, data bp.Values)
	Project    Project
	Timeout    time.Duration
	Exit       string
	Plan       *bp.Plan
	Node       bp.Node
	Definition *nm.Node
	Inputs     bp.Evaluation
	Begin      func(bp.Values) error
	Log        func(string)
	Commit     func(*sql.Tx) error
}
