import { documentChoices } from './document-options.js'
import { selectAppearance, themeFor, themeKey } from './appearance.js'
import { navigation, renderProjects, updateProjectRequests, findFeature } from './navigation.js'
import { bindChoices } from './choices.js'
import {
  state as S,
  $,
  $$,
  esc,
  api,
  returnToLogin,
  selectProject,
  navigateOrRefresh,
  relative,
  duration,
  toast,
  showModal,
  confirmAction,
  empty,
  button,
  actionLink,
  request,
  patch,
  byID,
  changed,
} from './ui.js'
import { renderBoard, onboarding, renderTasks, operationMenu, enableMoving, workActions } from './board.js'
import {
  requestsPage,
  historyPage,
  renderHistory,
  eventPage,
  setupAgent,
  systemInfo,
  keyboardHelp,
} from './pages.js'
import {
  projectEditor,
  taskEditor,
  triggerOperation,
  profileEditor,
  launchEditor,
  saveLaunches,
  answerRequest,
  importForm,
} from './forms.js'
import { renderManager, manageActions } from './manage.js'
import { renderSuppliers, supplierActions } from './suppliers.js'
import { renderSettings, settingsActions } from './settings.js'
import { accessActions } from './access.js'
import { monitorContent, monitorRoute } from './monitor.js'
import { catalogPage, catalogActions, bindCatalog } from './catalog.js'

const main = $('#main'),
  drawer = $('#task')
let online = false,
  editor,
  view,
  rendered = '',
  historyFilters = '',
  busy = false,
  pending,
  refreshTimer
function applyAppearance() {
  const { dataset } = document.documentElement
  dataset.style = S.style
  dataset.blueprint = S.blueprintStyle
  dataset.theme = themeFor(S.style)
  navigation(online)
}

function connected(value) {
  online = value
  navigation(online)
}

async function connect() {
  try {
    S.session = await request('auth/session')
  } catch (err) {
    if (err.status === 401 || err.status === 403) returnToLogin()
    else {
      connected(false)
      setTimeout(connect, 3000)
    }
    return
  }
  const events = new EventSource('/api/stream?scoped=true')
  events.onopen = () => connected(true)
  events.addEventListener('logout', returnToLogin)
  events.onerror = () => {
    connected(false)
    // 普通断线由浏览器重连。代理返回 502 或会话失效时，浏览器停止重试，需重新检查会话。
    if (events.readyState === EventSource.CLOSED) setTimeout(connect, 3000)
  }
  events.onmessage = ({ data }) => {
    // 首屏仍在排队时用建连通知立即启动，读取开始后的通知照常合并。
    if (data === 'update' && !S.loaded && !busy && pending?.global) return refresh()
    queueUpdate(data === 'update' ? { global: true } : JSON.parse(data))
  }
}

// 进入页面时并行加载代码和数据，普通看板无需下载编辑器和 Markdown 解析器。
function loadView(page) {
  switch (page) {
    case 'task': return import('./detail.js')
    case 'files': return import('./files.js')
    case 'documents': return import('./documents.js')
    case 'blueprint':
    case 'run': return import('./blueprint/studio.js')
  }
}

async function load(changes) {
  const hash = location.hash
  if (hash === '#agents/suppliers') {
    location.replace('#suppliers')
    return
  }
  const [route, search] = hash.slice(1).split('?')
  const [page, id, tab] = (route || 'board').split('/')
  const query = new URLSearchParams(search)
  const graph = ['blueprint', 'run'].includes(page)
  const management = ['agents', 'extensions', 'suppliers', 'settings', 'monitor', 'projects'].includes(page)
  const first = hash !== rendered || !S.loaded
  const full = changes.global || (first && !(S.page === 'task' && page === 'board'))
  if (!full) {
    if (changes.activeAgents != null && S.data.activeAgents !== changes.activeAgents) {
      S.data.activeAgents = changes.activeAgents
      navigation(online)
    }
    // 其他项目也会影响全局待办数。日志和安装进度仅在对应面板打开时读取。
    if (management || !changes.projects.has(S.project?.id)) {
      const pid = query.get('projectId')
      const [requests, providers, monitor] = await Promise.all([
        changes.projects.size ? request('requests?summary=true') : null,
        changes.installation && page === 'agents' && id === 'clients' ? request('providers') : null,
        page === 'monitor' && (pid ? changes.projects.has(pid) : changes.projects.size)
          ? request('monitor?' + query) : null,
      ])
      if (hash !== location.hash) return
      if (requests) {
        S.requests = requests
        navigation(online)
        if (page === 'projects') updateProjectRequests(main)
      }
      if (providers) {
        S.providers = S.data.agents = providers
        renderManager(main, false)
      }
      if (monitor) $('#monitor').innerHTML = monitorContent(query, monitor)
      if (page === 'run' && changes.steps.size) editor.refreshLogs(changes.steps)
      return
    }
  }
  let more = ''
  if (page === 'monitor') more = 'monitor?' + query
  else if (page === 'calls' && id) more = 'calls/' + id
  else if (page === 'event') more = 'events/' + id
  else if (page === 'run') more = 'runs/' + id + '?summary=true'
  else if (page === 'blueprint' && !editor?.matches(page, id, tab))
    more = 'blueprints/' + id + (tab ? '?version=' + encodeURIComponent(tab) : '')
  else if (page === 'task') more = 'tasks/' + id + (tab === 'results' ? '' : '?summary=true')
  const [data, projects, profiles, suppliers, requests, extra, nodes, builtins, nextView] =
    await Promise.all([
      full ? api('board') : S.data,
      full ? request('projects') : S.projects,
      full ? request('profiles') : S.profiles,
      full ? request(page === 'suppliers' ? 'suppliers' : 'suppliers?summary=true') : S.suppliers,
      request('requests?summary=true'),
      page === 'settings' ? Promise.all([request('settings'), request('settings/keys'), request('apps'), request('modules')]) : more ? request(more) : null,
      graph && full ? request('nodes') : S.nodes,
      S.loaded ? S.builtins : request('types'),
      loadView(page),
    ])
  const linked =
    (page === 'calls' && extra?.projectId) ||
    extra?.event?.projectId ||
    extra?.blueprint?.projectId ||
    extra?.card?.task.projectId ||
    (['requests', 'documents'].includes(page) && query.get('projectId'))
  const selected = sessionStorage.getItem('vk-project')
  const project = full ? byID(projects, linked || selected || localStorage.getItem('vk-project')) || projects[0] : S.project
  // 只读画布沿用版本中的目录。文档打开正文后才需要关联任务和文档操作。
  const base = project && !management && page !== 'files' ? 'projects/' + project.id + '/' : ''
  const taskBoard = page === 'board' || page === 'task'
  const usesOperations = taskBoard || page === 'operations' ||
    (page === 'blueprint' && !tab) || (page === 'documents' && !!id)
  const history = page === 'history'
  const events = history && query.has('events')
  const [catalog, blueprints, board, recent, choices, records] = base
    ? await Promise.all([
        usesOperations || events || page === 'types' || (page === 'calls' && !id) ? request(base + 'catalog') : null,
        taskBoard || graph || history || page === 'event' || page === 'blueprints' || (page === 'calls' && id)
          ? request(base + 'blueprints') : null,
        usesOperations || events || (history && S.style === 'e') || ['run', 'event', 'requests'].includes(page)
          ? request(base + 'board?includeArchived=true') : null,
        taskBoard && S.style === 'b' ? request('runs?projectId=' + project.id + '&limit=3') : null,
        graph || page === 'documents' || page === 'operations' ? documentChoices(project.id) : null,
        page === 'calls' && !id ? request(base + 'calls?' + query)
          : page === 'artifacts' ? request(base + 'artifacts') : null,
      ])
    : []
  if (hash !== location.hash) return
  if (full && project && project.id !== selected) selectProject(project.id)
  const modulesChanged = graph && full && nodes.some((node, i) => node.problem !== S.nodes[i]?.problem)
  Object.assign(S, {
    page,
    id,
    tab,
    query,
    data,
    projects,
    project,
    profiles,
    providers: data.agents,
    suppliers,
    requests,
    blueprints: blueprints || [],
    catalog: catalog || { types: [], operations: [] },
    catalogLoaded: !!catalog,
    cards: board?.cards || [],
    documents: choices?.documents || [],
    documentFolders: choices?.documentFolders || [],
    recentRuns: recent?.items || [],
    nodes,
    builtins,
    loaded: true,
  })
  navigation(online)
  if (view !== nextView || !project) view?.closeEditor?.()
  view = nextView
  if (editor && !editor.matches(page, id, tab)) {
    editor.destroy()
    editor = null
  }
  main.classList.toggle('studio', graph && !!project)
  if (S.page !== 'task' && drawer.open) drawer.close()
  if (graph && project) {
    if (editor) await editor.refresh(extra, tab, modulesChanged)
    else editor = await view.openStudio(main, page, id, tab, extra)
  } else if (!project && !management && S.page !== 'requests') {
    main.innerHTML = onboarding()
  } else
    switch (S.page) {
      case 'projects':
        if (S.projects.length) renderProjects(main)
        else main.innerHTML = onboarding()
        break
      case 'files':
      case 'documents':
        await view.render(main)
        break
      case 'board':
      case 'task':
        if ($('.card.dragging')) return
        renderBoard()
        if (page === 'task') await view.renderDetail(id, tab, extra)
        break
      case 'blueprints':
      case 'operations':
      case 'types':
        main.innerHTML = catalogPage()
        bindCatalog()
        break
      case 'agents':
      case 'extensions':
        renderManager(main, first)
        break
      case 'requests':
        main.innerHTML = requestsPage()
        break
      case 'settings':
        renderSettings(main, ...extra)
        if (first && ['apps', 'modules'].includes(id)) $('[aria-controls=settings-' + id + ']').click()
        break
      case 'suppliers':
        renderSuppliers(main, first)
        break
      case 'event':
        main.innerHTML = eventPage(extra)
        break
      case 'calls':
      case 'artifacts':
        main.innerHTML = historyPage(extra || records)
        break
      case 'monitor':
        main.innerHTML = historyPage()
        $('#monitor').innerHTML = monitorContent(query, extra)
        break
      case 'history': {
        const options = events ? catalog.operations : blueprints
        const signature = JSON.stringify(options.map(({ id, name }) => [id, name]))
        if (first || !$('#history') || historyFilters !== signature) {
          main.innerHTML = historyPage()
          historyFilters = signature
        }
        await renderHistory()
        break
      }
      default:
        location.hash = 'board'
    }
  if (first && page !== 'task' && !graph) main.parentElement.scrollTo(0, 0)
  rendered = hash
}

// 同一批中保留每个项目和步骤，全局通知涵盖所有局部变更。
function queueUpdate(change) {
  if (change.global) pending = { global: true }
  else if (!pending?.global) {
    pending ??= { projects: new Set(), steps: new Set() }
    for (const id of change.projects || []) pending.projects.add(id)
    for (const id of change.steps || []) pending.steps.add(id)
    pending.installation ||= change.installation
    pending.activeAgents = change.activeAgents ?? pending.activeAgents
  }
  if (!refreshTimer) refreshTimer = setTimeout(flush, 220)
}

// 切页和手动刷新立即读取完整页面，同时覆盖尚未开始的局部刷新。
function refresh() {
  pending = { global: true }
  clearTimeout(refreshTimer)
  return flush()
}

async function flush() {
  refreshTimer = null
  if (busy) return
  const changes = pending
  pending = null
  busy = true
  try {
    await load(changes)
  } catch (err) {
    if (!S.loaded || rendered !== location.hash) {
      main.classList.remove('studio')
      main.innerHTML = empty(
        'error',
        '无法打开此页面',
        esc(err.message),
        button('reload', '重试', 'refresh') + actionLink('board', '返回看板')
      )
      if (drawer.open) drawer.close()
    } else toast(err.message, true)
    console.error(err)
  } finally {
    busy = false
    if (pending && !refreshTimer) flush()
  }
}

function task(id) {
  return S.cards.find((c) => c.task.id === Number(id))?.task
}
function closeTask() {
  drawer.close()
  if (location.hash.startsWith('#task/')) location.hash = 'board'
}
const actions = {
  ...catalogActions,
  ...workActions,
  ...settingsActions,
  ...accessActions,
  ...supplierActions,
  theme: () => {
    const mode = document.documentElement.dataset.theme === 'light' ? 'dark' : 'light'
    localStorage.setItem(themeKey(S.style), mode)
    applyAppearance()
    editor?.theme()
  },
  appearance: ({ kind, value }, el) => {
    selectAppearance(S, kind, value)
    applyAppearance()
    for (const option of el.parentElement.children)
      option.setAttribute('aria-pressed', String(option === el))
  },
  'toggle-sidebar': () => {
    localStorage.setItem('vk-sidebar-compact', String(!$('#app-shell').classList.contains('compact-sidebar')))
    navigation(online)
    $('[data-do=toggle-sidebar]').focus({ preventScroll: true })
  },
  'go-to': findFeature,
  'open-project': ({ id, page = 'board' }) => {
    selectProject(id)
    navigateOrRefresh(page)
  },
  keys: keyboardHelp,
  'node-help': async ({ id }) => {
    const { showNodeHelp } = await import('./node-help.js')
    await showNodeHelp(editor, id)
  },
  system: () => systemInfo(online),
  logout: async () => {
    await request('auth/logout', 'POST')
    returnToLogin()
  },
  reload: refresh,
  'follow-main-model': (_, el) => {
    const field = el.closest('.field').querySelector('[name=investigatorModel]')
    field.value = 'inherit'
    field.dispatchEvent(new Event('input', { bubbles: true }))
  },
  close: (_, el) => (el.closest('dialog') === drawer ? closeTask() : el.closest('dialog').close()),
  'project-new': () => projectEditor(),
  'project-edit': () => projectEditor(S.project),
  new: ({ status }) => (S.project ? taskEditor(null, status) : projectEditor()),
  edit: ({ id }) => taskEditor(task(id)),
  delete: async ({ id }) => {
    if (
      !(await confirmAction(
        '删除任务？',
        '将删除「' + task(id).title + '」并保留执行记录。删除后无法恢复。',
        '删除'
      ))
    )
      return
    await request('tasks/' + id, 'DELETE')
    closeTask()
    changed(S.project.id)
    toast('任务已删除')
  },
  archive: async ({ id }) => {
    const archived = !task(id).archivedAt
    await patch('tasks/' + id, { archived })
    closeTask()
    toast(archived ? '任务已归档' : '任务已恢复')
    changed(S.project.id)
  },
  clear: () => {
    S.search = $('#search').value = ''
    renderTasks()
  },
  'op-list': ({ task, documentId }) => operationMenu(task, documentId),
  trigger: ({ op, task, documentId }) => triggerOperation(byID(S.catalog.operations, op), task, documentId),
  answer: ({ id }) => answerRequest(id),
  'profile-new': () => profileEditor(),
  'profile-edit': ({ id }) => profileEditor(byID(S.profiles, id)),
  'profile-copy': ({ id }) => {
    const p = byID(S.profiles, id)
    profileEditor({ name: p.name + ' 副本', value: p.value })
  },
  'profile-default': async ({ id }) => {
    await patch('projects/' + S.project.id, { defaultProfileId: id })
    toast('已设置当前项目的默认代理')
    changed()
  },
  'launch-edit': ({ agent }) => launchEditor(byID(S.providers, agent)),
  setup: ({ agent }) => setupAgent(agent),
  ...manageActions,
  import: () => importForm(),
  source: ({ source }) => importForm(source),
  test: async ({ ext }, el) => {
    const old = el.innerHTML
    el.innerHTML = '<span class="spinner"></span>正在连接'
    try {
      const tools = await api('mcp/test?id=' + encodeURIComponent(ext), 'POST')
      showModal(
        '连接成功',
        `<div class="modal-body"><p>${esc(byID(S.data.extensions, ext).name)} 提供 ${tools?.length || 0} 个工具</p>
 <div class="choices">${(tools || []).map((t) => `<code>${esc(t)}</code>`).join('')}</div></div>`
      )
    } finally {
      el.innerHTML = old
    }
  },
  'remove-ext': async ({ ext }) => {
    if (
      !(await confirmAction(
        '移除扩展？',
        '将从看板移除「' + byID(S.data.extensions, ext).name + '」。已保存的原始文件会保留。',
        '移除'
      ))
    )
      return
    await request('extensions/' + encodeURIComponent(ext), 'DELETE')
    toast('已移除扩展')
    changed()
  },
}

document.addEventListener('click', async (e) => {
  const el = e.target.closest('[data-do]')
  const action = el && (actions[el.dataset.do] || view?.actions?.[el.dataset.do])
  if (!action) return
  try {
    await action(el.dataset, el)
  } catch (err) {
    toast(err.message, true)
  }
})
document.addEventListener('input', (e) => {
  if (e.target.id === 'project-search') {
    const q = e.target.value.trim().toLocaleLowerCase()
    for (const card of $$('[data-project-row]')) card.hidden = !card.dataset.projectRow.toLocaleLowerCase().includes(q)
    $('.no-projects').hidden = !!$('[data-project-row]:not([hidden])')
  }
  if (e.target.id === 'search') {
    S.search = e.target.value
    renderTasks()
  }
})
document.addEventListener('change', async (e) => {
  const el = e.target
  if (el.id === 'monitor-project') location.hash = monitorRoute(el.value, S.query.get('state'))
  if (el.name === 'call-operation') location.hash = el.value ? 'calls?operationId=' + encodeURIComponent(el.value) : 'calls'
  if (el.dataset.launch) {
    const provider = byID(S.providers, el.dataset.launch)
    try {
      await saveLaunches(provider, { ...provider.launches, activeId: el.value })
    } catch (err) {
      el.value = provider.launches.activeId
      el.dispatchEvent(new Event('input', { bubbles: true }))
      toast(err.message, true)
    }
  }
})
document.addEventListener('submit', (e) => {
  if (!e.target.matches('.history-filters')) return
  e.preventDefault()
  const query = new URLSearchParams([...new FormData(e.target)].filter(([, v]) => v))
  location.hash = 'history?' + query
})
drawer.oncancel = (e) => {
  e.preventDefault()
  closeTask()
}
for (const dialog of [drawer, $('#modal')])
  dialog.addEventListener('click', (e) => {
    if (e.target !== dialog) return
    const r = dialog.getBoundingClientRect()
    if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom)
      dialog === drawer ? closeTask() : dialog.close()
  })
document.addEventListener('keydown', (e) => {
  if (
    e.defaultPrevented ||
    !S.loaded ||
    $('dialog[open]') ||
    e.target.closest('input,textarea,select,[contenteditable]')
  )
    return
  if (editor && editor.key(e)) return
  if (e.ctrlKey || e.metaKey || e.altKey) return
  if (e.key === '?') keyboardHelp()
  if (e.key.toLowerCase() === 'g') {
    e.preventDefault()
    findFeature()
  }
  if (e.key.toLowerCase() === 'c' && S.page === 'board') actions.new({})
  if (e.key === '/' && $('#search, #project-search')) {
    e.preventDefault()
    $('#search, #project-search').focus()
  }
})
applyAppearance()
bindChoices()
enableMoving()
window.addEventListener('hashchange', () => {
  $('#modal').close()
  if (S.page === 'task' && location.hash === '#board' && sessionStorage.getItem('vk-project') === S.project.id)
    queueUpdate({ projects: [S.project.id] })
  else refresh()
})
window.addEventListener('vk-change', ({ detail }) => {
  queueUpdate(typeof detail === 'string' && detail ? { projects: [detail] } : { global: true })
})
setInterval(() => {
  for (const el of $$('[data-time]')) el.textContent = relative(el.dataset.time)
  for (const el of $$('[data-start]')) el.textContent = duration(el.dataset.start)
}, 1000)
connect()
queueUpdate({ global: true })
