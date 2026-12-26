import { icon } from './icons.js'
import {
  state,
  $,
  $$,
  esc,
  api,
  pages,
  duration,
  relative,
  toast,
  confirmAction,
  showModal,
  empty,
} from './ui.js'
import { boardPage, renderTasks, moveFor } from './board.js'
import {
  agentsPage,
  extensionsPage,
  historyPage,
  renderHistory,
  systemInfo,
  keyboardHelp,
  setupAgent,
} from './pages.js'
import { editor, importForm } from './forms.js'
import { renderDetail } from './detail.js'

const main = $('#main')
const drawer = $('#task')
let online = false,
  pending = false,
  refreshAgain = false,
  redraw = false,
  dragging
$('#nav').innerHTML = Object.entries(pages)
  .map(([key, [name, glyph]]) => `<a href="#${key}" data-page="${key}">${icon(glyph, 18)}${name}</a>`)
  .join('')
for (const el of $$('[data-icon]')) el.innerHTML = icon(el.dataset.icon)

function setTheme(theme) {
  document.documentElement.dataset.theme = theme
  const name = theme === 'dark' ? '切换到浅色' : '切换到深色'
  $('#theme').innerHTML = icon(theme === 'dark' ? 'sun' : 'moon', 19)
  $('#theme').title = name
  $('#theme').setAttribute('aria-label', name)
}
setTheme(document.documentElement.dataset.theme)

function connected(value) {
  online = value
  $('#connection').classList.toggle('online', online)
  $('#connection-text').textContent = online ? '已连接' : '正在重连'
}

function renderPage() {
  const page = state.page
  document.title = pages[page][0] + ' · VibeKanban'
  for (const link of $$('#nav a')) {
    if (link.dataset.page === page) link.setAttribute('aria-current', 'page')
    else link.removeAttribute('aria-current')
  }
  main.innerHTML = { board: boardPage, history: historyPage, agents: agentsPage, extensions: extensionsPage }[
    page
  ]()
  if (page === 'board') renderTasks()
  if (page === 'history') renderHistory().catch((err) => toast(err.message, true))
}
function route() {
  const hash = location.hash.slice(1)
  const taskID = Number(hash.match(/^task\/([0-9]+)$/)?.[1])
  const page = Object.hasOwn(pages, hash) ? hash : 'board'
  if (!taskID) {
    state.taskID = state.task = null
    if (drawer.open) drawer.close()
    state.page = page
    if (state.data) renderPage()
    return
  }
  state.taskID = taskID
  state.tab = 'overview'
  if (state.data)
    renderDetail(taskID, 'overview', true).catch((err) => {
      location.hash = state.page
      toast(err.message, true)
    })
}
function closeDetail() {
  if (!state.taskID) return
  state.taskID = state.task = null
  drawer.close()
  history.replaceState(null, '', '#' + state.page)
}
drawer.addEventListener('cancel', (e) => {
  e.preventDefault()
  closeDetail()
})
window.addEventListener('hashchange', route)
window.addEventListener('vk-change', () => refresh(true))

// SSE 只通知有变化。合并短时间内的多条日志通知，保持正在编辑的表单不变。
async function refresh(force = false) {
  redraw ||= force
  if (pending || dragging) {
    refreshAgain = true
    return
  }
  pending = true
  try {
    const data = await api('board')
    const first = !state.data
    const emptyChanged = !data.tasks?.length !== !state.data?.tasks?.length
    const extensionsChanged = JSON.stringify(state.data?.extensions) !== JSON.stringify(data.extensions)
    state.data = data
    if (
      redraw ||
      first ||
      (state.page === 'board' && emptyChanged) ||
      (state.page === 'extensions' && extensionsChanged)
    )
      renderPage()
    else if (state.page === 'board' && !dragging) renderTasks()
    else if (state.page === 'history') await renderHistory()
    redraw = false
    if (state.taskID) {
      if (data.tasks?.some((t) => t.id === state.taskID)) await renderDetail(state.taskID, state.tab)
      else closeDetail()
    }
  } catch (err) {
    if (!state.data)
      main.innerHTML = empty(
        'error',
        '暂时无法连接看板',
        esc(err.message),
        '<button class="btn" data-do="reload">重试</button>'
      )
    else toast(err.message, true)
  } finally {
    pending = false
    if (refreshAgain && !dragging) {
      refreshAgain = false
      setTimeout(refresh, 140)
    }
  }
}

async function action(id, name) {
  const current = state.taskID === id
  const feedback = current ? $('#feedback')?.value || '' : ''
  if (name === 'stop' && state.data.tasks.find((t) => t.id === id)?.status === 'running') {
    if (!(await confirmAction('停止执行？', '将停止本次执行，工作目录和已有结果会保留。', '停止执行'))) return
  }
  if (
    name === 'done' &&
    feedback.trim() &&
    !(await confirmAction(
      '仍要确认完成？',
      '补充要求还没有发送给代理。确认完成将放弃这段补充要求。',
      '确认完成'
    ))
  )
    return
  await api(`tasks/${id}/${name}`, 'POST', { feedback })
  if (current) {
    if (name === 'done') closeDetail()
    else {
      if ($('#feedback')) $('#feedback').value = ''
      state.tab = 'overview'
      state.task = null
    }
  }
  await refresh()
  toast(
    {
      start: '已加入执行队列',
      stop: '已请求停止',
      done: '任务已完成',
      draft: '已移回待处理',
      review: '已重新打开验收',
    }[name]
  )
}

async function onButton(el) {
  const { do: key, agent, id, ext, tab } = el.dataset
  if (key === 'theme') {
    setTheme(document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark')
    localStorage.setItem('vk-theme', document.documentElement.dataset.theme)
    return
  }
  if (key === 'keys') return keyboardHelp()
  if (key === 'reload') return refresh(true)
  if (!state.data) return
  switch (key) {
    case 'close':
      return el.closest('dialog') === drawer ? closeDetail() : el.closest('dialog').close()
    case 'system':
      return systemInfo(online)
    case 'agents':
      location.hash = 'agents'
      break
    case 'scan-projects':
      await refresh(true)
      $('#modal').close()
      toast(
        state.data.projects.length ? '已找到 ' + state.data.projects.length + ' 个项目' : '没有找到 Git 项目'
      )
      break
    case 'dismiss':
      localStorage.setItem('vk-welcome', 'hidden')
      renderPage()
      break
    case 'new':
      return editor()
    case 'edit':
      return editor(state.task)
    case 'detail':
      location.hash = 'task/' + id
      break
    case 'tab':
      state.tab = tab
      return renderDetail(state.taskID, tab, true)
    case 'copy':
      await navigator.clipboard.writeText(state.task[el.dataset.copy])
      return toast('已复制')
    case 'start':
    case 'stop':
    case 'done':
    case 'review':
      return action(Number(id), key)
    case 'delete':
      if (
        await confirmAction(
          '删除这项任务？',
          '任务和执行记录将被删除，已有工作目录和文件会保留。',
          '删除任务'
        )
      ) {
        await api('tasks/' + state.taskID, 'DELETE')
        closeDetail()
        await refresh()
        toast('已删除任务')
      }
      break
    case 'view-board':
    case 'view-list':
      state.view = key.slice(5)
      localStorage.setItem('vk-view', state.view)
      renderPage()
      break
    case 'clear':
      state.agent = state.status = state.priority = state.search = state.project = ''
      renderPage()
      break
    case 'default':
      localStorage.setItem('vk-agent', agent)
      renderPage()
      toast('默认代理已更新')
      break
    case 'setup':
      return setupAgent(agent)
    case 'kind':
      state.kind = el.dataset.kind
      renderPage()
      break
    case 'import':
      return importForm()
    case 'source':
      return importForm(el.dataset.source)
    case 'test': {
      el.innerHTML = '<span class="spinner"></span>正在连接'
      try {
        const tools = await api('mcp/test?id=' + encodeURIComponent(ext), 'POST')
        showModal(
          '连接成功',
          `<div class="modal-body"><p>${esc(ext.slice(4))} 提供 ${tools?.length || 0} 个工具</p>
          <div class="choices">${(tools || []).map((t) => `<code>${esc(t)}</code>`).join('')}</div></div>`
        )
      } finally {
        el.innerHTML = icon('activity', 17) + '测试连接'
      }
      break
    }
    case 'remove-ext':
      if (
        await confirmAction(
          '移除扩展？',
          '将从看板移除 ' + ext.slice(ext.indexOf(':') + 1) + '，不会修改原始文件。',
          '移除'
        )
      ) {
        await api('extensions?id=' + encodeURIComponent(ext), 'DELETE')
        await refresh(true)
        toast('已移除扩展')
      }
      break
  }
}

document.addEventListener('click', async (e) => {
  const filter = $('.filter')
  if (filter && !filter.contains(e.target)) filter.open = false
  const el = e.target.closest('[data-do]')
  if (!el || el.disabled) return
  el.disabled = true
  try {
    await onButton(el)
  } catch (err) {
    toast(err.message, true)
  } finally {
    el.disabled = false
  }
})
main.addEventListener('input', (e) => {
  if (e.target.id === 'search') {
    state.search = e.target.value
    renderTasks()
  }
})
main.addEventListener('change', (e) => {
  const { id, value } = e.target
  if (id === 'project') {
    if (value === '+') {
      e.target.value = state.project
      showModal(
        '关联 Git 项目',
        `<div class="modal-body guide">
        <p>把已有提交的 Git 仓库放到看板服务器的项目目录下，每个项目一个子目录。</p>
        <pre>${esc(state.data.projectsDir)}</pre><p>新任务从项目当前提交创建工作树，不会更改原目录中的文件。</p>
        </div><footer><button type="button" data-do="scan-projects" class="btn primary">重新扫描</button></footer>`
      )
      return
    }
    state.project = value
    renderTasks()
  } else if (id.startsWith('filter-')) {
    state[id.slice(7)] = value
    renderPage()
    $('.filter').open = true
    $('#' + id).focus()
  }
})

document.addEventListener('keydown', (e) => {
  if (e.isComposing || e.metaKey || e.ctrlKey || e.altKey) return
  if (e.key === 'Escape' && $('.filter')?.open) $('.filter').open = false
  if (!state.data || $('dialog[open]') || e.target.closest('input,textarea,select,[contenteditable]')) return
  if (e.key === 'c' || e.key === 'C') {
    e.preventDefault()
    editor()
  }
  if (e.key === '/' && $('#search')) {
    e.preventDefault()
    $('#search').focus()
  }
  if (e.key === '?') keyboardHelp()
})

main.addEventListener('dragstart', (e) => {
  const el = e.target.closest('.card')
  if (!el) return
  dragging = state.data.tasks.find((t) => t.id === Number(el.dataset.id))
  e.dataTransfer.setData('text/plain', String(dragging.id))
  e.dataTransfer.effectAllowed = 'move'
  for (const lane of $$('.lane')) lane.classList.toggle('allowed', !!moveFor(dragging, lane.dataset.stage))
  el.classList.add('dragging')
})
main.addEventListener('dragover', (e) => {
  if (!dragging) return
  const lane = e.target.closest('.lane.allowed')
  for (const item of $$('.lane')) item.classList.toggle('over', item === lane)
  if (lane) e.preventDefault()
})
main.addEventListener('drop', (e) => {
  const lane = e.target.closest('.lane.allowed')
  if (!dragging || !lane) return
  e.preventDefault()
  const task = dragging
  dragging = null
  action(task.id, moveFor(task, lane.dataset.stage)).catch((err) => toast(err.message, true))
})
main.addEventListener('dragend', () => {
  dragging = null
  for (const el of $$('.lane, .card')) el.classList.remove('allowed', 'over', 'dragging')
  if (refreshAgain) refresh()
})

setInterval(() => {
  for (const el of $$('time[data-start]')) el.textContent = duration(el.dataset.start)
  for (const el of $$('time[data-time]')) el.textContent = relative(el.dataset.time)
}, 1000)

route()
refresh()
const events = new EventSource('/api/stream')
events.onopen = () => connected(true)
events.onerror = () => connected(false)
let timer
events.onmessage = () => {
  if (timer) return
  timer = setTimeout(() => {
    timer = null
    refresh()
  }, 180)
}
