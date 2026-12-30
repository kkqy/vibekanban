// Package service 管理代理配置、客户端、供应商、MCP、技能和长任务。
package service

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
)

type object = bp.Values

type Runner interface {
	Agents() []agent.Agent
	Run(context.Context, agent.Request) (agent.Result, error)
}

// Host 由看板提供同一数据库的读连接、提交入口和界面通知。
type Host struct {
	ImportDir func() string
	DB        *sql.DB
	DataDir   string
	Runner    Runner
	Update    func(func(*sql.Tx) error) error
	SaveJSON  func(string, any) error
	Notify    func(installation bool)
	Timeout   func() time.Duration
}

type Agents struct {
	Host
	Credentials atomic.Pointer[agent.Keys]
	Installer   agent.Installer

	ctx         context.Context
	wg          sync.WaitGroup
	mu          sync.Mutex
	installJobs map[string]*Installation
	installSlot chan struct{}
}

func Open(ctx context.Context, host Host) (*Agents, error) {
	keys := agent.Keys{}
	data, err := os.ReadFile(filepath.Join(host.DataDir, "credentials.json"))
	if err == nil {
		if json.Unmarshal(data, &keys) != nil || keys == nil {
			return nil, errors.New("无法解析 credentials.json，请检查密钥文件")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	a := &Agents{
		Host: host, ctx: ctx,
		Installer:   agent.Installer{Dir: filepath.Join(host.DataDir, "cli")},
		installJobs: map[string]*Installation{}, installSlot: make(chan struct{}, 1),
	}
	a.Credentials.Store(&keys)
	return a, nil
}

// 看板先取消父上下文，再等待进行中的安装任务退出。
func (a *Agents) Wait() { a.wg.Wait() }

func (a *Agents) Bindings() modhost.Service {
	return modhost.Service{Register: a.Register, Read: a.Read, Write: a.Write, Invoke: a.Invoke, Wait: a.Wait}
}
