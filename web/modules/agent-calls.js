import {
  state as S,
  request,
  post,
  esc,
  actionLink,
  button,
  badge,
  option,
  stamp,
  date,
  duration,
  callDuration,
  providerName,
  empty,
  confirmAction,
  changed,
  toast,
  modalForm,
} from '../ui.js'

const statuses = {
  active: '进行中的调用',
  waiting: '等待回答',
  running: '运行中',
  queued: '排队中',
  delayed: '等待恢复',
  history: '历史',
  all: '全部',
  succeeded: '已完成',
  failed: '失败',
  stopped: '已停止',
  interrupted: '已中断',
}
const kinds = {
  round_started: '开始工作',
  message: '代理',
  reply: '回复',
  question: '需要回答',
  answer: '用户',
  tool: '工具',
  supplement: '补充要求',
  quota: '额度',
  limit: '服务限制',
  approval: '请求批准',
  decision: '处理结果',
}
const tools = {
  command_execution: '运行命令',
  file_change: '修改文件',
  mcp_tool_call: '调用工具',
  web_search: '搜索',
  collab_tool_call: '协作',
}
const phases = {
  started: '开始',
  in_progress: '执行中',
  completed: '已完成',
  failed: '失败',
  running: '执行中',
  error: '失败',
  declined: '已拒绝',
  cancelled: '已取消',
  canceled: '已取消',
  interrupted: '已中断',
}
let cursor = 0,
  events = [],
  current
const route = (id = '', query = S.query) =>
  'agent-calls' + (id ? '/' + id : '') + (query?.size ? '?' + query : '')
const title = (c) => c.tasks.map((t) => t.title).join('、') || c.blueprintName
const status = (c) =>
  badge(
    { waiting: 'review', delayed: 'review', succeeded: 'done', interrupted: 'failed' }[c.status] || c.status,
    c.ending
      ? '正在结束'
      : c.status === 'queued' && c.lastEvent === 'answer'
        ? '已回答，等待继续'
        : statuses[c.status]
  )

function listPage(calls) {
  const q = S.query
  const filters = [
    ['projectId', '全部项目', S.projects],
    ['provider', '全部客户端', S.providers],
    [
      'status',
      '进行中的调用',
      Object.entries(statuses)
        .filter(([id]) => id !== 'active')
        .map(([id, name]) => ({ id, name })),
    ],
  ]
  const next = new URLSearchParams(q)
  if (calls.length) next.set('before', calls.at(-1).stepId)
  const first = new URLSearchParams(q)
  first.delete('before')
  const rows = calls
    .map(
      (c) => `<a class="agent-row" href="#${esc(route(c.stepId))}">
    ${status(c)}<div><b>${esc(title(c))}</b><small>${esc(c.projectName)} · ${esc(c.blueprintName)} · #${c.stepId}</small></div>
    <div>${esc(c.profile || (c.provider ? providerName(c.provider) : '等待分配'))}<small>${esc(c.model)}</small></div>
    <div>${esc(c.reason || tools[c.lastTool] || c.lastTool || kinds[c.lastEvent] || statuses[c.status])}<small>${date(c.updatedAt)}</small></div>
    <time ${c.startedAt && !c.finishedAt ? 'data-start="' + esc(c.startedAt) + '"' : ''}>${c.startedAt ? duration(c.startedAt, c.finishedAt) : '—'}</time></a>`
    )
    .join('')
  return `<section class="stack agent-page"><header class="row spread wrap"><h1>Agent 调用</h1>
    <div class="row">${actionLink('board', '看板', 'board', 'text-btn')}${actionLink('agents', '代理中心', 'robot')}</div></header>
    <div class="row wrap agent-filters">${filters.map(([key, label, items]) => `<select data-call-filter="${key}" aria-label="${label}">${option('', label, q.get(key))}${items.map((i) => option(i.id, i.name, q.get(key))).join('')}</select>`).join('')}
    ${q.has('taskId') || q.has('session') ? actionLink('agent-calls', '清除范围', 'close') : ''}</div>
    ${rows ? `<div class="panel agent-list">${rows}</div>` : empty('robot', '没有符合条件的调用', '', actionLink('agent-calls?status=history', '查看历史'))}
    <div class="row">${q.has('before') ? actionLink(route('', first), '返回第一页', 'left') : ''}${calls.length === 50 ? actionLink(route('', next), '更早的调用', 'right') : ''}</div></section>`
}

export function timeline(items) {
  const rows = []
  for (const item of items) {
    const { kind, payload: p, round } = item
    const prev = rows.at(-1)
    if (kind === 'session' || kind === 'live') continue
    if (kind === 'message' && p.id && prev?.payload.id === p.id && prev.kind === kind && prev.round === round) {
      prev.payload.text += p.text
      continue
    }
    if (kind === 'reply') {
      const i = rows.findLastIndex((r) => r.round === round && r.kind === 'message')
      if (i >= 0 && rows[i].payload.text.trim() === p.text.trim()) rows.splice(i, 1)
    }
    rows.push({ ...item, payload: { ...p } })
  }
  return rows
    .map(({ id, createdAt, kind, payload: p, round }) => {
      let label = kinds[kind] || kind
      let text = p.text || ''
      if (kind === 'round_started') {
        label = `第 ${round} 轮 · ${{ start: '蓝图任务', correction: '自动修正', answer: '继续会话', supplement: '补充要求', quota: '额度恢复' }[p.reason] || '继续'}`
        if (['answer', 'supplement'].includes(p.reason)) text = ''
      }
      if (kind === 'tool') {
        label = (tools[p.tool] || p.tool || label) + ' · ' + (phases[p.status] || p.status || '')
        text = [p.target, p.exitCode != null ? '退出码 ' + p.exitCode : '', p.result].filter(Boolean).join('\n')
      }
      if (kind === 'approval')
        text = [p.text, ...(p.fields || []).map((f) => f.label), p.reason].filter(Boolean).join('\n')
      if (kind === 'quota') text = '剩余 ' + Math.max(0, 100 - p.usedPercent) + '%'
      if (p.resetsAt > 0) text += ' · 预计恢复 ' + date(p.resetsAt * 1000)
      if (kind === 'reply') {
        try {
          const result = JSON.parse(text)
          if (result.status === 'needs_input') text = result.summary || '已请求用户补充信息'
          else if (result.status)
            text =
              [result.summary, result.reason, result.outputs != null && JSON.stringify(result.outputs, null, 2)]
                .filter(Boolean)
                .join('\n') || text
        } catch {
          /* 单次脚本可返回普通文本。 */
        }
      }
      const body = `<pre>${esc(text)}</pre>`
      return `<article class="agent-entry event-${esc(kind)}" data-event="${id}"><div class="row"><b>${esc(label)}</b><small>${stamp(createdAt)}</small></div>
      ${text && (kind === 'tool' || text.length > 800) ? `<details><summary>${esc(text.split('\n')[0].slice(0, 96))}</summary>${body}</details>` : text ? body : ''}</article>`
    })
    .join('')
}

function detailPage(c) {
  const info = c.detail.call || {}
  const req = info.requested || {}
  const report = info.reported || {}
  const attrs = `data-id="${c.stepId}"`
  const controls = `<div class="row wrap">
    ${(c.resumable || c.live) && !c.ending && !c.requestId ? button('agent-input', c.live ? '立即发送' : '补充要求', '', 'btn primary', attrs) : ''}
    ${c.requestId ? button('answer', '处理请求', 'inbox', 'btn primary', `data-id="${esc(c.requestId)}"`) : ''}
    ${(c.phase === 'calling' || c.requestId || c.status === 'delayed') && !c.ending ? button('agent-end', '结束本次调用', 'stop', 'btn', attrs) : ''}
    ${!c.finishedAt ? button('agent-stop', '停止整次执行', '', 'btn danger', attrs) : ''}</div>`
  const activeRequest = c.requestId && events.findLast((event) => event.payload.requestId === c.requestId)
  const session = c.session
    ? actionLink(
        'agent-calls?session=' + encodeURIComponent(c.session) + '&status=all',
        '同会话调用',
        'session',
        'text-btn'
      )
    : ''
  const history = events.length
    ? timeline(events)
    : `<pre>${esc([req.prompt, c.detail.outputs?.raw].filter(Boolean).join('\n') || (c.finishedAt ? '没有可用的对话记录' : '等待客户端返回消息'))}</pre>`
  return `<section class="agent-page stack"><div class="row spread wrap">${actionLink(route(), '全部调用', 'left', 'text-btn')}
    ${actionLink('run/' + c.runId + '/' + c.stepId, '查看蓝图步骤', 'network', 'text-btn')}</div>
    <header class="row spread wrap"><div class="stack"><div class="row wrap"><h1>${esc(title(c))}</h1>${status(c)}</div>
      <small>${esc(c.projectName)} / ${esc(c.blueprintName)} v${c.version} · #${c.stepId}</small></div>${controls}</header>
    ${c.reason ? `<p class="notice">${esc(c.reason)}</p>` : ''}
    ${activeRequest ? `<section class="notice"><strong>${activeRequest.kind === 'approval' ? '进程仍在运行，等待你处理' : '等待你回答'}</strong><pre>${esc(activeRequest.payload.fields?.map((f) => f.label).join('\n') || activeRequest.payload.text)}</pre></section>` : ''}
    <div class="agent-grid"><section class="panel agent-feed">
      <div class="row spread"><h2>对话与操作</h2>${session}</div>
      ${['gemini', 'claude'].includes(c.provider) ? '<p class="hint">此客户端在每轮结束后返回结果，运行时可查看已有日志。</p>' : ''}
      <div class="agent-events" role="log" aria-label="对话与操作">${history}</div>
      <button class="btn compact" data-do="agent-latest" hidden>查看新消息 ↓</button>
    </section>
    <aside class="stack"><section class="panel stack"><h2>调用详情</h2>
      ${[
        ['代理', c.profile || (c.provider ? providerName(c.provider) : '等待分配')],
        ['节点', c.nodeId],
        ['请求模型', req.effectiveModel || req.agent?.model || '客户端默认'],
        ['实际模型', report.model || '未提供'],
        ['供应商', req.supplier?.name || '原生配置'],
        ['执行轮次', c.round || report.calls || '—'],
        ['开始时间', c.startedAt ? date(c.startedAt) : '排队中'],
        ['最近活动', date(c.updatedAt)],
        ['实际调用耗时', report.durationMs != null ? callDuration(report.durationMs) : '未上报'],
        ['词元用量', report.usage?.totalTokens ?? '未提供'],
        ['工作目录', req.directory],
      ]
        .map(([k, v]) => `<div><small>${k}</small><div>${esc(v ?? '—')}</div></div>`)
        .join('')}
      ${c.source ? actionLink('agent-calls/' + c.source, '查看交接来源', 'robot', 'text-btn') : ''}
      ${c.tasks.map((t) => actionLink('task/' + t.id, t.title, 'board', 'text-btn')).join('')}</section>
      ${c.detail.logs?.length ? `<details class="panel"><summary>运行日志</summary><pre>${esc(c.detail.logs.map((l) => l.message).join('\n'))}</pre></details>` : ''}</aside></div></section>`
}

export async function render(main, first) {
  const hash = location.hash
  if (!S.id) {
    const q = new URLSearchParams(S.query)
    if (!q.has('status')) q.set('status', 'active')
    if (q.get('status') === 'all') q.delete('status')
    const list = await request('agent-calls?' + q)
    if (hash === location.hash) main.innerHTML = listPage(list)
    return
  }
  if (first || String(current?.stepId) !== S.id) {
    cursor = 0
    events = []
  }
  const path = 'agent-calls/' + S.id
  const c = await request(path)
  const count = events.length
  const unread = !first && main.querySelector('[data-do="agent-latest"]')?.hidden === false
  for (;;) {
    const batch = await request(path + '/events?after=' + cursor)
    if (hash !== location.hash) return
    events.push(...batch.items)
    cursor = batch.nextAfter
    if (!batch.hasMore) break
  }
  current = c
  const prev = !first && main.querySelector('.agent-events')
  const scroll = prev?.scrollTop
  const follow = !prev || prev.scrollHeight - prev.clientHeight - scroll < 40
  const logsOpen = !first && main.querySelector('.agent-grid aside details[open]')
  const open = [...main.querySelectorAll('.agent-entry details[open]')].map(
    (el) => el.closest('article').dataset.event
  )
  main.innerHTML = detailPage(c)
  const feed = main.querySelector('.agent-events')
  for (const id of open) feed.querySelector(`[data-event="${id}"] details`)?.setAttribute('open', '')
  if (logsOpen) main.querySelector('.agent-grid aside details')?.setAttribute('open', '')
  feed.scrollTop = follow ? feed.scrollHeight : scroll
  main.querySelector('[data-do="agent-latest"]').hidden = follow || (!unread && count === events.length)
}

export async function refreshModule(main, changes) {
  if (changes.projects.size || (S.id ? changes.steps.has(Number(S.id)) : changes.steps.size))
    await render(main, false)
}
export function change(el) {
  if (!el.dataset.callFilter) return
  const q = new URLSearchParams(S.query)
  q.delete('before')
  if (el.value) q.set(el.dataset.callFilter, el.value)
  else q.delete(el.dataset.callFilter)
  location.hash = route('', q)
}
export const actions = {
  'agent-latest': (_, el) => {
    const feed = document.querySelector('.agent-events')
    feed.scrollTop = feed.scrollHeight
    el.hidden = true
  },
  'agent-input': ({ id }) => {
    const immediate = current.live
    modalForm(
      immediate ? '发送给正在工作的代理' : '结束当前轮并补充要求',
      (immediate ? '' : '<p>当前进程将结束，已有修改会保留。新的要求将在原会话中继续处理。</p>') +
        '<label>补充要求<textarea required name="text" rows="4"></textarea></label>',
      immediate ? '立即发送' : '结束当前轮并继续',
      async (data) => {
        await post('agent-calls/' + id + '/input', { text: data.get('text'), immediate })
        toast(immediate ? '客户端已接收' : '正在切换到下一轮')
      }
    )
  },
  'agent-end': async ({ id }) => {
    if (
      !(await confirmAction(
        '结束本次调用？',
        '蓝图将按失败出口继续，可能再次调用代理。已经写入的文件会保留。',
        '结束调用'
      ))
    )
      return
    await post('agent-calls/' + id + '/end')
    changed(current.projectId)
  },
  'agent-stop': async () => {
    const c = current
    if (!(await confirmAction('停止整次执行？', '此次执行的其他分支也会停止。', '停止执行'))) return
    await post('runs/' + c.runId + '/stop')
    toast('已停止执行')
    changed(c.projectId)
  },
}
