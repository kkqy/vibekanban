import { icon } from './icons.js'
import {
  state as S,
  $,
  $$,
  esc,
  api,
  returnToLogin,
  pages,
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
import { boardPage, onboarding, renderTasks, operationMenu, enableMoving } from './board.js'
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
import { catalogPage, catalogActions } from './catalog.js'
import { renderDetail } from './detail.js'

const main = $('#main'),
  drawer = $('#task')
let online = false,
  editor,
  rendered = '',
  layout = '',
  busy = false,
  again = false,
  refreshTimer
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
  const status = value ? '已连接' : '正在重连'
  const el = $('#connection')
  el.classList.toggle('online', value)
  el.setAttribute('aria-label', status + '，查看运行状态')
  el.title = status + '，查看运行状态'
  $('#connection-text').textContent = status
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
  const logout = $('#logout')
  logout.hidden = S.session.local
  if (!S.session.local) logout.title = '退出登录（' + S.session.username + '）'

  const events = new EventSource('/api/stream')
  events.onopen = () => connected(true)
  events.addEventListener('logout', returnToLogin)
  events.onerror = () => {
    connected(false)
    // 普通断线由浏览器重连。代理返回 502 或会话失效时，浏览器停止重试，需重新检查会话。
    if (events.readyState === EventSource.CLOSED) setTimeout(connect, 3000)
  }
  events.onmessage = () => {
    if (!refreshTimer)
      refreshTimer = setTimeout(() => {
        refreshTimer = null
        refresh()
      }, 220)
  }
}

function nav() {
  const active =
    {
      extensions: 'agents',
      task: 'board',
      blueprint: 'blueprints',
      operations: 'blueprints',
      types: 'blueprints',
      run: 'history',
      event: 'history',
    }[S.page] || S.page
  const html = Object.entries(pages)
    .map(
      ([key, [name, glyph]]) =>
        `<a href="#${key}" ${key === active ? 'aria-current="page"' : ''}>${icon(glyph, 18)}${name}${key === 'requests' && S.requests.length ? `<span class="counter">${S.requests.length}</span>` : ''}</a>`
    )
    .join('')
  const nav = $('#nav')
  if (nav.dataset.page !== active + '-' + S.requests.length) {
    nav.innerHTML = html
    nav.dataset.page = active + '-' + S.requests.length
  }
  const settings = $('#settings-link')
  if (active === 'settings') settings.setAttribute('aria-current', 'page')
  else settings.removeAttribute('aria-current')
  document.title = (active === 'settings' ? '系统设置' : pages[active]?.[0] || '看板') + ' · VibeKanban'
}

async function load() {
  const hash = location.hash
  if (hash === '#agents/suppliers') {
    location.replace('#suppliers')
    return
  }
  const [route, search] = hash.slice(1).split('?')
  const [page = 'board', id, tab] = route.split('/')
  const query = new URLSearchParams(search)
  const graph = ['blueprint', 'run'].includes(page)
  const first = hash !== rendered || !S.loaded
  const more =
    page === 'event'
      ? 'events/' + id
      : page === 'run'
        ? 'runs/' + id
        : page === 'blueprint' && !editor?.matches(page, id)
          ? 'blueprints/' + id
          : page === 'task' && first
            ? 'tasks/' + id
            : ''
  const [data, projects, profiles, providers, suppliers, requests, extra, nodes, builtins] =
    await Promise.all([
      api('board'),
      request('projects'),
      request('profiles'),
      request('providers'),
      request('suppliers'),
      request('requests'),
      page === 'settings' ? Promise.all([request('settings'), request('settings/keys')]) : more ? request(more) : null,
      S.loaded ? S.nodes : request('nodes'),
      S.loaded ? S.builtins : request('types'),
    ])
  const linked =
    extra?.event?.projectId ||
    extra?.blueprint?.projectId ||
    extra?.card?.task.projectId ||
    (!first && (graph || page === 'task') ? S.project?.id : null)
  const project = byID(projects, linked || localStorage.getItem('vk-project')) || projects[0]
  const base = project ? 'projects/' + project.id + '/' : ''
  const [catalog, blueprints, board] = base
    ? await Promise.all([
        request(base + 'catalog'),
        request(base + 'blueprints'),
        request(base + 'board?includeArchived=true'),
      ])
    : [{ types: [], operations: [] }, [], { cards: [] }]
  if (hash !== location.hash) return
  if (linked) localStorage.setItem('vk-project', linked)
  Object.assign(S, {
    page: page || 'board',
    id,
    tab,
    query,
    data,
    projects,
    project,
    profiles,
    providers,
    suppliers,
    requests,
    blueprints,
    catalog,
    cards: board.cards,
    nodes,
    builtins,
    loaded: true,
  })
  nav()
  if (editor && !editor.matches(page, id)) {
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
  } else if (!project && !['agents', 'suppliers', 'extensions', 'requests', 'settings'].includes(S.page)) {
    main.innerHTML = onboarding()
  } else
    switch (S.page) {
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
      case 'history':
        if (
          first ||
          !$('#history') ||
          layout !== JSON.stringify([projects, project, blueprints.map((h) => h.name), catalog.operations])
        ) {
          main.innerHTML = historyPage()
          layout = JSON.stringify([projects, project, blueprints.map((h) => h.name), catalog.operations])
        }
        await renderHistory()
        break
      default:
        location.hash = 'board'
    }
  if (first && page !== 'task' && !graph) window.scrollTo(0, 0)
  rendered = hash
}

// 合并短时间内的通知，画布和打开的表单保留本地状态。
async function refresh() {
  if (busy) {
    again = true
    return
  }
  busy = true
  try {
    await load()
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
    if (again) {
      again = false
      refresh()
    }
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
  ...settingsActions,
  ...supplierActions,
  theme: () => {
    const mode = document.documentElement.dataset.theme === 'light' ? 'dark' : 'light'
    localStorage.setItem('vk-theme', mode)
    setTheme(mode)
    editor?.theme()
  },
  keys: keyboardHelp,
  system: () => systemInfo(online),
  logout: async () => {
    await request('auth/logout', 'POST')
    returnToLogin()
  },
  reload: refresh,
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
    changed()
    toast('任务已删除')
  },
  archive: async ({ id }) => {
    const archived = !task(id).archivedAt
    await patch('tasks/' + id, { archived })
    closeTask()
    toast(archived ? '任务已归档' : '任务已恢复')
    changed()
  },
  'archive-view': () => {
    S.archived = !S.archived
    S.search = ''
    refresh()
  },
  view: ({ view }) => {
    S.view = view
    localStorage.setItem('vk-view', view)
    refresh()
  },
  clear: () => {
    S.search = $('#search').value = ''
    renderTasks()
  },
  'op-list': ({ task }) => operationMenu(task),
  trigger: ({ op, task }) => triggerOperation(byID(S.catalog.operations, op), task),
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
  if (e.target.id === 'search') {
    S.search = e.target.value
    renderTasks()
  }
})
document.addEventListener('change', async (e) => {
  const el = e.target
  if (el.id === 'project') {
    if (el.value === '+') {
      el.value = S.project.id
      projectEditor()
      return
    }
    localStorage.setItem('vk-project', el.value)
    S.search = ''
    S.archived = false
    if (S.page === 'history') location.hash = 'history'
    refresh()
  }
  if (el.dataset.launch) {
    const provider = byID(S.providers, el.dataset.launch)
    try {
      await saveLaunches(provider, { ...provider.launches, activeId: el.value })
      changed()
    } catch (err) {
      el.value = provider.launches.activeId
      toast(err.message, true)
    }
  }
  if (el.dataset.statusId) {
    try {
      await patch('tasks/' + el.dataset.statusId, { status: el.value })
      changed()
    } catch (err) {
      el.value = task(el.dataset.statusId).status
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
  if (e.key.toLowerCase() === 'c' && S.page === 'board') actions.new({})
  if (e.key === '/' && $('#search')) {
    e.preventDefault()
    $('#search').focus()
  }
})
enableMoving()
window.addEventListener('hashchange', () => {
  $('#modal').close()
  refresh()
})
window.addEventListener('vk-change', refresh)
setInterval(() => {
  for (const el of $$('[data-time]')) el.textContent = relative(el.dataset.time)
  for (const el of $$('[data-start]')) el.textContent = duration(el.dataset.start)
}, 1000)
connect()
refresh()
