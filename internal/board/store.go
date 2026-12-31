package board

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/kkqy/vibekanban/internal/modules/agents"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
	"github.com/kkqy/vibekanban/internal/modules/command"
	commands "github.com/kkqy/vibekanban/internal/modules/command/service"
	"github.com/kkqy/vibekanban/internal/modules/document"
	"github.com/kkqy/vibekanban/internal/modules/filesystem"
	files "github.com/kkqy/vibekanban/internal/modules/filesystem/service"
	_ "modernc.org/sqlite"
)

type Runner = service.Runner

type Board struct {
	documentServiceStore
	Agents   *service.Agents
	services map[string]modhost.Service
	dataDir  string
	settings atomic.Pointer[Settings]
	modules  atomic.Pointer[moduleSettings]

	db     *sql.DB // 只读查询
	writer *sql.DB // 迁移和运行期写入共用单连接
	legacy bool

	ctx              context.Context
	cancel           context.CancelFunc
	wg               sync.WaitGroup
	mu               sync.Mutex
	changed          chan struct{}
	views            map[*ViewChanges]struct{}
	wake             chan struct{}
	active           map[int64]runningCall
	creatingProjects map[string]string // 创建完成前占用的目录和项目名，由 mu 保护。
	definitions      sync.Mutex        // 编辑定义先取此锁，再进入写事务。普通看板操作只取 mu。
	plans            planCache
}

type runningCall struct {
	round           context.Context
	interrupt       context.CancelCauseFunc
	control         chan agent.Input
	resumable, live bool
	projectID       string
	runID           string
	agent           bool
	calling         bool
	ending          bool
	cancel          context.CancelFunc
	session         string
	wait            chan struct{}
}

type queryer = modhost.Queryer
type scanner = modhost.Scanner
type object = bp.Values

var ErrMissing = modhost.ErrMissing
var ErrConflict = modhost.ErrConflict

func Open(parent context.Context, dataDir string, runner Runner) (*Board, error) {
	settings, err := loadSettings(dataDir)
	if err != nil {
		return nil, err
	}
	modules, err := loadModuleSettings(dataDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dataDir, ".tmp"), 0755); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(filepath.Join(dataDir, "board.db"))
	if err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "_pragma=foreign_keys(1)"}
	if uri.Path[0] != '/' {
		uri.Path = "/" + uri.Path // SQLite 文件 URI 中的 Windows 盘符写作 /C:/。
	}
	writer, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	writer.SetMaxOpenConns(1)
	ctx, cancel := context.WithCancel(parent)
	b := &Board{
		dataDir: dataDir, writer: writer, ctx: ctx, cancel: cancel,
		changed: make(chan struct{}), views: make(map[*ViewChanges]struct{}), wake: make(chan struct{}, 1),
		active: map[int64]runningCall{}, creatingProjects: map[string]string{},
	}
	b.settings.Store(&settings)
	b.modules.Store(&modules)
	uri.RawQuery += "&mode=ro"
	b.db, err = sql.Open("sqlite", uri.String())
	if err != nil {
		cancel()
		writer.Close()
		return nil, err
	}
	if err = b.openServices(runner); err == nil {
		err = b.migrate()
	}
	if err == nil {
		err = b.update(b.recoverRuns)
	}
	if err != nil {
		b.Close()
		return nil, err
	}
	b.db.SetMaxOpenConns(4)
	b.db.SetMaxIdleConns(4)
	b.autoCleanHistory()
	b.wg.Go(func() {
		daily := time.Tick(24 * time.Hour)
		for {
			select {
			case <-b.ctx.Done():
				return
			case <-daily:
				b.autoCleanHistory()
			}
		}
	})
	b.wg.Go(b.schedule)
	return b, nil
}

func (b *Board) openServices(runner Runner) error {
	var err error
	b.Agents, err = service.Open(b.ctx, service.Host{
		DB: b.db, DataDir: b.dataDir, Runner: runner, Update: b.update, SaveJSON: b.saveJSON,
		ImportDir: func() string { return b.settings.Load().ImportDir },
		Timeout:   func() time.Duration { return b.settings.Load().limit },
		Notify: func(installation bool) {
			b.mu.Lock()
			defer b.mu.Unlock()
			if installation {
				b.notifyViews(viewChange{installation: true})
			} else {
				b.notify(viewChange{global: true})
			}
		},
	})
	if err != nil {
		return err
	}
	b.services = map[string]modhost.Service{
		agents.ID:     b.Agents.Bindings(),
		filesystem.ID: files.Bindings(),
		command.ID:    commands.Bindings(),
		document.ID:   b.documentService(),
	}
	return nil
}

func (b *Board) Close() error {
	b.cancel()
	b.wg.Wait()
	for _, m := range b.services {
		if m.Wait != nil {
			m.Wait()
		}
	}
	return errors.Join(b.db.Close(), b.writer.Close())
}

// 写命令在提交后一次性通知前端和调度器，不把中间状态暴露给读者。
func (b *Board) update(fn func(*sql.Tx) error) error {
	return b.updateProject(nil, fn)
}

// 编辑已有对象时，项目 ID 往往在事务内才查到。提交成功后再读取，nil 表示全局变更。
func (b *Board) updateProject(pid *string, fn func(*sql.Tx) error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	tx, err := b.writer.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if pid == nil {
		b.notify(viewChange{global: true})
	} else {
		b.notify(viewChange{project: *pid})
	}
	return nil
}

type viewChange struct {
	global, installation bool
	project              string
	step                 int64
}

// 每条实时连接独立累积两次读取之间的变更，慢连接不会阻塞提交或漏掉其他项目。
type ViewChanges struct {
	Global       bool     `json:"-"`
	Projects     []string `json:"projects,omitempty"`
	Steps        []int64  `json:"steps,omitempty"`
	Installation bool     `json:"installation,omitempty"`
	ActiveAgents int      `json:"activeAgents"`
}

func (b *Board) Subscribe() (read func() (ViewChanges, <-chan struct{}), unsubscribe func()) {
	pending := ViewChanges{Global: true}
	b.mu.Lock()
	b.views[&pending] = struct{}{}
	b.mu.Unlock()
	read = func() (ViewChanges, <-chan struct{}) {
		b.mu.Lock()
		defer b.mu.Unlock()
		changes := pending
		pending = ViewChanges{}
		changes.ActiveAgents = b.activeAgents()
		return changes, b.changed
	}
	unsubscribe = func() {
		b.mu.Lock()
		delete(b.views, &pending)
		b.mu.Unlock()
	}
	return read, unsubscribe
}

// 日志和调用进度只刷新界面，不产生待调度的步骤。
func (b *Board) notifyViews(change viewChange) {
	for v := range b.views {
		if v.Global {
			continue
		}
		switch {
		case change.global:
			v.Global = true
		case change.installation:
			v.Installation = true
		case change.project != "" && !slices.Contains(v.Projects, change.project):
			v.Projects = append(v.Projects, change.project)
		case change.step != 0 && !slices.Contains(v.Steps, change.step):
			v.Steps = append(v.Steps, change.step)
		}
	}
	close(b.changed)
	b.changed = make(chan struct{})
}

func (b *Board) notify(change viewChange) {
	b.notifyViews(change)
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *Board) Changed() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.changed
}

func uid() string           { return rand.Text() }
func now() int64            { return time.Now().UnixMilli() }
func stamp(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano) }

func encode(v any) string { return modhost.Encode(v) }
func optional(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func collect[T any](q queryer, stmt string, scan func(scanner) (T, error), args ...any) ([]T, error) {
	return modhost.Collect(q, stmt, scan, args...)
}

func (b *Board) ActiveAgents() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.activeAgents()
}

func (b *Board) activeAgents() int {
	count := 0
	for _, v := range b.active {
		if v.agent && v.calling {
			count++
		}
	}
	return count
}

func (b *Board) Concurrency() int { return b.settings.Load().Concurrency }
