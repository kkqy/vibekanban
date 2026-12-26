package board

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/kkqy/vibekanban/internal/agent"
)

type assignment struct {
	Agent  string `json:"agent"`
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
}

func (b *Board) phase(t *Task, next string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	t.Phase = next
	return b.save(t, next)
}

func (b *Board) execute(ctx context.Context, t *Task, extensions []agent.Extension) (string, error) {
	if err := b.prepare(ctx, t); err != nil {
		return "", err
	}
	run := func(id, role, prompt string) (string, error) {
		select {
		case b.slots <- struct{}{}:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		model := ""
		if id == t.Agent {
			model = t.Model
		}
		actor := role + " · " + id
		b.record(*t, actor, "start", "开始执行")
		answer, err := b.runner.Run(ctx, agent.Request{
			Agent: id, Model: model, Prompt: prompt, Dir: t.Workspace, Extensions: extensions,
			Log: func(text string) { b.record(*t, actor, "log", text) },
		})
		<-b.slots
		if err != nil {
			b.record(*t, actor, "error", err.Error())
			return "", fmt.Errorf("%s：%w", actor, err)
		}
		b.record(*t, actor, "result", answer)
		return answer, nil
	}
	goal := fmt.Sprintf("看板任务 #%d：%s\n%s\n请在当前任务工作区内完成任务，保留交付文件。不要自行提交或推送 Git 变更。", t.ID, t.Title, t.Description)
	if t.Result != "" {
		goal += "\n上次执行结果：\n" + t.Result
	}
	if t.Feedback != "" {
		goal += "\n用户补充要求：\n" + t.Feedback
	}
	if len(t.Workers) == 0 {
		if err := b.phase(t, "代理执行中"); err != nil {
			return "", err
		}
		return run(t.Agent, "执行代理", goal)
	}

	if err := b.phase(t, "主代理规划中"); err != nil {
		return "", err
	}
	plan, err := run(t.Agent, "主代理规划", goal+fmt.Sprintf(`

你是主代理，现在只负责分工，先不要修改文件。请拆成 1 到 6 个可独立并行执行的子任务。
可用代理 ID 为 %s，可重复选用。子代理共享同一个工作区，给每个子任务分配互不重叠的文件范围，集成工作留给最后的主代理。
只返回如下格式的 JSON，不要解释：
{"tasks":[{"agent":"%s","title":"子任务名称","prompt":"明确的执行范围、产物和验收要求"}]}`,
		strings.Join(t.Workers, "、"), t.Workers[0]))
	if err != nil {
		return "", err
	}
	var parsed struct{ Tasks []assignment }
	start, end := strings.IndexByte(plan, '{'), strings.LastIndexByte(plan, '}')
	if start < 0 || end <= start || json.Unmarshal([]byte(plan[start:end+1]), &parsed) != nil || len(parsed.Tasks) == 0 || len(parsed.Tasks) > 6 {
		return "", errors.New("主代理没有返回有效的分工方案，请查看规划结果后重试或切换为单代理")
	}
	for i, job := range parsed.Tasks {
		if !slices.Contains(t.Workers, job.Agent) || strings.TrimSpace(job.Prompt) == "" {
			return "", fmt.Errorf("第 %d 项分工缺少执行要求或指定了未选择的代理", i+1)
		}
	}
	if err := b.phase(t, fmt.Sprintf("%d 个子任务执行中", len(parsed.Tasks))); err != nil {
		return "", err
	}
	results := make([]string, len(parsed.Tasks))
	errs := make([]error, len(parsed.Tasks))
	var wg sync.WaitGroup
	for i, job := range parsed.Tasks {
		wg.Go(func() {
			role := fmt.Sprintf("子代理 %d · %s", i+1, job.Title)
			prompt := fmt.Sprintf("%s\n\n你是%s。其他代理同时在这个工作区工作，只处理下面的分工，不要修改或撤销其他代理的成果。\n%s\n请执行后说明产物路径和验证结果。", goal, role, job.Prompt)
			result, err := run(job.Agent, role, prompt)
			results[i], errs[i] = role+"：\n"+result, err
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return "", err
	}
	if err := b.phase(t, "主代理整合中"); err != nil {
		return "", err
	}
	return run(t.Agent, "主代理整合", goal+"\n\n你是主代理，请检查以下子任务成果，完成整合、修正并验证，给用户说明最终交付物和未解决的问题。\n"+strings.Join(results, "\n\n"))
}
