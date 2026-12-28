package board

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	_ "modernc.org/sqlite"
)

type Config struct {
	DataDir      string
	ProjectsDir  string
	Concurrency  int
	Timeout      time.Duration
	DefaultAgent string
}

type Runner interface {
	Agents() []agent.Agent
	Run(context.Context, agent.Request) (agent.Result, error)
}

type Board struct {
	config           Config
	settings         atomic.Pointer[Settings]
	keys             atomic.Pointer[agent.Keys]
	db               *sql.DB
	legacy           bool
	runner           Runner
	installer        agent.Installer
	installJobs      map[string]*Installation
	installSlot      chan struct{}
	ctx              context.Context
	cancel           context.CancelFunc
	wg               sync.WaitGroup
	mu               sync.Mutex
	changed          chan struct{}
	wake             chan struct{}
	active           map[int64]runningCall
	creatingProjects map[string]string // 创建完成前占用的目录和项目名，由 mu 保护。
	plans            sync.Map
}

type runningCall struct {
	runID   string
	agent   bool
	calling bool
	cancel  context.CancelFunc
	session string
	wait    chan struct{}
}

type queryer interface {
	QueryRow(string, ...any) *sql.Row
	Query(string, ...any) (*sql.Rows, error)
}

type scanner interface{ Scan(...any) error }
type object = bp.Values

var ErrMissing = errors.New("未找到对应的记录")
var ErrConflict = errors.New("该操作已经结束或当前状态不允许此操作")

func Open(parent context.Context, cfg Config, runner Runner) (*Board, error) {
	settings, keys, err := loadSettings(cfg)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, ".tmp"), 0755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(cfg.DataDir, "board.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithCancel(parent)
	b := &Board{
		config: cfg, db: db, runner: runner, ctx: ctx, cancel: cancel,
		installer:   agent.Installer{Dir: filepath.Join(cfg.DataDir, "cli")},
		installJobs: map[string]*Installation{}, installSlot: make(chan struct{}, 1),
		changed: make(chan struct{}), wake: make(chan struct{}, 1),
		active: map[int64]runningCall{}, creatingProjects: map[string]string{},
	}
	b.settings.Store(&settings)
	b.keys.Store(&keys)
	if err = b.migrate(); err == nil {
		err = b.update(b.recoverRuns)
	}
	if err != nil {
		cancel()
		db.Close()
		return nil, err
	}
	b.wg.Go(b.schedule)
	b.preinstall(settings.Preinstall, nil)
	return b, nil
}

func (b *Board) Close() error {
	b.cancel()
	b.wg.Wait()
	return b.db.Close()
}

// 写命令在提交后一次性通知前端和调度器，不把中间状态暴露给读者。
func (b *Board) update(fn func(*sql.Tx) error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	tx, err := b.db.Begin()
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
	b.notify()
	return nil
}

func (b *Board) notify() {
	close(b.changed)
	b.changed = make(chan struct{})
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

func encode(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}
func optional(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func collect[T any](q queryer, stmt string, scan func(scanner) (T, error), args ...any) ([]T, error) {
	rows, err := q.Query(stmt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (b *Board) ActiveAgents() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	count := 0
	for _, v := range b.active {
		if v.agent && v.calling {
			count++
		}
	}
	return count
}

func (b *Board) Concurrency() int { return b.settings.Load().Concurrency }
