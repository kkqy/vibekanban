import { actionLink, agentMark, badge, callDuration, date, duration, empty, esc, providerName } from './ui.js'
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

function stepRow(step) {
  const finished = step.state === 'blocked' || step.state === 'failed'
  const task = step.taskId ? ' · 任务 #' + step.taskId + ' ' + (step.taskTitle || '') : ''
  return `<a class="history-row" href="#run/${esc(step.runId)}/${step.stepId}">
    ${badge(step.state, states[step.state])}
    <span>
      <b>${esc(step.label)} <small>#${step.stepId}</small></b>
      <span class="summary">${esc(step.projectName)} · ${esc(step.blueprintName)} v${step.version}${esc(task)}</span>
      ${step.reason ? `<span class="monitor-reason">${esc(step.reason)}</span>` : ''}
    </span>
    ${finished ? `<time>${date(step.at)}</time>` : `<time data-start="${esc(step.at)}">${duration(step.at)}</time>`}
  </a>`
}

function clientUsage({ provider, calls, durationMs, usageCalls, totalTokens }) {
  return `<div class="monitor-provider">
    <div class="row">${agentMark(provider)}<b>${esc(providerName(provider))}</b><span class="space"></span>
      <span>${calls.toLocaleString('zh-CN')} 次调用</span>
    </div>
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
  return `<div class="monitor-states" role="group" aria-label="按步骤状态筛选">${filters}</div>
    <div class="monitor-grid">
      <section class="stack">
        <h2>执行步骤</h2>
        <p class="hint">运行、排队和等待显示当前步骤。受阻和失败显示近 24 小时的记录，包括已由失败分支处理的步骤。</p>
        ${steps.length
          ? `<div class="history-list">${steps.map(stepRow).join('')}</div>`
          : empty('activity', offset ? '本页已没有步骤' : '暂无符合条件的步骤',
            '', offset ? actionLink(monitorRoute(projectId, state), '返回第一页') : '')}
        ${page}
      </section>
      <section class="panel stack monitor-usage">
        <div class="row spread"><h2>客户端用量</h2><small>${icon('clock', 14)} 近 24 小时</small></div>
        ${usage.length
          ? `<p class="hint">统计已结束步骤的实际调用，含自动修正。仅累计已上报的总词元数。</p>${usage.map(clientUsage).join('')}`
          : '<p class="hint">还没有已结束步骤的调用记录。</p>'}
      </section>
    </div>`
}
