import { icon } from './icons.js'
import {
  state,
  $,
  esc,
  stages,
  priorities,
  statusNames,
  agentName,
  stageFor,
  option,
  agentMark,
  priority,
  badge,
  relative,
  duration,
  button,
  iconButton,
  empty,
  defaultAgent,
} from './ui.js'

function controls() {
  const { data, project, search, view } = state
  const count = [state.agent, state.priority, state.status].filter(Boolean).length
  return `<div class="toolbar">
    <label class="select-wrap">${icon('folder', 16)}
      <select id="project" aria-label="按项目筛选">
        ${option('', '全部项目', project)}${option('-', '独立任务', project)}
        ${(data.projects || []).map((p) => option(p, p, project)).join('')}
        ${option('+', '关联 Git 项目…')}
      </select>${icon('down', 14)}
    </label>
    <div class="space"></div>
    <label class="search">${icon('search', 16)}
      <input type="search" id="search" autocomplete="off" aria-label="搜索任务" placeholder="搜索任务" value="${esc(search)}"><kbd>/</kbd>
    </label>
    <details class="filter">
      <summary class="btn ${count ? 'active' : ''}">${icon('filter', 16)}筛选${count ? `<b>${count}</b>` : ''}</summary>
      <div class="filter-box">
        <div class="row"><strong>筛选任务</strong><button data-do="clear" class="text-btn">全部重置</button></div>
        <label>执行代理<select id="filter-agent">${option('', '全部代理', state.agent)}
          ${data.agents.map((a) => option(a.id, a.name, state.agent)).join('')}</select></label>
        <label>优先级<select id="filter-priority">${option('', '全部优先级', state.priority)}
          ${Object.entries(priorities)
            .map(([k, v]) => option(k, v, state.priority))
            .join('')}</select></label>
        <label>任务状态<select id="filter-status">${option('', '全部状态', state.status)}
          ${Object.entries(statusNames)
            .map(([k, v]) => option(k, v, state.status))
            .join('')}</select></label>
      </div>
    </details>
    <div class="switch" role="group" aria-label="视图">
      ${iconButton('view-board', '看板视图', 'board', `aria-pressed="${view === 'board'}"`)}
      ${iconButton('view-list', '列表视图', 'list', `aria-pressed="${view === 'list'}"`)}
    </div>
  </div>`
}
function welcome() {
  const ready = !!defaultAgent()
  return `<section class="welcome">
    <div>
      <h2>${ready ? '把第一个需求交给代理' : '准备好你的第一个代理'}</h2>
      <p>${
        ready
          ? '写下需求，代理会自动开始工作。完成后，在「待验收」查看结果。'
          : '连接模型或安装命令行代理后，就能自动执行任务。现在也可以先保存草稿。'
      }</p>
      <div class="actions">${ready ? button('new', '新建任务', 'plus', 'btn primary') : button('agents', '配置代理', 'robot', 'btn primary')}
        ${ready ? button('agents', '查看代理 ' + icon('arrow', 15), '', 'link') : button('new', '新建草稿', '', 'link')}
      </div>
    </div>
    <img src="/welcome.svg" width="590" height="212" alt="">
    ${iconButton('dismiss', '关闭引导', 'close')}
  </section>`
}

export function boardPage() {
  const showWelcome = !state.data.tasks?.length && !localStorage.getItem('vk-welcome')
  return `<div class="page-title"><div class="title-group">
    <h1>任务看板</h1><span class="total" id="total"></span>
    </div><div class="actions">
    <button class="capacity" data-do="system" title="查看运行状态"></button>
    ${!showWelcome ? button('new', '新建任务', 'plus', 'btn primary') : ''}</div></div>
    ${showWelcome ? welcome() : ''}${controls()}<section id="tasks"></section>`
}

function card(t) {
  const meta = `<span class="card-id">VK-${t.id}</span>${priority(t.priority)}`
  const label = `<span class="who">${agentMark(t.agent)}${esc(agentName(t.agent))}
    ${t.workers?.length ? `<span class="crew" title="多代理协作">${icon('people', 15)}</span>` : ''}</span>`
  const title = `<span class="card-title">${esc(t.title)}</span>`
  const time =
    t.status === 'running'
      ? `<time data-start="${t.started}">${duration(t.started)}</time>`
      : `<time data-time="${t.updated}">${relative(t.updated)}</time>`
  const tag = t.project ? `<span class="project-tag">${icon('git', 13)}${esc(t.project)}</span>` : ''
  if (state.view === 'list') {
    return `<button class="list-card" data-do="detail" data-id="${t.id}">
      <span class="card-id">VK-${t.id}</span>
      <span class="task-name">${title}${tag}</span>${badge(t)}${priority(t.priority)}${label}${time}
      ${icon('right', 16)}
    </button>`
  }
  const action = {
    draft: ['start', '开始执行', 'play'],
    failed: ['start', '重试', 'refresh'],
    stopped: ['start', '继续执行', 'play'],
    running: ['stop', '停止执行', 'stop'],
    queued: ['stop', '取消排队', 'stop'],
    review: ['done', '确认完成', 'check'],
  }[t.status]
  let status = ''
  if (t.status === 'running') status = `<span class="phase"><i class="spinner"></i>${esc(t.phase)}</span>`
  else if (stageFor(t).id === 'todo') status = badge(t)
  return `<article class="card" draggable="${t.status !== 'running'}" data-id="${t.id}">
    <div class="card-top">${meta}
      ${action ? iconButton(...action, `data-id="${t.id}"`) : ''}
    </div>
    <button class="card-content" data-do="detail" data-id="${t.id}">
      ${title}
      ${t.description ? `<span class="card-description">${esc(t.description)}</span>` : ''}
    </button>
    ${status || tag ? `<div class="card-tags">${status}${tag}</div>` : ''}
    <div class="card-bottom">${label}${time}</div>
  </article>`
}

export function renderTasks() {
  const { data, project, priority, status, agent, view } = state
  const all = data.tasks || []
  const query = state.search.trim().toLowerCase()
  const tasks = all.filter(
    (t) =>
      (!project || (t.project || '-') === project) &&
      (!priority || priority === t.priority) &&
      (!status || status === t.status) &&
      (!agent || agent === t.agent || t.workers?.includes(agent)) &&
      (!query || [t.title, t.description, t.project, 'VK-' + t.id].join(' ').toLowerCase().includes(query))
  )
  $('#total').textContent = tasks.length === all.length ? tasks.length : tasks.length + ' / ' + all.length
  $('.capacity').innerHTML =
    icon('activity', 16) + `<span>运行中代理</span><b>${data.activeAgents} / ${data.concurrency}</b>`
  const holder = $('#tasks')
  holder.className = view
  if (!tasks.length && (query || project || priority || status || agent)) {
    holder.innerHTML = empty(
      'search',
      '没有符合条件的任务',
      '可更换关键词或清除筛选条件。',
      button('clear', '重置筛选')
    )
    return
  }
  if (view === 'list') {
    holder.innerHTML = !tasks.length
      ? empty('list', '还没有任务', '', button('new', '新建任务', 'plus'))
      : `<div class="list-wrap"><div class="list-head"><span>编号</span><span>任务</span><span>状态</span>
      <span>优先级</span><span>执行代理</span><span>更新时间</span><span></span></div>${tasks.map(card).join('')}</div>`
    return
  }
  holder.innerHTML = stages
    .map((s) => {
      const matches = tasks.filter((t) => s.states.includes(t.status))
      return `<section class="lane ${s.id}" data-stage="${s.id}">
      <div class="lane-head"><span class="stage-symbol">${icon(s.id, 18)}</span>
        <h2>${s.title}</h2><span class="lane-count">${matches.length}</span>
        <div class="space"></div>
        ${s.id === 'todo' ? iconButton('new', '新建任务', 'plus') : ''}
      </div>
      <div class="cards">${matches.map(card).join('')}</div>
      ${matches.length ? '' : `<div class="placeholder">${icon(s.icon, 27)}<span>${s.empty}</span></div>`}
      ${s.id === 'todo' ? button('new', '添加任务', 'plus', 'add-card') : ''}
    </section>`
    })
    .join('')
}

export function moveFor(t, stage) {
  if (t.status === 'running' || stageFor(t).id === stage) return ''
  if (stage === 'todo') return 'draft'
  if (stage === 'running') return 'start'
  if (stage === 'done' && t.status === 'review') return 'done'
  if (stage === 'review' && t.status === 'done') return 'review'
  return ''
}
