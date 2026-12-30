import { icon } from './icons.js'
import { viewKey } from './appearance.js'
import {
  state as S,
  moduleEnabled,
  $,
  $$,
  esc,
  date,
  stages,
  relative,
  button,
  iconButton,
  actionLink,
  showModal,
  empty,
  graphName,
  statusNames,
  targetNames,
  byID,
  badge,
  patch,
  changed,
  toast,
} from './ui.js'

export function onboarding() {
  const agents = moduleEnabled('agent')
  return `<section class="welcome">
 <div><h2>从一个项目开始</h2>
 <p>新建空白项目、打开已有目录，或克隆 Git 仓库。写下需求后，用蓝图自动处理任务。</p>
 <div class="actions">${button('project-new', '新建项目', 'plus', 'btn primary')}
 ${agents ? actionLink('agents', '配置代理', 'robot', 'link') : ''}</div></div>
 <img src="/welcome.svg" width="590" height="212" alt=""></section>
 <div class="work-lanes intro">${stages.map((s, i) => lane(s, [], [agents ? '添加需求，或从项目盘点导入' : '添加需求', '跟踪进度，处理待办', '检查成果，归档已完成的任务'][i])).join('')}</div>`
}
function trigger(op, taskId, short = false, documentId = '') {
  return button(
    'trigger',
    esc(op.name) + (op.listenerCount ? '' : short ? '（未关联）' : '<small>未关联有效蓝图</small>'),
    'bolt',
    short ? 'btn compact' : 'operation-link',
    `data-op="${esc(op.id)}" data-task="${taskId || ''}" data-document-id="${esc(documentId)}"`
  )
}
export function operationButtons(taskId) {
  const list = S.catalog.operations.filter((o) => o.target === (taskId ? 'task' : 'project'))
  const pinned = list
    .filter((o) => o.pinned || list.length <= 3)
    .map((op) => trigger(op, taskId, true))
    .join('')
  const more = list.length > 3 && list.some((o) => !o.pinned)
    ? button('op-list', taskId ? '全部任务操作' : '全部项目操作', 'grid', 'btn compact', `data-task="${taskId || ''}"`)
    : ''
  return `<div class="actions op-list">${pinned}${more}${actionLink('operations', '管理操作', 'settings', 'text-btn')}</div>`
}
export function documentOperationMenu(doc) {
  const pinned = S.catalog.operations.filter((o) => o.target === 'document' && o.pinned)
  return pinned.map((op) => trigger(op, null, true, doc.id)).join('') +
    button('op-list', '文档操作', 'bolt', 'btn compact', `data-document-id="${esc(doc.id)}"`)
}
export function operationMenu(taskId, documentId) {
  const target = documentId ? 'document' : taskId ? 'task' : 'project'
  const list = S.catalog.operations.filter((o) => o.target === target)
  showModal(
    targetNames[target] + '操作',
    `<div class="modal-body stack">${list.map((op) => trigger(op, taskId, false, documentId)).join('') || '<p class="hint">还没有操作。新建后可在蓝图中添加同名事件。</p>'}</div>
 <footer>${actionLink('operations', '管理操作', 'settings')}${actionLink('blueprints', '编辑蓝图', 'network')}</footer>`
  )
}

let lastBoard
export function renderBoard() {
  const group = { c: '按状态分组', d: '进度', e: '收件箱' }[S.style] || '看板'
  const title = { c: '任务清单', d: '任务进度', e: '任务收件箱' }[S.style] || '任务看板'
  const tabs = [['board', group], ['list', '列表']].map(([view, label]) =>
    button('view', label, '', 'work-tab', `data-view="${view}" aria-pressed="${!S.archived && S.view === view}"`)
  ).join('')
  const profile = byID(S.profiles, S.project.defaultProfileId)
  const html = `<div class="page-title board-title wrap">
    <div class="title-group"><h1>${S.archived ? '已归档' : S.view === 'list' ? '任务列表' : title}</h1><span class="total" id="total"></span></div>
    <div class="actions wrap">${S.archived
      ? button('archive-view', '返回任务', 'left')
      : operationButtons() + button('new', '新建任务', 'plus', 'btn primary')}</div>
  </div>
  <div class="work-bar row wrap">
    <div class="row work-tabs" role="group" aria-label="任务视图">${tabs}
      ${button('archive-view', '已归档', '', 'work-tab', `aria-pressed="${S.archived}"`)}
    </div>
    <span class="space"></span>
    <label class="search">${icon('search', 16)}<input type="search" id="search" autocomplete="off" aria-label="搜索任务" placeholder="搜索标题、内容或编号"><kbd>/</kbd></label>
  </div>
  <div class="work-notes row wrap">${S.blueprints.some((h) => h.enabled && !h.problem) ? '' : actionLink('blueprints', '暂无蓝图接收事件，管理蓝图')}
    ${!moduleEnabled('agent') ? '' : !S.project.defaultProfileId ? button('project-edit', '设置默认代理') : profile?.value.provider === 'api' ? actionLink('agents', '默认代理已停用，更换代理') : ''}</div>
  <section id="tasks" aria-label="项目任务"></section>`
  // 后台刷新仅更新卡片时保留搜索框和输入焦点。
  if (!$('#tasks') || lastBoard !== html) $('#main').innerHTML = lastBoard = html
  const search = $('#search')
  if (search.value !== S.search) search.value = S.search
  renderTasks()
}

export function requestButton(id, label = '待回答') {
  return button('answer', esc(label), 'inbox', 'pending-btn', `data-id="${esc(id)}"`)
}

export function taskStatus(task) {
  return `<div class="task-status" role="group" aria-label="任务状态">${stages.map((s) =>
    button('move-task', s.title, s.icon, 'status-choice',
      `data-id="${task.id}" data-status="${s.id}" aria-pressed="${task.status === s.id}"`)
  ).join('')}</div>`
}

function taskTime(t) {
  return `<time title="${date(t.updatedAt)}" data-time="${t.updatedAt}">${relative(t.updatedAt)}</time>`
}

function running(r) {
  const name = graphName(r.blueprintId)
  return `<a class="run-chip" href="#run/${r.id}" title="${esc(name)}，${statusNames[r.status]}">
    ${icon('network', 14)}<span>${esc(name)}</span>${badge(r.status)}</a>`
}

function card({ task: t, requestIds, activeRuns }, operations) {
  const number = `<span class="card-id">#${t.id}</span>`
  const time = taskTime(t)
  const list = S.view === 'list' || S.archived
  const ask = requestIds.length ? requestButton(requestIds[0], requestIds.length > 1 ? requestIds.length + ' 待回答' : '回答请求') : ''
  const pins = operations.filter((op) => op.pinned).map((op) => trigger(op, t.id, true)).join('')
  const activity = `<div class="work-activity">${ask}${activeRuns.map(running).join('')}${pins}</div>`
  const edit = iconButton('edit', '编辑任务', 'edit', `data-id="${t.id}"`)
  const more = operations.length ? iconButton('op-list', '任务操作', 'bolt', `data-task="${t.id}"`) : ''
  const controls = `<div class="card-controls">${S.archived ? button('archive', '恢复', 'undo', 'btn compact', `data-id="${t.id}"`) : edit + more}</div>`
  const title = `<span class="card-title">${esc(t.title)}</span>`
  if (list) return `<article class="work-row"><a href="#task/${t.id}" class="row">${number}${title}</a>
    ${badge(t.status)}${activity}${time}${controls}</article>`
  const prompt = S.style === 'd' && byID(S.requests, requestIds[0])?.prompt
  const summary = prompt || t.content
  const content = `<a href="#task/${t.id}" class="card-content" draggable="false">${title}
    ${summary && S.style !== 'b' ? `<span class="card-description${prompt ? ' question' : ''}">${esc(summary)}</span>` : ''}</a>`
  let body
  if (S.style === 'c') body = number + content + activity + time + controls
  else if (S.style === 'b')
    body = `<div class="row">${number}${content}${controls}</div><div class="row spread">${activity}${time}</div>`
  else if (S.style === 'd')
    body = `<div class="row">${number}${time}${controls}</div>${content}${activity}`
  else body = `<div class="row">${number}${controls}</div>${content}<div class="row spread">${activity}${time}</div>`
  return `<article class="card${ask ? ' needs-answer' : ''}" draggable="true" data-id="${t.id}">${body}</article>`
}

function lane(s, list, tip) {
  const symbol = S.style === 'c' ? `<i>0${stages.indexOf(s) + 1}</i>` : icon(s.icon, 17)
  return `<section class="lane ${s.id}" data-stage="${s.id}">
    <div class="lane-head"><span class="stage-symbol">${symbol}</span><h2>${s.title}</h2>
      <span class="lane-count">${list.length}</span><div class="space"></div>
      ${S.project ? iconButton('new', '添加' + s.title + '任务', 'plus', `data-status="${s.id}"`) : ''}</div>
    <div class="cards">${list.join('') || `<p class="hint">${tip || '暂无任务'}</p>`}</div>
  </section>`
}

function taskPreview({ task: t, requestIds, activeRuns }) {
  const requests = requestIds.map((id) => {
    const q = byID(S.requests, id)
    return `<div class="work-decision row spread"><b>${esc(q?.prompt || '执行正在等待答复')}</b>${requestButton(id, '现在回答')}</div>`
  }).join('')
  return `<div class="row spread"><span class="card-id">#${t.id}</span>${taskTime(t)}</div>
    <h2>${esc(t.title)}</h2>${t.content ? `<p class="work-text">${esc(t.content)}</p>` : ''}
    <div class="row wrap work-state"><b>任务状态</b>${taskStatus(t)}</div>
    ${requests}${activeRuns.map(running).join('')}
    <div class="actions wrap">${actionLink('task/' + t.id, '查看详情', 'file', 'btn primary')}
      ${button('edit', '编辑任务', 'edit', 'btn', `data-id="${t.id}"`)}
      ${button('archive', '归档', 'inbox', 'text-btn', `data-id="${t.id}"`)}</div>
    ${operationButtons(t.id)}`
}

function taskInbox(cards) {
  if (S.page === 'task') S.focusTaskId = Number(S.id)
  const active = cards.find(({ task }) => task.id === S.focusTaskId) ||
    cards.find((c) => c.requestIds.length) || cards.find((c) => c.task.status === 'doing') || cards[0]
  S.focusTaskId = active.task.id
  const queue = [stages[1], stages[0], stages[2]].map((s) => lane(s, cards
    .filter(({ task }) => task.status === s.id)
    .map(({ task: t, requestIds, activeRuns }) => {
      const state = requestIds.length ? badge('waiting', '待回答') : activeRuns.length ? badge(activeRuns[0].status) : taskTime(t)
      return button('pick-task', `<span class="card-id">#${t.id}</span><strong>${esc(t.title)}</strong>${state}`,
        '', 'card work-pick', `data-id="${t.id}" draggable="true" aria-pressed="${t === active.task}"`)
    }))).join('')
  return `<div class="work-inbox"><div class="work-queue">${queue}</div>
    <section class="work-focus stack panel">${taskPreview(active)}</section></div>`
}

function progressTrail(cards) {
  const waiting = cards.find((c) => c.requestIds.length)
  const q = byID(S.requests, waiting?.requestIds[0])
  if (q) {
    const run = byID(waiting.activeRuns, q.runId)
    return `<div class="work-trail row wrap">
      ${actionLink('run/' + q.runId + '/' + q.stepId, graphName(run?.blueprintId) + ' / 步骤 ' + q.stepId, 'network', 'text-btn')}
      ${icon('arrow', 16)}${requestButton(q.id, q.prompt || '回答请求')}${icon('arrow', 16)}<span>继续执行</span></div>`
  }
  const done = cards.filter((c) => c.task.status === 'done').length
  return `<div class="work-trail row"><b>完成进度</b><progress value="${done}" max="${cards.length}"></progress>
    <span>已完成 ${done} / ${cards.length}</span></div>`
}

function recentRuns() {
  const rows = S.recentRuns.map((r) => `<a class="work-log" href="#run/${r.id}">
    <time>${date(r.createdAt)}</time>${badge(r.status)}
    <b>${esc(graphName(r.blueprintId))} <small>v${r.version}</small></b>
    <span>${r.taskIds.length ? '任务 #' + r.taskIds.join('、#') : '未关联任务'}</span>${icon('right', 14)}</a>`).join('')
  return `<section class="work-output"><div class="row spread"><h2 class="row">${icon('terminal', 17)}最近执行</h2>
    ${actionLink('history', '查看全部', 'right', 'text-btn')}</div>${rows || '<p class="hint">暂无执行记录</p>'}</section>`
}

export function renderTasks() {
  const holder = $('#tasks')
  const query = S.search.trim().toLowerCase().replace(/^vk-(?=\d)/, '#')
  const cards = S.cards.filter(({ task }) => !!task.archivedAt === S.archived)
  const visible = cards.filter(({ task: t }) =>
    !query || [t.title, t.content, '#' + t.id].join(' ').toLowerCase().includes(query))
  $('#total').textContent = visible.length + (query ? ' / ' + cards.length : '')
  if (!visible.length && (query || S.archived || S.view === 'list' || S.style === 'e')) {
    holder.innerHTML = query
      ? empty('search', '没有符合条件的任务', '', button('clear', '清除搜索'))
      : S.archived
        ? empty('inbox', '没有已归档的任务', '归档会保留原来的任务状态。', button('archive-view', '返回任务'))
        : empty('list', '还没有任务', '', button('new', '新建任务', 'plus'))
    return
  }
  const operations = S.catalog.operations.filter((op) => op.target === 'task')
  const render = (item) => card(item, operations)
  if (S.view === 'list' || S.archived) {
    holder.innerHTML = `<div class="work-table"><div class="work-row muted">
      <span>编号和标题</span><span>状态</span><span>执行与操作</span><span>更新</span><span>操作</span>
      </div>${visible.map(render).join('')}</div>`
  } else if (S.style === 'e') {
    holder.innerHTML = taskInbox(visible)
  } else {
    const lanes = stages.map((s) => lane(s, visible.filter(({ task }) => task.status === s.id).map(render))).join('')
    holder.innerHTML = (S.style === 'd' && visible.length ? progressTrail(visible) : '') +
      `<div class="work-lanes">${lanes}</div>` + (S.style === 'b' ? recentRuns() : '')
  }
}

// 同一页面只有一个记录队列，选择时只更新右侧，保留左侧滚动位置和键盘焦点。
let selectedRecord, previewRecord
export function recordQueue(items, key, label, preview) {
  const current = items.find((item) => String(key(item)) === selectedRecord) || items[0]
  previewRecord = (id) => preview(items.find((item) => String(key(item)) === id))
  const options = items.map((item) => button('pick-record', label(item), '', 'record-pick',
    `data-id="${esc(key(item))}" aria-pressed="${current === item}"`)).join('')
  return `<div class="record-split"><div class="record-queue">${options}</div>
    <section class="record-preview">${preview(current)}</section></div>`
}

export const workActions = {
  'archive-view': () => {
    S.archived = !S.archived
    S.search = ''
    renderBoard()
  },
  view: ({ view }) => {
    if (S.archived) S.search = ''
    S.archived = false
    S.view = view
    localStorage.setItem(viewKey(S.style), view)
    renderBoard()
  },
  'pick-record': ({ id }, el) => {
    selectedRecord = id
    $('.record-pick[aria-pressed=true]').setAttribute('aria-pressed', 'false')
    el.setAttribute('aria-pressed', 'true')
    $('.record-preview').innerHTML = previewRecord(id)
  },
  'pick-task': ({ id }, el) => {
    S.focusTaskId = Number(id)
    $('.work-pick[aria-pressed=true]').setAttribute('aria-pressed', 'false')
    el.setAttribute('aria-pressed', 'true')
    $('.work-focus').innerHTML = taskPreview(S.cards.find(({ task }) => task.id === S.focusTaskId))
  },
  'move-task': async ({ id, status }, el) => {
    if (el.getAttribute('aria-pressed') === 'true') return
    await patch('tasks/' + id, { status })
    changed(S.project.id)
  },
}

export function enableMoving() {
  let moving, before
  function clear() {
    $$('.lane.over,.card.before').forEach((el) => el.classList.remove('over', 'before'))
  }
  document.addEventListener('dragstart', (e) => {
    const el = e.target.closest('.card[draggable=true]')
    if (!el) return
    moving = el
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', el.dataset.id)
    el.classList.add('dragging')
  })
  document.addEventListener('dragover', (e) => {
    if (!moving) return
    const lane = e.target.closest('.lane')
    clear()
    if (!lane) return
    e.preventDefault()
    lane.classList.add('over')
    before = [...lane.querySelectorAll('.card:not(.dragging)')].find((el) => {
      const { top, height } = el.getBoundingClientRect()
      return e.clientY < top + height / 2
    })
    before?.classList.add('before')
  })
  document.addEventListener('drop', async (e) => {
    const lane = e.target.closest('.lane')
    if (!moving || !lane) return
    e.preventDefault()
    try {
      await patch('tasks/' + moving.dataset.id, {
        status: lane.dataset.stage,
        beforeId: before ? Number(before.dataset.id) : null,
      })
      changed(S.project.id)
    } catch (err) {
      toast(err.message, true)
    }
  })
  document.addEventListener('dragend', () => {
    if (moving) {
      moving.classList.remove('dragging')
      moving = null
      clear()
      changed(S.project.id)
    }
  })
}
