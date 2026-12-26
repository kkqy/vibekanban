package board

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
)

const (
	Draft   = "draft"
	Queued  = "queued"
	Running = "running"
	Review  = "review"
	Done    = "done"
	Failed  = "failed"
	Stopped = "stopped"
)

var priorities = map[string]int{"low": 1, "normal": 2, "high": 3, "urgent": 4}

func queueOrder(a, b Task) int {
	if a.Priority != b.Priority {
		return cmp.Compare(priorities[b.Priority], priorities[a.Priority])
	}
	return a.Updated.Compare(b.Updated)
}

func (b *Board) defaultAgent(agents []agent.Agent) string {
	if b.config.DefaultAgent != "" {
		return b.config.DefaultAgent
	}
	for _, a := range agents {
		if a.Available {
			return a.ID
		}
	}
	return ""
}

func (b *Board) validate(in *Input, run bool) error {
	in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	in.Model = strings.TrimSpace(in.Model)
	if in.Title == "" {
		return errors.New("请填写任务标题")
	}
	in.Priority = cmp.Or(in.Priority, "normal")
	if priorities[in.Priority] == 0 {
		return errors.New("请选择有效的优先级")
	}
	if in.Project != "" && !slices.Contains(b.projects(), in.Project) {
		return errors.New("找不到所选 Git 项目")
	}
	agents := b.runner.Agents()
	in.Agent = cmp.Or(in.Agent, b.defaultAgent(agents))
	for _, id := range append([]string{in.Agent}, in.Workers...) {
		if id == "" && !run {
			continue
		}
		i := slices.IndexFunc(agents, func(a agent.Agent) bool { return a.ID == id })
		if i < 0 {
			return errors.New("请选择代理或先保存为草稿")
		}
		if run && !agents[i].Available {
			return fmt.Errorf("%s 尚未配置，请更换代理或保存为草稿", agents[i].Name)
		}
	}
	for _, id := range in.Extensions {
		if _, ok := b.extensions[id]; !ok {
			return fmt.Errorf("扩展 %s 已移除，请重新选择", id)
		}
	}
	return nil
}

func (b *Board) Create(in Input, draft bool) (Task, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.validate(&in, !draft); err != nil {
		return Task{}, err
	}
	t := Task{Input: in, Created: time.Now(), Status: Queued}
	msg := "创建任务，已加入执行队列"
	if draft {
		t.Status, msg = Draft, "保存为草稿"
	}
	if err := b.save(&t, msg); err != nil {
		return Task{}, err
	}
	b.dispatch()
	return b.tasks[t.ID], nil
}

func (b *Board) Update(id int64, in Input) (Task, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t, ok := b.tasks[id]
	if !ok {
		return Task{}, ErrMissing
	}
	if t.Status == Running {
		return Task{}, errors.New("请先停止执行再编辑")
	}
	if t.Workspace != "" && t.Project != in.Project {
		return Task{}, errors.New("工作区已建立，请新建任务来更换项目")
	}
	if err := b.validate(&in, t.Status == Queued); err != nil {
		return Task{}, err
	}
	t.Input = in
	err := b.save(&t, "修改任务信息")
	return t, err
}

func (b *Board) Action(id int64, action, feedback string) (Task, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t, ok := b.tasks[id]
	if !ok {
		return Task{}, ErrMissing
	}
	var msg string
	switch {
	case action == "start" && t.Status != Running && t.Status != Queued:
		if err := b.validate(&t.Input, true); err != nil {
			return Task{}, err
		}
		// 只有成功交付才会清空补充要求。中断或报错后可直接重试上一轮。
		t.Feedback = cmp.Or(strings.TrimSpace(feedback), t.Feedback)
		t.Status, t.Error = Queued, ""
		msg = "加入执行队列"
		if t.Feedback != "" {
			msg += "，补充要求：" + t.Feedback
		}
	case action == "stop" && t.Status == Running:
		b.active[id]()
		return t, nil
	case action == "stop" && t.Status == Queued:
		t.Status, msg = Stopped, "已移出执行队列"
	case action == "draft" && t.Status != Running:
		t.Status, t.Error, msg = Draft, "", "移回待处理"
	case action == "done" && t.Status == Review:
		t.Status, msg = Done, "已验收，任务完成"
	case action == "review" && t.Status == Done:
		t.Status, msg = Review, "重新打开验收"
	default:
		return Task{}, errors.New("当前状态下无法执行此操作")
	}
	if err := b.save(&t, msg); err != nil {
		return Task{}, err
	}
	b.dispatch()
	return b.tasks[t.ID], nil
}

func (b *Board) Delete(id int64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	t, ok := b.tasks[id]
	if !ok {
		return ErrMissing
	}
	if t.Status == Running {
		return errors.New("请先停止执行再删除")
	}
	if _, err := b.db.Exec("DELETE FROM tasks WHERE id = ?", id); err != nil {
		return err
	}
	delete(b.tasks, id)
	b.notify()
	return nil
}

// dispatch 在持锁时认领排队任务。主代理规划、子代理执行和主代理验收各自占用一个槽位。
func (b *Board) dispatch() {
	if b.ctx.Err() != nil || len(b.active) >= b.config.Concurrency {
		return
	}
	var pending []Task
	for _, t := range b.tasks {
		if t.Status == Queued {
			pending = append(pending, t)
		}
	}
	slices.SortFunc(pending, queueOrder)
	for _, t := range pending {
		if len(b.active) >= b.config.Concurrency {
			break
		}
		t.Attempt++
		t.Status, t.Phase = Running, "准备工作区"
		t.Started, t.Finished = time.Now(), time.Time{}
		if err := b.save(&t, fmt.Sprintf("开始第 %d 次执行", t.Attempt)); err != nil {
			log.Print("无法启动任务：", err)
			return
		}
		ctx, cancel := context.WithTimeout(b.ctx, b.config.Timeout)
		b.active[t.ID] = cancel
		exts := make([]agent.Extension, 0, len(t.Extensions))
		for _, id := range t.Extensions {
			exts = append(exts, b.extensions[id])
		}
		b.wg.Go(func() {
			defer cancel()
			result, err := b.execute(ctx, &t, exts)
			b.mu.Lock()
			defer b.mu.Unlock()
			delete(b.active, t.ID)
			t.Finished, t.Phase = time.Now(), ""
			var msg string
			switch {
			case errors.Is(ctx.Err(), context.Canceled):
				t.Status, msg = Stopped, "已停止执行"
			case errors.Is(ctx.Err(), context.DeadlineExceeded):
				t.Status, t.Error = Failed, "已超过任务时限 "+b.config.Timeout.String()
				msg = t.Error
			case err != nil:
				t.Status, t.Error = Failed, err.Error()
				msg = "执行失败：" + t.Error
			default:
				t.Result, t.Feedback = result, ""
				t.Status, msg = Review, "执行结束，等待验收"
				if t.AutoComplete {
					t.Status, msg = Done, "执行成功，已自动完成"
				}
			}
			if err := b.save(&t, msg); err != nil {
				log.Print("无法保存执行结果：", err)
			}
			b.dispatch()
		})
	}
}
