package board

import (
	"cmp"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

var ErrOperationUnavailable = errors.New("操作暂不可用，请检查已启用的蓝图入口和返回节点")
var operationKey = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$`)

type AccessSettings struct {
	Enabled     bool     `json:"enabled"`
	Key         string   `json:"key"`
	AppIDs      []string `json:"appIds"`
	BlueprintID string   `json:"blueprintId"`
	EntryID     string   `json:"entryId"`
}

type OperationEntry struct {
	BlueprintID   string `json:"blueprintId"`
	BlueprintName string `json:"blueprintName"`
	EntryID       string `json:"entryId"`
	EntryName     string `json:"entryName"`
	Version       int    `json:"version"`
}

type OperationAccess struct {
	AccessSettings
	Version   int              `json:"version"`
	Available bool             `json:"available"`
	Problem   string           `json:"problem,omitempty"`
	Entries   []OperationEntry `json:"entries"`
	Schema    OperationSchema  `json:"schema"`
	Example   CallInput        `json:"example"`
}

// 同一操作可以有多个监听者，只有指定的事件入口负责提交调用结果。
func hasReply(p *bp.Plan, entry, opID string) bool {
	pending := []string{entry}
	seen := map[string]bool{}
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		n := p.Nodes[id]
		if n.Kind == "call.return" && n.Str("operationId") == opID || n.Kind == "call.error" {
			return true
		}
		for port := range p.Layout[id].ExecPorts("out") {
			if dest, ok := p.Next[bp.Endpoint{id, port.ID}]; ok {
				pending = append(pending, dest[0])
			}
		}
	}
	return false
}

func readAccess(q queryer, id string) (AccessSettings, error) {
	var s AccessSettings
	err := q.QueryRow(`SELECT enabled,coalesce(api_key,''),blueprint_id,entry_id FROM operation_access WHERE operation_id=?`, id).Scan(&s.Enabled, &s.Key, &s.BlueprintID, &s.EntryID)
	if errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	return s, err
}

func (b *Board) OperationAccess(id string) (OperationAccess, error) {
	tx, err := b.db.Begin()
	if err != nil {
		return OperationAccess{}, err
	}
	defer tx.Rollback()
	s, err := readAccess(tx, id)
	if err != nil {
		return OperationAccess{}, err
	}
	s.AppIDs, err = collect(tx, "SELECT app_id FROM operation_grants WHERE operation_id=? ORDER BY app_id", func(row scanner) (string, error) {
		var v string
		err := row.Scan(&v)
		return v, err
	}, id)
	if err != nil {
		return OperationAccess{}, err
	}
	return b.describeAccess(tx, id, s)
}

func (b *Board) describeAccess(q queryer, id string, s AccessSettings) (OperationAccess, error) {
	a := OperationAccess{AccessSettings: s, Version: 1, Entries: []OperationEntry{}}
	var pid string
	if err := q.QueryRow("SELECT project_id FROM operations WHERE id=? AND target='project'", id).Scan(&pid); err != nil {
		return a, err
	}
	c, err := catalog(q, pid)
	if err != nil {
		return a, err
	}
	op, _ := c.Operation(id)
	plans, err := b.listeners(q, pid)
	if err != nil {
		return a, err
	}
	selected := false
	for _, l := range plans {
		entries := l.plan.Entries["operation:"+id]
		if len(entries) == 0 {
			continue
		}
		var name string
		if err := q.QueryRow("SELECT name FROM blueprints WHERE id=?", l.id).Scan(&name); err != nil {
			return a, err
		}
		for _, entry := range entries {
			n := l.plan.Nodes[entry]
			a.Entries = append(a.Entries, OperationEntry{l.id, name, entry, cmp.Or(n.Label, l.plan.Label(entry)), l.version})
			if l.id == s.BlueprintID && entry == s.EntryID {
				selected = true
				c = l.plan.Catalog
				op, _ = c.Operation(id)
				if !hasReply(l.plan, entry, id) {
					a.Problem = "请从所选入口连接「返回操作结果」或「返回操作错误」节点"
				}
			}
		}
	}
	if !selected && s.Enabled {
		a.Problem = "请选择已启用蓝图中的有效入口"
	}
	a.Schema, a.Example, err = operationSchema(c, op, s.Key)
	if err != nil {
		a.Problem = err.Error()
	}
	a.Available = s.Enabled && a.Problem == ""
	return a, nil
}

func (b *Board) SaveOperationAccess(id string, s AccessSettings) (OperationAccess, error) {
	s.Key = strings.TrimSpace(s.Key)
	if (s.Enabled || s.Key != "") && !operationKey.MatchString(s.Key) {
		return OperationAccess{}, errors.New("接口标识需要以英文字母或数字开头，仅可使用英文字母、数字、下划线和连字符，最多 80 个字符")
	}
	if s.AppIDs == nil {
		s.AppIDs = []string{}
	}
	var out OperationAccess
	err := b.update(func(tx *sql.Tx) error {
		var err error
		out, err = b.describeAccess(tx, id, s)
		if err != nil {
			return err
		}
		if s.Enabled && !out.Available {
			return errors.New(out.Problem)
		}
		var used bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM operation_access WHERE api_key=? AND operation_id<>?)", s.Key, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return errors.New("接口标识已被其他操作使用")
		}
		if _, err = tx.Exec(`INSERT INTO operation_access(operation_id,api_key,enabled,blueprint_id,entry_id)
          VALUES(?,?,?,?,?) ON CONFLICT(operation_id) DO UPDATE SET api_key=excluded.api_key,enabled=excluded.enabled,blueprint_id=excluded.blueprint_id,entry_id=excluded.entry_id`, id, optional(s.Key), s.Enabled, s.BlueprintID, s.EntryID); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM operation_grants WHERE operation_id=?", id); err != nil {
			return err
		}
		for _, app := range s.AppIDs {
			if _, err = tx.Exec("INSERT INTO operation_grants(operation_id,app_id) VALUES(?,?)", id, app); err != nil {
				return errors.New("请检查授权应用是否有效或重复")
			}
		}
		return nil
	})
	return out, err
}

// 对外始终读取实际生效的版本。保存后等待切换的版本不会提前改变接口。
type operationEndpoint struct {
	pid, key, blueprint, entry string
	version                    int
	op                         bp.Operation
	catalog                    bp.Catalog
}

func grantID(q queryer, appID, key string) (string, error) {
	var id string
	err := q.QueryRow(`SELECT a.operation_id FROM operation_access a JOIN operation_grants g ON g.operation_id=a.operation_id
        JOIN external_apps app ON app.id=g.app_id WHERE a.api_key=? AND a.enabled=1 AND g.app_id=? AND app.enabled=1`, key, appID).Scan(&id)
	return id, err
}

func (b *Board) endpoint(q queryer, id string) (operationEndpoint, error) {
	var target operationEndpoint
	err := q.QueryRow(`SELECT o.project_id,a.api_key,a.blueprint_id,a.entry_id,b.active_version FROM operation_access a
        JOIN operations o ON o.id=a.operation_id JOIN blueprints b ON b.id=a.blueprint_id AND b.project_id=o.project_id
        WHERE a.operation_id=? AND o.target='project' AND a.enabled=1 AND b.enabled=1`, id).
		Scan(&target.pid, &target.key, &target.blueprint, &target.entry, &target.version)
	if errors.Is(err, sql.ErrNoRows) {
		return target, ErrOperationUnavailable
	}
	if err != nil {
		return target, err
	}
	p, err := b.plan(q, target.blueprint, target.version)
	if err != nil {
		return target, err
	}
	if slices.ContainsFunc(p.Modules, b.unavailableModule()) ||
		!slices.Contains(p.Entries["operation:"+id], target.entry) || !hasReply(p, target.entry, id) {
		return target, ErrOperationUnavailable
	}
	target.catalog = p.Catalog
	target.op, _ = p.Catalog.Operation(id)
	return target, nil
}

func (b *Board) ExternalOperation(appID, key string) (OperationSchema, error) {
	id, err := grantID(b.db, appID, key)
	if err != nil {
		return OperationSchema{}, err
	}
	target, err := b.endpoint(b.db, id)
	if err != nil {
		return OperationSchema{}, err
	}
	schema, _, err := operationSchema(target.catalog, target.op, target.key)
	if err != nil {
		return OperationSchema{}, fmt.Errorf("%w，%v", ErrOperationUnavailable, err)
	}
	return schema, nil
}

func (b *Board) ExternalOperations(appID string) ([]OperationSchema, error) {
	allowed, err := appOperations(b.db, appID)
	if err != nil {
		return nil, err
	}
	list := []OperationSchema{}
	for _, granted := range allowed {
		s, err := b.ExternalOperation(appID, granted.Key)
		if errors.Is(err, ErrOperationUnavailable) {
			continue
		}
		if err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, nil
}
