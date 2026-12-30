package modhost

import (
	"context"
	"database/sql"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

// Service 绑定到单个看板实例。需要持久化、调用外部进程或提供管理页面的模块按需登记。
type Service struct {
	Register func(route, legacy Route)
	Read     func(projectID, defaultProfileID string, n bp.Node, in bp.Values) (any, error)
	Write    func(tx *sql.Tx, projectID, runID, kind string, in, out bp.Values) error
	Invoke   func(context.Context, *Action) (bp.Values, bp.Values, *bp.Diagnostic)
	Wait     func()
}

// Action 由宿主为每个长任务创建。Begin 在调用前持久化请求，Commit 与步骤结果一起提交。
type Action struct {
	ProjectID, ProjectDir, DefaultProfileID string
	Plan                                    *bp.Plan
	Node                                    bp.Node
	Definition                              *nm.Node
	Inputs                                  bp.Evaluation
	Begin                                   func(bp.Values) error
	Log                                     func(string)
	Commit                                  func(*sql.Tx) error
}
