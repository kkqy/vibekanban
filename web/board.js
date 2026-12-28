import { icon } from './icons.js'
import {
  state as S,
  $,
  $$,
  esc,
  option,
  stages,
  relative,
  button,
  iconButton,
  actionLink,
  showModal,
  empty,
  graphName,
  byID,
  badge,
  patch,
  changed,
  toast,
} from './ui.js'

export function projectPicker() {
  return `<div class="project-switch"><label class="select-wrap">${icon('folder', 17)}
 <select id="project" aria-label="当前项目">${S.projects.map((p) => option(p.id, p.name, S.project.id)).join('')}${option('+', '＋ 新建项目…')}</select>${icon('down', 14)}</label>
 ${iconButton('project-edit', '项目设置', 'settings')}${iconButton('project-new', '新建项目', 'plus')}
 </div>`
}

export function onboarding() {
  return `<div class="page-title"><div class="title-group"><h1>任务看板</h1></div>
 ${button('system', '运行中代理 <b>' + S.data.activeAgents + ' / ' + S.data.concurrency + '</b>', 'activity', 'capacity')}</div>
 <section class="welcome">
 <div><h2>从一个项目开始</h2>
 <p>新建空白项目、打开已有目录，或克隆 Git 仓库。写下需求后，蓝图会安排代理执行。</p>
 <div class="actions">${button('project-new', '新建项目', 'plus', 'btn primary')}
 ${actionLink('agents', '配置代理', 'robot', 'link')}</div></div>
 <img src="/welcome.svg" width="590" height="212" alt=""></section>
 <div class="board intro">${stages.map((s, i) => lane(s, [], ['添加需求，或从项目盘点导入', '跟踪进度，回答代理的问题', '检查成果，归档已完成的任务'][i])).join('')}</div>`
}
function trigger(op, taskId, short = false) {
  return button(
    'trigger',
    esc(op.name) + (op.listenerCount ? '' : short ? ' · 未关联' : '<small>未关联有效蓝图</small>'),
    'bolt',
    short ? 'btn compact' : 'operation-link',
    `data-op="${esc(op.id)}" data-task="${taskId || ''}"`
  )
}
export function operationButtons(taskId) {
  const list = S.catalog.operations.filter((o) => o.target === (taskId ? 'task' : 'project'))
  const pinned = list
    .filter((o) => o.pinned)
    .map((op) => trigger(op, taskId, true))
    .join('')
  return `<div class="actions op-list">${pinned}${button('op-list', taskId ? '任务操作' : '项目操作', 'down', 'btn compact', `data-task="${taskId || ''}"`)}</div>`
}
export function operationMenu(taskId) {
  const list = S.catalog.operations.filter((o) => o.target === (taskId ? 'task' : 'project'))
  showModal(
    taskId ? '任务操作' : '项目操作',
    `<div class="modal-body stack">${list.map((op) => trigger(op, taskId)).join('') || '<p class="hint">还没有操作。新建后可在蓝图中添加同名事件。</p>'}</div>
 <footer>${actionLink('operations', '管理操作', 'settings')}${actionLink('blueprints', '编辑蓝图', 'network')}</footer>`
  )
}

export function boardPage() {
  return `<div class="page-title board-title"><div class="title-group"><h1>任务看板</h1><span class="total" id="total"></span></div>
 <div class="actions"><button class="capacity" data-do="system" title="查看运行状态"></button>
 ${button('new', '新建任务', 'plus', 'btn primary')}</div></div>
 <div class="toolbar">${projectPicker()}${operationButtons()}<div class="space"></div>
 <label class="search">${icon('search', 16)}<input type="search" id="search" autocomplete="off" aria-label="搜索任务" placeholder="搜索任务" value="${esc(S.search)}"><kbd>/</kbd></label>
 ${button('archive-view', '已归档', 'inbox', 'btn compact', `aria-pressed="${S.archived}"`)}
 <div class="switch" role="group" aria-label="视图">${['board', 'list'].map((v, i) => iconButton('view', i ? '列表视图' : '看板视图', v, `data-view="${v}" aria-pressed="${S.view === v}"`)).join('')}</div></div>
 <div class="subline"><span id="project-requests"></span><span class="source" title="${esc(S.project.path)}">${esc(S.project.description || S.project.path)}</span>
 ${S.blueprints.some((h) => h.enabled) ? '' : '<a href="#blueprints">已停用全部蓝图 · 管理蓝图</a>'}
 ${!S.project.defaultProfileId ? '<button data-do="project-edit">尚未设置默认代理</button>' : byID(S.profiles, S.project.defaultProfileId)?.value.provider === 'api' ? '<a href="#agents">默认代理已停用 · 更换代理</a>' : ''}</div>
 <section id="tasks" aria-label="项目任务"></section>`
}

export function requestButton(id, label = '待回答') {
  return button('answer', esc(label), 'inbox', 'pending-btn', `data-id="${esc(id)}"`)
}

function card({ task: t, requestIds, activeRuns }, hasOperations, pinnedOps) {
  const title = `<span class="card-title">${esc(t.title)}</span>`
  const times = `<time data-time="${t.updatedAt}">${relative(t.updatedAt)}</time>`
  const requests = requestIds.length ? requestButton(requestIds[0], requestIds.length + ' 待回答') : ''
  const progress = activeRuns
    .map(
      (r) =>
        `<a class="run-chip" href="#run/${r.id}">${icon('network', 14)}<span>${esc(graphName(r.blueprintId))}</span>${badge(r.status)}</a>`
    )
    .join('')
  const id = `<span class="card-id">VK-${t.id}</span>`
  const pinned = pinnedOps.map((op) => trigger(op, t.id, true)).join('')
  const actions = `<div class="card-controls">${iconButton('edit', '编辑任务', 'edit', `data-id="${t.id}"`)}${hasOperations ? iconButton('op-list', '任务操作', 'more', `data-task="${t.id}"`) : ''}</div>`
  if (S.view === 'list')
    return `<article class="list-card"><a href="#task/${t.id}" draggable="false">${id}${title}</a>${badge(t.status)}
 <div class="card-tags">${progress}${requests}${pinned}</div>${times}${actions}</article>`
  return `<article class="card" draggable="${!S.archived}" data-id="${t.id}">
 <div class="card-top">${id}${requests}${actions}</div>
 <a href="#task/${t.id}" class="card-content" draggable="false">${title}${t.content ? `<span class="card-description">${esc(t.content)}</span>` : ''}</a>
 ${progress ? `<div class="card-tags">${progress}</div>` : ''}
 <div class="card-bottom"><div class="actions">${pinned || (t.completedAt ? '已完成' : '更新于')}</div>${times}</div></article>`
}

function lane(s, list, tip) {
  const action = `data-status="${s.id}"`
  return `<section class="lane ${s.id}" data-stage="${s.id}">
 <div class="lane-head"><span class="stage-symbol">${icon(s.icon, 18)}</span><h2>${s.title}</h2>
 <span class="lane-count">${list.length}</span><div class="space"></div>
 ${S.project && !S.archived ? iconButton('new', '添加' + s.title + '任务', 'plus', action) : ''}</div>
 <div class="cards">${list.join('')}</div>
 ${!list.length ? `<div class="placeholder">${icon(s.icon, 27)}<span>${tip || '暂无任务'}</span></div>` : ''}
 ${S.project && !S.archived && s.id === 'todo' ? button('new', '添加任务', 'plus', 'add-card', action) : ''}</section>`
}

export function renderTasks() {
  const holder = $('#tasks')
  const pending = S.requests.filter((q) => q.projectId === S.project.id).length
  const requests = $('#project-requests')
  requests.hidden = !pending
  requests.innerHTML = pending
    ? actionLink('requests?projectId=' + S.project.id, '本项目待回答 ' + pending + ' 项', 'inbox', 'text-btn')
    : ''
  const query = S.search.trim().toLowerCase()
  const cards = S.cards.filter(({ task }) => !!task.archivedAt === S.archived)
  const visible = cards.filter(
    ({ task: t }) => !query || [t.title, t.content, 'VK-' + t.id].join(' ').toLowerCase().includes(query)
  )
  $('#total').textContent = visible.length + (query ? ' / ' + cards.length : '')
  $('.capacity').innerHTML =
    icon('activity', 16) +
    '<span>运行中代理</span><b>' +
    S.data.activeAgents +
    ' / ' +
    S.data.concurrency +
    '</b>'
  holder.className = S.view
  if (!visible.length && (query || S.archived || S.view === 'list')) {
    holder.className = ''
    holder.innerHTML = query
      ? empty('search', '没有符合条件的任务', '可更换关键词或清除筛选条件。', button('clear', '清除搜索'))
      : S.archived
        ? empty('inbox', '没有已归档的任务', '归档会保留原来的任务状态。', button('archive-view', '返回看板'))
        : empty('list', '还没有任务', '', button('new', '新建任务', 'plus'))
    return
  }
  const operations = S.catalog.operations.filter((op) => op.target === 'task')
  const pinned = operations.filter((op) => op.pinned)
  const render = (item) => card(item, operations.length > 0, pinned)
  holder.innerHTML = S.view === 'list'
    ? `<div class="list-wrap">${visible.map(render).join('')}</div>`
    : stages.map((s) => lane(s, visible.filter(({ task }) => task.status === s.id).map(render))).join('')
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
