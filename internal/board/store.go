package board

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	_ "modernc.org/sqlite"
)

type Config struct {
	DataDir      string
	ProjectsDir  string
	Concurrency  int
	Timeout      time.Duration
	DefaultAgent string
}

type Input struct {
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Priority     string   `json:"priority"`
	Agent        string   `json:"agent"`
	Model        string   `json:"model"`
	Project      string   `json:"project"`
	Workers      []string `json:"workers"`
	Extensions   []string `json:"extensions"`
	AutoComplete bool     `json:"autoComplete"`
}

type Task struct {
	ID int64 `json:"id"`
	Input
	Status     string    `json:"status"`
	Phase      string    `json:"phase,omitempty"`
	Attempt    int       `json:"attempt"`
	Created    time.Time `json:"created"`
	Updated    time.Time `json:"updated"`
	Started    time.Time `json:"started,omitzero"`
	Finished   time.Time `json:"finished,omitzero"`
	Feedback   string    `json:"feedback,omitempty"`
	Result     string    `json:"result,omitempty"`
	Error      string    `json:"error,omitempty"`
	Workspace  string    `json:"workspace,omitempty"`
	BaseCommit string    `json:"baseCommit,omitempty"`
}

type Event struct {
	ID      int64     `json:"id"`
	TaskID  int64     `json:"taskId"`
	Attempt int       `json:"attempt"`
	At      time.Time `json:"at"`
	Actor   string    `json:"actor"`
	Kind    string    `json:"kind"`
	Text    string    `json:"text"`
}

type View struct {
	Tasks        []Task          `json:"tasks"`
	Agents       []agent.Agent   `json:"agents"`
	DefaultAgent string          `json:"defaultAgent"`
	Extensions   []agent.Summary `json:"extensions"`
	Projects     []string        `json:"projects"`
	ActiveAgents int             `json:"activeAgents"`
	Concurrency  int             `json:"concurrency"`
	Timeout      string          `json:"timeout"`
}

type Runner interface {
	Agents() []agent.Agent
	Run(context.Context, agent.Request) (string, error)
}

type Board struct {
	config Config
	db     *sql.DB
	runner Runner
	ctx    context.Context
	cancel context.CancelFunc
	slots  chan struct{}
	wg     sync.WaitGroup

	// 调度与用户操作共用一把锁。写入 SQLite 成功后，再更新看板并通知浏览器。
	mu         sync.Mutex
	tasks      map[int64]Task
	extensions map[string]agent.Extension
	active     map[int64]context.CancelFunc
	changed    chan struct{}
}

func Open(parent context.Context, cfg Config, runner Runner) (*Board, error) {
	if cfg.Concurrency < 1 || cfg.Timeout <= 0 {
		return nil, errors.New("并发数和任务时限必须大于零")
	}
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, ".tmp"), 0700); err != nil {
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
		slots: make(chan struct{}, cfg.Concurrency), changed: make(chan struct{}),
		tasks: map[int64]Task{}, extensions: map[string]agent.Extension{}, active: map[int64]context.CancelFunc{},
	}
	if err := b.load(); err != nil {
		cancel()
		db.Close()
		return nil, err
	}
	b.mu.Lock()
	b.dispatch()
	b.mu.Unlock()
	return b, nil
}

func (b *Board) Close() error {
	b.cancel()
	b.wg.Wait()
	return b.db.Close()
}

func (b *Board) load() error {
	_, err := b.db.Exec(`
		PRAGMA journal_mode = WAL;
		PRAGMA foreign_keys = ON;
		CREATE TABLE IF NOT EXISTS tasks (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS extensions (id TEXT PRIMARY KEY, body TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS events (
			id INTEGER PRIMARY KEY, task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			attempt INTEGER NOT NULL, at INTEGER NOT NULL, actor TEXT NOT NULL, kind TEXT NOT NULL, text TEXT NOT NULL
		);
		CREATE INDEX IF NOT EXISTS task_events ON events(task_id, id);
	`)
	if err != nil {
		return err
	}
	rows, err := b.db.Query("SELECT id, body FROM tasks")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var body []byte
		var t Task
		if err := rows.Scan(&id, &body); err != nil {
			return err
		}
		if err := json.Unmarshal(body, &t); err != nil {
			return err
		}
		t.ID = id
		b.tasks[id] = t
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = b.db.Query("SELECT body FROM extensions")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var body []byte
		var item agent.Extension
		if err := rows.Scan(&body); err != nil {
			return err
		}
		if err := json.Unmarshal(body, &item); err != nil {
			return err
		}
		b.extensions[item.ID] = item
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, task := range b.tasks {
		if task.Status == Running {
			task.Status, task.Finished, task.Phase = Stopped, time.Now(), ""
			if err := b.save(&task, "服务重启，之前的执行已中断，可继续执行"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *Board) save(t *Task, message string) error {
	t.Updated = time.Now()
	body, err := json.Marshal(t)
	if err != nil {
		return err
	}
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if t.ID == 0 {
		res, err := tx.Exec("INSERT INTO tasks(body) VALUES (?)", string(body))
		if err != nil {
			return err
		}
		t.ID, err = res.LastInsertId()
		if err != nil {
			return err
		}
	} else if _, err = tx.Exec("UPDATE tasks SET body = ? WHERE id = ?", string(body), t.ID); err != nil {
		return err
	}
	if message != "" {
		if _, err := tx.Exec(insertEvent, t.ID, t.Attempt, t.Updated.UnixMilli(), "看板", "status", message); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	b.tasks[t.ID] = *t
	b.notify()
	return nil
}

const insertEvent = "INSERT INTO events(task_id, attempt, at, actor, kind, text) VALUES (?, ?, ?, ?, ?, ?)"

func (b *Board) record(t Task, actor, kind, text string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, err := b.db.Exec(insertEvent, t.ID, t.Attempt, time.Now().UnixMilli(), actor, kind, text); err != nil {
		log.Print("写入执行记录失败：", err)
		return
	}
	b.notify()
}

func (b *Board) Events(id int64) ([]Event, error) {
	query := "SELECT id, task_id, attempt, at, actor, kind, text FROM events"
	var args []any
	if id > 0 {
		query += " WHERE task_id = ?"
		args = append(args, id)
	} else {
		query += " WHERE kind != 'log'"
	}
	rows, err := b.db.Query(query+" ORDER BY id DESC LIMIT 300", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []Event{}
	for rows.Next() {
		var e Event
		var millis int64
		if err := rows.Scan(&e.ID, &e.TaskID, &e.Attempt, &millis, &e.Actor, &e.Kind, &e.Text); err != nil {
			return nil, err
		}
		e.At = time.UnixMilli(millis)
		events = append(events, e)
	}
	return events, rows.Err()
}

func (b *Board) notify() {
	close(b.changed)
	b.changed = make(chan struct{})
}

func (b *Board) Changed() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.changed
}

func (b *Board) View() View {
	agents := b.runner.Agents()
	view := View{
		Agents: agents, Concurrency: b.config.Concurrency, Timeout: b.config.Timeout.String(),
		DefaultAgent: b.defaultAgent(agents), Projects: b.projects(), Extensions: []agent.Summary{},
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	view.ActiveAgents = len(b.slots)
	view.Tasks = slices.AppendSeq(make([]Task, 0, len(b.tasks)), maps.Values(b.tasks))
	for i := range view.Tasks {
		view.Tasks[i].Result = ""
	}
	slices.SortFunc(view.Tasks, func(a, b Task) int {
		if a.Status == Queued && b.Status == Queued {
			return queueOrder(a, b)
		}
		if a.Status == Queued {
			return -1
		}
		if b.Status == Queued {
			return 1
		}
		return b.Updated.Compare(a.Updated)
	})
	for _, ext := range b.extensions {
		view.Extensions = append(view.Extensions, ext.Summary)
	}
	slices.SortFunc(view.Extensions, func(a, b agent.Summary) int { return cmp.Compare(a.ID, b.ID) })
	return view
}

var ErrMissing = errors.New("未找到任务")

func (b *Board) Task(id int64) (Task, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	task, ok := b.tasks[id]
	if !ok {
		return Task{}, ErrMissing
	}
	return task, nil
}

func (b *Board) Import(items []agent.Extension) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, item := range items {
		data, err := json.Marshal(item)
		if err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT OR REPLACE INTO extensions(id,body) VALUES(?,?)", item.ID, string(data)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, item := range items {
		b.extensions[item.ID] = item
	}
	b.notify()
	return nil
}

func (b *Board) TestMCP(ctx context.Context, id string) ([]string, error) {
	b.mu.Lock()
	ext := b.extensions[id]
	b.mu.Unlock()
	if ext.Kind != "mcp" {
		return nil, errors.New("未找到 MCP 服务")
	}
	return ext.Server.Test(ctx, filepath.Join(b.config.DataDir, ".tmp"))
}

func (b *Board) RemoveExtension(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, t := range b.tasks {
		if (t.Status == Running || t.Status == Queued) && slices.Contains(t.Extensions, id) {
			return fmt.Errorf("任务 #%d 正在使用此扩展", t.ID)
		}
	}
	if _, err := b.db.Exec("DELETE FROM extensions WHERE id = ?", id); err != nil {
		return err
	}
	delete(b.extensions, id)
	b.notify()
	return nil
}
