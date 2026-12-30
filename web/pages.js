import { icon } from './icons.js'
import {
  state,
  $,
  esc,
  jsonPanel,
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
  badge,
  graphName,
  taskEvents,
  documentEvents,
  documentRoute,
  statusNames,
  fileSize,
} from './ui.js'
import { recordQueue, requestButton } from './board.js'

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

function taskLinks(ids) {
  if (!ids.length) return '<small>未关联任务</small>'
  return ids.map((id) => {
    const task = state.cards.find((c) => c.task.id === id)?.task
    return task ? actionLink('task/' + id, '#' + id + ' ' + task.title, 'file', 'text-btn')
      : `<small>任务 #${id} 已删除</small>`
  }).join('')
}

export function requestsPage() {
  const list = state.requests.filter((q) => q.projectId === state.project?.id)
  const prompts = {
    breakpoint: '执行已暂停，请检查数据',
    buttons: '请选择下一步',
    input: '请填写信息',
    choice: '请选择条目',
  }
  const header = `<div class="page-title"><div class="title-group"><h1>待处理</h1><span class="total">${list.length}</span></div>
    ${button('reload', '刷新', 'refresh')}</div>`
  if (!list.length) return header + empty('inbox', '没有待处理的请求',
    '当前项目的蓝图需要输入或选择时，请求会出现在这里。', actionLink('board', '返回看板', 'board'))
  const kind = (q) => ({ breakpoint: '断点', buttons: '选择下一步', input: '填写信息' }[q.kind] || (q.multiple ? '多选' : '单选'))
  const title = (q) => esc(q.prompt || prompts[q.kind])
  const entry = (q, index) => {
    const trail = state.style === 'd'
      ? `<div class="row work-path">步骤 ${q.stepId}${icon('arrow', 16)}${badge('waiting', kind(q))}${icon('arrow', 16)}继续执行</div>` : ''
    const number = state.style === 'c' ? `<span class="work-num">${String(index + 1).padStart(2, '0')}</span>` : ''
    return `<article class="panel work-request">
      <div class="stack">${trail}<div class="row">${number}<h2>${title(q)}</h2></div>
      <div class="row wrap">${trail ? '' : badge('waiting', kind(q))}<time>${date(q.createdAt)}</time>
        ${q.multiple ? `<small>选择 ${q.min} 至 ${q.max} 项</small>` : ''}${taskLinks(q.taskIds)}</div>
      </div>
      <div class="actions wrap">${actionLink('run/' + q.runId + '/' + q.stepId, '查看执行', 'network', 'btn compact')}
        ${requestButton(q.id, q.kind === 'breakpoint' ? '查看断点' : '现在回答')}</div></article>`
  }
  if (state.style === 'b' || state.style === 'e')
    return header + recordQueue(list, (q) => q.id, (q) => `<span class="row">${badge('waiting', kind(q))}
      <time>${date(q.createdAt)}</time></span><b>${title(q)}</b>`, entry)
  return header + `<div class="work-requests">${list.map(entry).join('')}</div>`
}

export function historyPage(data) {
  const q = state.query,
    events = q.has('events')
  const options = (field, all, items) =>
    option('', all, q.get(field)) + items.map((p) => option(p.id, p.name, q.get(field))).join('')
  const monitor = state.page === 'monitor'
  const picker = monitor
    ? `<div class="row wrap monitor-picker"><span class="muted">监控范围</span>
        <select id="monitor-project" aria-label="监控项目">${options('projectId', '所有项目', state.projects)}</select></div>`
    : ''
  const tabs = [['history', '执行明细'], ['history?events=1', '按事件分组'], ['calls', '调用记录'], ['artifacts', '产物'], ['monitor', '运行监控']]
  const selected = state.page === 'history' && events ? 'history?events=1' : state.page
  const header = `<div class="page-title"><h1>${monitor ? '运行监控' : '执行记录'}</h1>${button('reload', '刷新', 'refresh')}</div>
 <div class="toolbar history-bar">${picker}<div class="tabs">
 ${tabs.map(([route, name]) => `<a href="#${route}" ${route === selected ? 'aria-current="page"' : ''}>${name}</a>`).join('')}</div></div>`
  if (monitor) return header + '<div id="monitor"></div>'
  if (state.page === 'artifacts') return header + artifactList(data)
  if (state.page === 'calls') {
    if (state.id) return header + callDetail(data)
    const filter = select('call-operation', '按操作筛选', options('operationId', '全部操作', state.catalog.operations))
    const calls = data.length ? `<div class="history-list">${data.map(c =>
      `<a class="history-row" href="#calls/${esc(c.callId)}">
        <span class="event-icon ${esc(c.status)}">${icon('bolt')}</span>
        <span><b>${esc(c.operationName)}</b>
          <span class="summary run-context"><time>${date(c.createdAt)}</time>${esc(callSource(c))}<code>${esc(c.callId)}</code>
            ${c.externalId ? '<span>外部编号 ' + esc(c.externalId) + '</span>' : ''}
            ${c.progress ? '<span>' + esc(c.progress.percent) + '% ' + esc(c.progress.message) + '</span>' : ''}
          </span></span>${badge(c.status)}</a>`).join('')}</div>`
      : empty('bolt', '暂无调用记录', '手动执行、在线试调和外部调用的结果会出现在这里。', actionLink('operations', '查看操作', 'bolt'))
    return header + `<div class="history-work"><div class="history-filters">${filter}</div>${calls}</div>`
  }
  const statuses = ['', 'queued', 'running', 'waiting', 'completed', 'failed', 'stopped'].map((key) =>
    `<label class="history-option"><input type="radio" name="status" value="${key}" ${(q.get('status') || '') === key ? 'checked' : ''}>
      <span>${statusNames[key] || '全部状态'}</span></label>`).join('')
  const filters = events
    ? '<input type="hidden" name="events" value="1">' +
      select('operationId', '操作', options('operationId', '全部事件', state.catalog.operations))
    : select('blueprintId', '蓝图', options('blueprintId', '全部蓝图', state.blueprints)) +
      `<fieldset class="history-status"><legend>执行状态</legend>${statuses}</fieldset>`
  const dates = `<div class="row wrap history-dates">
    ${input('taskId', '任务编号', q.get('taskId'), 'type="number" min="1" placeholder="编号"')}
    ${input('from', '开始日期', q.get('from'), 'type="date"')}
    ${input('to', '结束日期', q.get('to'), 'type="date"')}</div>`
  const more = state.style === 'd' ? `<details class="values" ${['taskId', 'from', 'to'].some((k) => q.has(k)) ? 'open' : ''}>
    <summary>按任务编号或日期筛选</summary>${dates}</details>` : dates
  return header + `<div class="history-work"><form class="history-filters">
    ${filters}${events ? '' : more}
    <div class="row"><button class="btn compact primary" type="submit">${icon('filter', 15)}筛选</button>
    ${actionLink('history' + (events ? '?events=1' : ''), '重置', '', 'text-btn')}</div></form>
    <div id="history"></div></div>`
}

function callSource(call) {
  return ({ user: '用户触发', external: call.appName || '外部应用', blueprint: '蓝图触发', test: '在线试调' })[call.callSource || call.source]
}

function callDetail(call) {
  const { progress, error } = call
  return `<div class="stack">
    <section class="panel stack">
      <div class="row spread wrap"><div class="row wrap"><h2>${esc(call.operationName)}</h2>${badge(call.status)}</div>
        ${actionLink('calls?operationId=' + call.operationId, '同一操作的调用', 'history', 'text-btn')}</div>
      ${progress ? `<div class="row wrap call-progress"><progress aria-label="执行进度" max="100" value="${esc(progress.percent)}"></progress>
        <span>${esc(progress.percent)}%</span><span>${esc(progress.message)}</span></div>` : ''}
      ${error ? `<p class="notice warning">${esc(error.message)} <code>${esc(error.code)}</code></p>` : ''}
      <dl>
        <dt>调用编号</dt><dd><code>${esc(call.callId)}</code></dd>
        <dt>来源</dt><dd>${esc(callSource(call))}</dd>
        ${call.externalId ? '<dt>外部编号</dt><dd>' + esc(call.externalId) + '</dd>' : ''}
        <dt>发起时间</dt><dd>${date(call.createdAt)}</dd><dt>最后更新</dt><dd>${date(call.updatedAt)}</dd>
        ${call.taskIds?.length ? '<dt>关联任务</dt><dd class="row wrap">' + call.taskIds.map(id => actionLink('task/' + id, '#' + id, 'board', 'text-btn')).join('') + '</dd>' : ''}
      </dl>
      ${call.historyCleared ? '<small>执行和触发事件记录已清理</small>' : `<div class="row wrap">
        ${call.runId ? actionLink('run/' + call.runId, graphName(call.blueprintId) + ' v' + call.version + ' · 查看执行', 'network', 'btn compact') : ''}
        ${call.eventId ? actionLink('event/' + call.eventId, '查看触发事件', 'bolt', 'btn compact') : ''}
        ${call.status === 'waiting' ? actionLink('requests', '查看待处理', 'inbox', 'btn primary compact') : ''}
      </div>`}
    </section>
    ${call.result != null ? '<section class="panel stack"><h2>返回结果</h2><pre class="path">' + esc(JSON.stringify(call.result, null, 2)) + '</pre></section>' : ''}
    ${call.files?.length ? '<h2>返回的产物</h2>' + artifactList(call.files) : ''}
  </div>`
}

function artifactList(files) {
  if (!files.length) return empty('download', '暂无产物', '蓝图生成的产物会出现在这里。')
  return `<div class="history-list">${files.map(file => `<div class="history-row artifact-row">
    <span class="event-icon">${icon('file')}</span>
    <div><b title="${esc(file.name)}">${esc(file.name)}</b><div class="row wrap">
      <small>${fileSize(file.size)}</small>
      ${file.createdAt ? '<time>' + date(file.createdAt) + '</time>' : ''}
      ${file.historyCleared ? '<small>执行记录已清理</small>' : file.runId ? actionLink('run/' + file.runId, '查看执行', 'network', 'text-btn') : ''}
      ${(file.taskIds || []).map(id => actionLink('task/' + id, '任务 #' + id, '', 'text-btn')).join('')}
    </div><small>SHA-256 · ${esc(file.sha256)}</small></div>
    <a href="/api/v1/artifacts/${encodeURIComponent(file.id)}/download" download class="btn compact" aria-label="下载 ${esc(file.name)}">${icon('download', 16)}下载</a>
  </div>`).join('')}</div>`
}
export function eventName(ev) {
  return ev.operationName || taskEvents[ev.kind] || documentEvents[ev.kind] || '触发事件'
}
function group({ event: ev, runs }, single = false) {
  const title = eventName(ev)
  const doc = ev.document || (documentEvents[ev.kind] && (ev.after || ev.before))
  const task = !doc && (ev.task || ev.after || ev.before)
  const entries = new Map()
  for (const r of runs) {
    if (!entries.has(r.blueprintId)) entries.set(r.blueprintId, new Set())
    entries.get(r.blueprintId).add(r.entryId)
  }
  return `<section class="panel event-group stack">
 <div class="stack event-info"><div class="row spread wrap">
 ${single ? '' : actionLink('event/' + ev.id, title, 'bolt', 'link')}
 <div class="row wrap"><time>${date(ev.createdAt)}</time><small>${esc(callSource(ev))}</small>
 ${state.style === 'd' ? icon('arrow', 15) : ''}<small>${runs.length} 次执行</small>
 ${ev.parentRunId ? actionLink('run/' + ev.parentRunId + '/' + ev.parentStepId, '上游执行', 'network', 'text-btn') : ''}</div></div>
 ${task ? `<p>${!state.cards.some((c) => c.task.id === task.id) ? esc(task.title) + '（已删除）' : actionLink('task/' + task.id, '#' + task.id + ' ' + task.title, 'file', 'text-btn')}</p>` : ''}
 ${doc ? actionLink(documentRoute(ev.projectId, doc.id), doc.title + ' · v' + doc.version, 'file', 'text-btn') : ''}
 ${single ? jsonPanel('事件数据', ev) : ''}</div>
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

function historyQueue(items, events) {
  if (events) return recordQueue(items, (x) => x.event.id,
    ({ event, runs }) => `<b>${esc(eventName(event))}</b>
      <small>${date(event.createdAt)} / ${runs.length} 次执行</small>`,
    (item) => group(item))
  return recordQueue(items, (r) => r.id,
    (r) => `<span class="row">${badge(r.status)}<time>${date(r.createdAt)}</time></span>
      <b>${esc(graphName(r.blueprintId))} v${r.version}</b>
      <small>${r.taskIds.length ? '任务 #' + r.taskIds.join('、#') : '未关联任务'}</small>`,
    (r) => `<div class="stack panel"><div class="row spread"><h2>${esc(graphName(r.blueprintId))} v${r.version}</h2>${badge(r.status)}</div>
      <dl><dt>触发时间</dt><dd>${date(r.createdAt)}</dd>
      ${r.finishedAt ? `<dt>结束时间</dt><dd>${date(r.finishedAt)}</dd>` : ''}
      <dt>关联任务</dt><dd>${taskLinks(r.taskIds)}</dd>
      ${r.retryOf ? `<dt>重试来源</dt><dd>${actionLink('run/' + r.retryOf, '查看原执行', 'history', 'text-btn')}</dd>` : ''}</dl>
      <div class="row wrap">${actionLink('run/' + r.id, '打开执行画布', 'network', 'btn primary')}
        ${actionLink('event/' + r.eventId, '查看触发事件', 'bolt')}</div></div>`)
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
  let rows
  if (!items.length) rows = empty('history', '暂无执行记录', '可更换筛选条件，或在看板上触发操作。')
  else if (state.style === 'e') rows = historyQueue(items, events)
  else rows = `<div class="${events ? 'stack' : 'history-list'}">${items.map((x) => events ? group(x) : runRow(x)).join('')}</div>`
  target.innerHTML = rows +
    `<div class="pagination row">${first}${nextCursor ? actionLink('history?' + page, '下一页', 'right') : ''}</div>`
}

export function eventPage(data) {
  return `<div class="page-title"><h1>${esc(eventName(data.event))}</h1>${actionLink('history?events=1', '全部事件', 'history')}</div>
 <p class="subtitle">${esc(projectName(data.event.projectId))} / 本次触发</p>${group(data, true)}`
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
  const keys = state.page === 'files' || (state.page === 'documents' && state.id) ? [
    [state.page === 'documents' ? '保存文档' : '保存文件', 'Ctrl / ⌘ + S'],
    ['格式化文档', 'Shift + Alt / ⌥ + F'],
    ['查找', 'Ctrl / ⌘ + F'],
    ['替换', 'Ctrl + H / ⌥⌘F'],
    ['跳转到行', 'Ctrl + G'],
    ['切换自动换行', 'Alt / ⌥ + Z'],
    ['补全建议', 'Ctrl + Space'],
    ['切换行注释', 'Ctrl / ⌘ + /'],
    ['增加与减少缩进', 'Tab / Shift + Tab'],
    ['撤销与重做', 'Ctrl / ⌘ + Z / Shift + Z'],
    ['关闭窗口', 'Esc'],
  ] : [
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
    `<div class="modal-body shortcuts-list">${keys.map(([text, key]) => `<div class="row spread"><span>${text}</span><kbd>${key}</kbd></div>`).join('')}</div>
    <footer>${button('node-help', '蓝图节点手册', 'book', 'text-btn')}</footer>`,
    'small'
  )
}
