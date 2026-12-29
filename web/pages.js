import { icon } from './icons.js'
import {
  state,
  $,
  esc,
  button,
  empty,
  date,
  showModal,
  projectName,
  byID,
  actionLink,
  select,
  input,
  option,
  request,
  runRow,
  taskEvents,
  statusNames,
} from './ui.js'
import { projectPicker, requestButton } from './board.js'
import { jsonPanel } from './detail.js'

export function setupAgent(id) {
  const a = byID(state.providers, id)
  const supplier = byID(state.suppliers, a.defaultSupplierId)
  const key = supplier ? supplier.keyEnv : a.keyName
  const login = {codex:' login', claude:' auth login', gemini:'', opencode:' auth login'}[id]
  const managed = a.managed && a.executable === a.managed.executable
  const windows = a.executable?.includes('\\')
  const quote = (path) => "'" + path.replaceAll("'", windows ? "''" : "'\\''") + "'"
  let command = quote(a.executable || id)
  if (windows) {
    if (managed && a.executable.endsWith('.js')) command = quote(a.managed.node || 'node') + ' ' + command
    command = '& ' + command
  } else if (managed && a.managed.node) {
    command = 'PATH=' + quote(a.managed.node.slice(0, -5)) + ':"$PATH" ' + command
  }
  showModal(
    esc(a.name),
    `<div class="modal-body guide">
    <h3>使用密钥</h3>
    <p>${supplier ? '默认供应商为「' + esc(supplier.name) + '」。' : ''}${key ? '可在系统设置中保存密钥，也可以使用服务端环境变量。' : '当前供应商未指定密钥名称，可在供应商设置中修改。'}</p>
    ${key ? `<div>${button('key-edit', '设置 ' + esc(key), '', 'btn compact', `data-name="${esc(key)}"`)}</div>` : ''}
    <h3>使用客户端账号</h3>
    ${a.executable ? `<p>在看板运行环境中以同一用户执行以下命令${windows ? '（PowerShell）' : ''}。Docker 部署请在容器内执行。</p>
    <pre>${esc(command + login)}</pre>` : '<p>请先安装客户端，或在启动方案中指定程序路径。</p>'}
    <p>检测到程序不代表已登录。会话与上下文压缩由客户端管理。</p>
  </div><footer>${button('close', '知道了', '', 'btn primary')}</footer>`
  )
}

export function requestsPage() {
  const projectId = state.query.get('projectId')
  const list = state.requests.filter((q) => !projectId || q.projectId === projectId)
  const prompts = {
    breakpoint: '执行已暂停，请检查数据',
    buttons: '请选择下一步',
    input: '请填写信息',
    choice: '请选择条目',
  }
  return `<div class="page-title"><div class="title-group"><h1>待处理</h1><span class="total">${list.length}</span></div>${button('reload', '刷新', 'refresh')}</div>
 <p class="subtitle">${projectId ? esc(projectName(projectId)) + ' · ' + actionLink('requests', '查看所有项目', '', 'text-btn') : '所有项目中正在等待回答的请求。'} 稍后处理会保留当前进度。</p>
 ${
   list.length
     ? `<div class="stack">${list
         .map(
           (q) => `<article class="panel row spread wrap">
 <div class="stack"><h2>${esc(q.prompt || prompts[q.kind])}</h2>
 <span class="muted">${esc(projectName(q.projectId))} · ${date(q.createdAt)} · ${q.kind === 'breakpoint' ? '断点' : q.kind === 'buttons' ? '选择下一步' : q.kind === 'input' ? '填写信息' : q.multiple ? '多选' : '单选'}
 ${q.taskIds.map((id) => actionLink('task/' + id, '任务 #' + id, '', 'text-btn')).join(' ')}</span></div>
 <div class="actions">${actionLink('run/' + q.runId + '/' + q.stepId, '查看执行', 'network', 'btn compact')}${requestButton(q.id, q.kind === 'breakpoint' ? '查看断点' : '现在回答')}</div></article>`
         )
         .join('')}</div>`
     : empty('inbox', '没有待处理的请求', '蓝图需要输入或选择时，请求会出现在这里。')
 }`
}

export function historyPage() {
  const q = state.query,
    events = q.has('events')
  const options = (field, all, items) =>
    option('', all, q.get(field)) + items.map((p) => option(p.id, p.name, q.get(field))).join('')
  const monitor = state.page === 'monitor'
  const picker = monitor
    ? `<div class="project-switch"><label class="select-wrap">${icon('folder', 17)}
        <select id="monitor-project" aria-label="监控项目">${options('projectId', '所有项目', state.projects)}</select>${icon('down', 14)}</label></div>`
    : projectPicker()
  const tabs = [['history', '执行明细'], ['history?events=1', '按事件分组'], ['monitor', '运行监控']]
  const selected = monitor ? 2 : events ? 1 : 0
  const header = `<div class="page-title"><h1>执行记录</h1>${button('reload', '刷新', 'refresh')}</div>
 <div class="toolbar">${picker}<div class="tabs">
 ${tabs.map(([route, name], i) => `<a href="#${route}" ${i === selected ? 'aria-current="page"' : ''}>${name}</a>`).join('')}</div></div>`
  if (monitor) return header + '<div id="monitor"></div>'
  return header + `<form class="history-filters">
 ${
   events
     ? '<input type="hidden" name="events" value="1">' +
       select('operationId', '操作', options('operationId', '全部事件', state.catalog.operations))
     : select('blueprintId', '蓝图', options('blueprintId', '全部蓝图', state.blueprints)) +
       select(
         'status',
         '状态',
         options(
           'status',
           '全部状态',
           ['queued', 'running', 'waiting', 'completed', 'failed', 'stopped'].map((id) => ({
             id,
             name: statusNames[id],
           }))
         )
       ) +
       input('taskId', '任务编号', q.get('taskId'), 'type="number" min="1" placeholder="编号"') +
       input('from', '开始日期', q.get('from'), 'type="date"') +
       input('to', '结束日期', q.get('to'), 'type="date"')
 }
 <button class="btn compact" type="submit">${icon('filter', 15)}筛选</button>${actionLink('history' + (events ? '?events=1' : ''), '重置', '', 'text-btn')}</form>
 <div id="history"></div>`
}
export function eventName(ev) {
  return ev.operationName || taskEvents[ev.kind] || '触发事件'
}
function group({ event: ev, runs }, single = false) {
  const title = eventName(ev)
  const task = ev.task || ev.after || ev.before
  const entries = new Map()
  for (const r of runs) {
    if (!entries.has(r.blueprintId)) entries.set(r.blueprintId, new Set())
    entries.get(r.blueprintId).add(r.entryId)
  }
  return `<section class="panel event-group stack">
 <div class="row spread wrap">
 ${single ? '' : actionLink('event/' + ev.id, title, 'bolt', 'link')}
 <div class="row wrap"><small>${date(ev.createdAt)} · ${ev.source === 'user' ? '用户触发' : '蓝图触发'} · ${runs.length} 次执行</small>
 ${ev.parentRunId ? actionLink('run/' + ev.parentRunId + '/' + ev.parentStepId, '上游执行', 'network', 'text-btn') : ''}</div></div>
 ${task ? `<p>${!state.cards.some((c) => c.task.id === task.id) ? esc(task.title) + ' · 已删除' : actionLink('task/' + task.id, '#' + task.id + ' ' + task.title, 'file', 'text-btn')}</p>` : ''}
 ${single ? jsonPanel('事件数据', ev) : ''}
 ${
   runs.length
     ? `<div class="history-list">${runs
         .map((r) => {
           const ids = entries.get(r.blueprintId)
           return runRow(ids.size === 1 ? r : { ...r, entryNumber: [...ids].indexOf(r.entryId) + 1 })
         })
         .join('')}</div>`
     : '<small>该事件没有关联执行</small>'
 }</section>`
}

export async function renderHistory() {
  const target = $('#history')
  const q = new URLSearchParams(state.query)
  const events = q.has('events')
  q.delete('events')
  q.set('projectId', state.project.id)
  for (const key of ['from', 'to']) {
    if (!q.get(key)) continue
    const d = new Date(q.get(key) + 'T00:00:00')
    if (key === 'to') d.setDate(d.getDate() + 1)
    q.set(key, d.toISOString())
  }
  const { items, nextCursor } = await request((events ? 'events' : 'runs') + '?' + q)
  const page = new URLSearchParams(state.query)
  page.delete('cursor')
  const first = state.query.has('cursor') ? actionLink('history?' + page, '返回第一页') : ''
  page.set('cursor', nextCursor)
  const rows = items.map((x) => (events ? group(x) : runRow(x))).join('')
  target.innerHTML =
    (rows
      ? `<div class="${events ? 'stack' : 'history-list'}">${rows}</div>`
      : empty('history', '暂无执行记录', '可更换筛选条件，或在看板上触发操作。')) +
    `<div class="pagination row">${first}${nextCursor ? actionLink('history?' + page, '下一页', 'right') : ''}</div>`
}

export function eventPage(data) {
  return `<div class="page-title"><h1>${esc(eventName(data.event))}</h1>${actionLink('history?events=1', '全部事件', 'history')}</div>
 <p class="subtitle">${esc(projectName(data.event.projectId))} · 本次触发</p>${group(data, true)}`
}
export function systemInfo(online) {
  const { data } = state
  const fields = [
    ['当前账号', state.session?.local ? '本机免登录' : state.session?.username || '正在读取'],
    ['连接状态', online ? '已连接' : '正在重连'],
    ['待处理', state.requests.length + ' 个请求'],
    ['运行中代理', data.activeAgents + ' / ' + data.concurrency],
    ['单次调用时限', data.timeout],
    ['当前版本', data.version],
  ]
  showModal(
    '运行状态',
    `<div class="modal-body"><dl>${fields.map(([k, v]) => `<dt>${k}</dt><dd>${esc(v)}</dd>`).join('')}</dl></div>
     <footer><a href="#monitor" data-do="close" class="btn primary">${icon('activity', 17)}运行监控</a></footer>`,
    'small'
  )
}

export function keyboardHelp() {
  const keys = [
    ['新建任务', 'C'],
    ['搜索任务', '/'],
    ['提交任务', 'Ctrl / ⌘ + Enter'],
    ['保存蓝图', 'Ctrl / ⌘ + S'],
    ['撤销与重做', 'Ctrl / ⌘ + Z / Shift + Z'],
    ['关闭窗口', 'Esc'],
    ['键盘快捷键', '?'],
  ]
  showModal(
    '键盘快捷键',
    `<div class="modal-body shortcuts-list">${keys.map(([text, key]) => `<div class="row spread"><span>${text}</span><kbd>${key}</kbd></div>`).join('')}</div>`,
    'small'
  )
}
