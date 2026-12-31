import { state as S, actionLink, agentMark, badge, callDuration, date, duration, empty, esc, providerName } from './ui.js'
import { recordQueue } from './board.js'
import { icon } from './icons.js'

const states = {
  '': '全部步骤', running: '运行中', queued: '排队', waiting: '等待', blocked: '受阻', failed: '失败',
}

export function monitorRoute(projectId, state, offset = 0) {
  const params = new URLSearchParams()
  if (projectId) params.set('projectId', projectId)
  if (state) params.set('state', state)
  if (offset) params.set('offset', offset)
  return params.size ? 'monitor?' + params : 'monitor'
}

function stepTime(step) {
  const finished = step.state === 'blocked' || step.state === 'failed'
  return finished ? `<time>${date(step.at)}</time>` : `<time data-start="${esc(step.at)}">${duration(step.at)}</time>`
}

function stepRow(step) {
  const task = step.taskId ? ' / 任务 #' + step.taskId + ' ' + (step.taskTitle || '') : ''
  return `<a class="history-row" href="#${['agent.call','session.continue'].includes(step.kind) ? 'agent-calls/' + step.stepId : 'run/' + esc(step.runId) + '/' + step.stepId}">
    ${badge(step.state, states[step.state])}
    <span>
      <b>${esc(step.label)} <small>#${step.stepId}</small></b>
      <span class="summary">${esc(step.projectName)} / ${esc(step.blueprintName)} v${step.version}${esc(task)}</span>
      ${step.reason ? `<span class="monitor-reason">${esc(step.reason)}</span>` : ''}
    </span>
    ${stepTime(step)}
  </a>`
}

function clientUsage({ provider, calls, durationMs, usageCalls, totalTokens }) {
  return `<div class="monitor-provider">
    <div class="row">${agentMark(provider)}<b>${esc(providerName(provider))}</b><span class="space"></span>
      <span>${calls.toLocaleString('zh-CN')} 次调用</span>
    </div>
    <progress value="${usageCalls}" max="${calls}" aria-label="词元上报比例"></progress>
    <dl>
      <div><dt>累计耗时</dt><dd>${callDuration(durationMs)}</dd></div>
      <div><dt>已报词元</dt><dd>${totalTokens == null ? '未上报' : totalTokens.toLocaleString('zh-CN')}</dd></div>
      <div><dt>上报次数</dt><dd>${usageCalls} / ${calls}</dd></div>
    </dl>
  </div>`
}

export function monitorContent(query, { counts, steps, usage, total, offset, limit }) {
  const projectId = query.get('projectId')
  const state = query.get('state') || ''
  const all = Object.values(counts).reduce((sum, n) => sum + n, 0)
  const filters = Object.entries(states).map(([key, label]) =>
    `<a href="#${esc(monitorRoute(projectId, key))}" class="${key}" ${state === key ? 'aria-current="page"' : ''}>
      <span>${label}</span><b>${(key ? counts[key] : all).toLocaleString('zh-CN')}</b>
    </a>`
  ).join('')
  const previous = offset ? actionLink(monitorRoute(projectId, state, Math.max(0, offset - limit)), '上一页', 'left') : ''
  const next = offset + limit < total ? actionLink(monitorRoute(projectId, state, offset + limit), '下一页', 'right') : ''
  const page = previous || next ? `<div class="pagination row wrap">${previous}<small>共 ${total} 个步骤</small>${next}</div>` : ''
  const clients = `<section class="panel stack monitor-usage">
        <div class="row spread"><h2>客户端用量</h2><small>${icon('clock', 14)} 近 24 小时</small></div>
        ${usage.length
          ? `<p class="hint">统计已结束步骤的实际调用，含自动修正。仅累计已上报的总词元数。</p>${usage.map(clientUsage).join('')}`
          : '<p class="hint">还没有已结束步骤的调用记录。</p>'}
      </section>`
  const header = `<div class="monitor-states" role="group" aria-label="按步骤状态筛选">${filters}</div>`
  const heading = `<h2>执行步骤</h2>
    <p class="hint">运行、排队和等待显示当前步骤。受阻和失败显示近 24 小时的记录，包括已由失败分支处理的步骤。</p>`
  if (S.style === 'e' && steps.length) {
    const queue = recordQueue(steps, (step) => step.stepId,
      (step) => `<span class="row">${badge(step.state, states[step.state])}${stepTime(step)}</span>
        <b>${esc(step.label)}</b><small>${esc(step.projectName)} / ${esc(step.blueprintName)}</small>`,
      (step) => `<div class="stack"><div class="panel stack">
        <div class="row spread"><h2>${esc(step.label)}</h2>${badge(step.state, states[step.state])}</div>
        <dl><dt>项目</dt><dd>${esc(step.projectName)}</dd><dt>蓝图</dt><dd>${esc(step.blueprintName)} v${step.version}</dd>
        <dt>执行步骤</dt><dd>#${step.stepId}</dd>
        ${step.taskId ? `<dt>关联任务</dt><dd>#${step.taskId} ${esc(step.taskTitle)}</dd>` : ''}</dl>
        ${step.reason ? `<p class="monitor-reason">${esc(step.reason)}</p>` : ''}
        <div class="row wrap">${['agent.call', 'session.continue'].includes(step.kind) ? actionLink('agent-calls/' + step.stepId, '查看 Agent 调用', 'robot', 'btn primary') : ''}
          ${actionLink('run/' + step.runId + '/' + step.stepId, '打开执行步骤', 'network', 'btn')}</div>
        </div>${clients}</div>`)
    return header + `<section class="stack">${heading}${queue}${page}</section>`
  }
  const list = steps.length
    ? `<div class="history-list">${steps.map(stepRow).join('')}</div>`
    : empty('activity', offset ? '本页已没有步骤' : '暂无符合条件的步骤',
      '', offset ? actionLink(monitorRoute(projectId, state), '返回第一页') : '')
  return header + `<div class="monitor-grid"><section class="stack">${heading}${list}${page}</section>${clients}</div>`
}
