import { renderFiles, closeFileEditor } from './files.js'
import { renderDocuments, closeDocumentEditor } from './documents.js'
import { documentChoices } from './document-options.js'
import { selectAppearance, themeFor, themeKey, viewKey } from './appearance.js'
import { navigation, renderProjects, updateProjectRequests, findFeature } from './navigation.js'
import { bindChoices } from './choices.js'
import {
  state as S,
  $,
  $$,
  esc,
  api,
  returnToLogin,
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
import { boardPage, onboarding, renderTasks, operationMenu, enableMoving, workActions } from './board.js'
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
import { monitorContent, monitorRoute } from './monitor.js'
import { catalogPage, catalogActions, bindCatalog } from './catalog.js'
import { renderDetail, taskDocumentActions } from './detail.js'

const main = $('#main'),
  drawer = $('#task')
let online = false,
  editor,
  rendered = '',
  layout = '',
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
        if (page === 'requests') main.innerHTML = requestsPage()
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
  else if (page === 'event') more = 'events/' + id
  else if (page === 'run') more = 'runs/' + id
  else if (page === 'blueprint' && !editor?.matches(page, id, tab))
    more = 'blueprints/' + id + (tab ? '?version=' + encodeURIComponent(tab) : '')
  else if (page === 'task' && first) more = 'tasks/' + id
  const [data, projects, profiles, suppliers, requests, extra, nodes, builtins] =
    await Promise.all([
      full ? api('board') : S.data,
      full ? request('projects') : S.projects,
      full ? request('profiles') : S.profiles,
      full ? request(page === 'suppliers' ? 'suppliers' : 'suppliers?summary=true') : S.suppliers,
      request('requests?summary=true'),
      page === 'settings' ? Promise.all([request('settings'), request('settings/keys')]) : more ? request(more) : null,
      graph && !S.nodes.length ? request('nodes') : S.nodes,
      S.loaded ? S.builtins : request('types'),
    ])
  const linked =
    extra?.event?.projectId ||
    extra?.blueprint?.projectId ||
    extra?.card?.task.projectId ||
    (['requests', 'documents'].includes(page) && query.get('projectId')) ||
    (!first && (graph || page === 'task') ? S.project?.id : null)
  const project = full ? byID(projects, linked || localStorage.getItem('vk-project')) || projects[0] : S.project
  // 管理页仍可选择项目和默认代理，无需读取项目内的蓝图、操作和任务。
  const base = project && !management && page !== 'files' ? 'projects/' + project.id + '/' : ''
  const [catalog, blueprints, board, recent, choices] = base
    ? await Promise.all([
        request(base + 'catalog'),
        request(base + 'blueprints'),
        request(base + 'board?includeArchived=true'),
        S.style === 'b' && ['board','task'].includes(page)
          ? request('runs?projectId=' + project.id + '&limit=3') : null,
        graph || page === 'documents' || page === 'operations' ? documentChoices(project.id) : null,
      ])
    : [{ types: [], operations: [] }, [], { cards: [] }]
  if (hash !== location.hash) return
  if (linked) localStorage.setItem('vk-project', linked)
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
    blueprints,
    catalog,
    catalogLoaded: !!base,
    cards: board.cards,
    documents: choices?.documents || [],
    documentFolders: choices?.documentFolders || [],
    recentRuns: recent?.items || [],
    nodes,
    builtins,
    loaded: true,
  })
  navigation(online)
  if (page !== 'files' || !project) closeFileEditor()
  if (page !== 'documents' || !project) closeDocumentEditor()
  if (editor && !editor.matches(page, id, tab)) {
    editor.destroy()
    editor = null
  }
  main.classList.toggle('studio', graph && !!project)
  if (S.page !== 'task' && drawer.open) drawer.close()
  if (graph && project) {
    if (editor) await editor.refresh(extra, tab)
    else {
      const { openStudio } = await import('./blueprint/studio.js')
      editor = await openStudio(main, page, id, tab, extra)
    }
  } else if (!project && !management && S.page !== 'requests') {
    main.innerHTML = onboarding()
  } else
    switch (S.page) {
      case 'projects':
        if (S.projects.length) renderProjects(main)
        else main.innerHTML = onboarding()
        break
      case 'files':
        renderFiles(main)
        break
      case 'documents':
        await renderDocuments(main)
        break
      case 'board':
      case 'task': {
        if ($('.card.dragging')) return
        const signature = JSON.stringify([
          project,
          projects,
          catalog.operations,
          blueprints.map((h) => h.enabled),
          byID(profiles, project.defaultProfileId)?.value.provider,
          S.archived,
          S.view,
          S.style,
        ])
        if (!$('#tasks') || layout !== signature) {
          main.innerHTML = boardPage()
          layout = signature
        }
        renderTasks()
        if (page === 'task') await renderDetail(id, tab, extra)
        break
      }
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
        break
      case 'suppliers':
        renderSuppliers(main, first)
        break
      case 'event':
        main.innerHTML = eventPage(extra)
        break
      case 'monitor':
        main.innerHTML = historyPage()
        $('#monitor').innerHTML = monitorContent(query, extra)
        break
      case 'history': {
        const signature = JSON.stringify([projects, project, blueprints.map((h) => h.name), catalog.operations])
        if (first || !$('#history') || layout !== signature) {
          main.innerHTML = historyPage()
          layout = signature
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
  ...taskDocumentActions,
  ...settingsActions,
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
    if (id !== S.project?.id) {
      localStorage.setItem('vk-project', id)
      S.search = ''
      S.archived = false
    }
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
  'archive-view': () => {
    S.archived = !S.archived
    S.search = ''
    refresh()
  },
  view: ({ view }) => {
    if (S.archived) S.search = ''
    S.archived = false
    S.view = view
    localStorage.setItem(viewKey(S.style), view)
    refresh()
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
  const action = el && actions[el.dataset.do]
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
  if (S.page === 'task' && location.hash === '#board' && localStorage.getItem('vk-project') === S.project.id)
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
