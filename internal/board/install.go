package board

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent"
)

// 每个客户端保留最近一次操作。安装共用 Node.js 目录，逐个执行，不占用代理调用名额。
type Installation struct {
	Action  string   `json:"action"`
	Version string   `json:"version,omitempty"`
	Status  string   `json:"status"`
	Logs    []string `json:"logs"`
	Problem string   `json:"problem,omitempty"`
	cancel  context.CancelFunc
}

func (b *Board) Installation(id string) *Installation {
	b.mu.Lock()
	defer b.mu.Unlock()
	if job := b.installJobs[id]; job != nil {
		copy := *job
		copy.Logs = slices.Clone(job.Logs)
		return &copy
	}
	return nil
}

func (b *Board) ClientVersions(ctx context.Context, id string) (agent.ClientVersions, error) {
	a, err := b.provider(b.db, id, "")
	if err != nil {
		return agent.ClientVersions{}, err
	}
	return agent.Versions(ctx, a)
}

func (b *Board) preinstall(ids, previous []string) {
	for _, id := range ids {
		if slices.Contains(previous, id) {
			continue
		}
		a, err := b.provider(b.db, id, "")
		if err == nil && !a.Available && a.Managed == nil && a.Launches.Current().Executable == "" {
			_, _ = b.StartInstallation(id, "install", "")
		}
	}
}

func (b *Board) StartInstallation(id, action, version string) (Installation, error) {
	if agent.ClientPackage(id) == "" {
		return Installation{}, ErrMissing
	}
	if !agent.ValidVersion(version) {
		return Installation{}, errors.New("请输入完整版本号，例如 1.2.3")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if prior := b.installJobs[id]; prior != nil && prior.cancel != nil {
		return Installation{}, ErrConflict
	}
	switch action {
	case "install":
	case "update", "reinstall", "uninstall":
		client := agent.Agent{ID: id}
		b.installer.Detect(&client)
		if client.Managed == nil {
			return Installation{}, errors.New("该客户端未由看板安装")
		}
		if action == "reinstall" {
			version = client.Managed.Version
		}
	default:
		return Installation{}, errors.New("请选择安装、更新、重装或卸载")
	}
	ctx, cancel := context.WithCancel(b.ctx)
	job := &Installation{Action: action, Version: version, Status: "queued", Logs: []string{}, cancel: cancel}
	b.installJobs[id] = job
	b.notify()
	b.wg.Go(func() {
		defer cancel()
		select {
		case b.installSlot <- struct{}{}:
			defer func() { <-b.installSlot }()
		case <-ctx.Done():
			b.finishInstallation(id, job, ctx.Err())
			return
		}
		b.mu.Lock()
		job.Status = "running"
		b.notify()
		b.mu.Unlock()
		log := func(message string) {
			b.mu.Lock()
			defer b.mu.Unlock()
			job.Logs = append(job.Logs, strings.Split(message, "\n")...)
			if len(job.Logs) > 80 {
				job.Logs = job.Logs[len(job.Logs)-80:]
			}
			b.notify()
		}
		var err error
		if action == "uninstall" {
			err = b.installer.Uninstall(id)
		} else {
			err = b.installer.Install(ctx, id, version, log)
			if err != nil && ctx.Err() != nil {
				err = ctx.Err()
			}
		}
		b.finishInstallation(id, job, err)
	})
	return *job, nil
}

func (b *Board) finishInstallation(id string, job *Installation, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if job.Action == "uninstall" && err == nil {
		s := b.Settings()
		if i := slices.Index(s.Preinstall, id); i >= 0 {
			s.Preinstall = slices.Delete(s.Preinstall, i, i+1)
			if err = b.saveJSON("settings.json", s); err == nil {
				b.settings.Store(&s)
			}
		}
	}
	job.cancel = nil
	switch {
	case errors.Is(err, context.Canceled):
		job.Status = "canceled"
	case err != nil:
		job.Status, job.Problem = "failed", err.Error()
	default:
		job.Status = "completed"
	}
	b.notify()
}

func (b *Board) CancelInstallation(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	job := b.installJobs[id]
	if job == nil {
		return ErrMissing
	}
	if job.cancel == nil || job.Action == "uninstall" {
		return ErrConflict
	}
	job.cancel()
	return nil
}
