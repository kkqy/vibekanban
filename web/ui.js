import { icon } from './icons.js'
import { readAppearance } from './appearance.js'

export const $ = (selector) => document.querySelector(selector)
export const $$ = (selector) => [...document.querySelectorAll(selector)]
export const esc = (value) =>
  String(value ?? '').replace(
    /[&<>"']/g,
    (char) =>
      ({
        '&': '&amp;',
        '<': '&lt;',
        '>': '&gt;',
        '"': '&quot;',
        "'": '&#39;',
      })[char]
  )

export const state = {
  ...readAppearance(),
  page: 'board',
  search: '',
  archived: false,
  data: {},
  projects: [],
  modulePages: [],
  profiles: [],
  providers: [],
  suppliers: [],
  requests: [],
  cards: [],
  documents: [],
  documentFolders: [],
  recentRuns: [],
  project: null,
  blueprints: [],
  catalog: { types: [], operations: [] },
  builtins: [],
  nodes: [],
}
export const moduleEnabled = id => state.modulePages.some(page => page.moduleId === id)
export const stages = [
  { id: 'todo', title: '未完成', icon: 'todo' },
  { id: 'doing', title: '进行中', icon: 'running' },
  { id: 'done', title: '已完成', icon: 'done' },
]
export const statusNames = {
  todo: '未完成',
  doing: '进行中',
  done: '已完成',
  queued: '等待执行',
  running: '执行中',
  waiting: '等待交互',
  completed: '已完成',
  failed: '已失败',
  stopped: '已停止',
  ready: '排队',
  evaluating: '取参中',
  calling: '调用中',
  interrupted: '已中断',
  succeeded: '已完成',
  cancelled: '已取消',
}
export const taskEvents = {
  'task.added': '任务添加',
  'task.edited': '任务编辑',
  'task.status': '任务状态变化',
  'task.archived': '任务归档',
  'task.restored': '任务恢复',
  'task.deleted': '任务删除',
}
export const documentEvents = {
  'document.created': '文档创建',
  'document.edited': '文档编辑',
  'document.moved': '文档移动',
  'document.deleted': '文档删除',
  'document.restored': '文档恢复',
}
export const targetNames = { project: '项目', task: '任务', document: '文档' }
export const byID = (items, id) => items?.find((t) => t.id === id)
export const providerName = (id) =>
  byID(state.providers, id)?.name || (id === 'api' ? '旧版 API 代理（已停用）' : id || '未配置')
export const graphName = (id) => byID(state.blueprints, id)?.name || '蓝图'
export const projectName = (id) => byID(state.projects, id)?.name || '项目'
// 标签页独立选项目。只有新标签尚未选择时才用浏览器最近打开的项目。
export function selectProject(id) {
  sessionStorage.setItem('vk-project', id)
  localStorage.setItem('vk-project', id)
  if (state.project?.id !== id) {
    state.search = ''
    state.archived = false
  }
}
export const uid = () => crypto.getRandomValues(new Uint32Array(2)).join('-')
export const versionLabel = (h) =>
  h.activeVersion === h.savedVersion
    ? (h.busy ? '运行中 ' : '已生效 ') + 'v' + h.activeVersion
    : `正在运行 v${h.activeVersion}，已保存的 v${h.savedVersion} 将在空闲后生效`
export const blueprintStatus = (h) => !h.enabled ? '已停用' : h.problem ? '暂停接收事件' : '已启用'
export const badge = (status, label = statusNames[status] || status) =>
  `<span class="badge ${esc(status)}">${esc(label)}</span>`
export const changed = (projectId) => window.dispatchEvent(new CustomEvent('vk-change', { detail: projectId }))
// 地址不变时不会触发 hashchange，由写入方指定需要刷新的范围。
export function navigateOrRefresh(route, projectId) {
  if (location.hash === '#' + route) changed(projectId)
  else location.hash = route
}
export function jsonPanel(title, value, open = false) {
  return `<details class="values" ${open ? 'open' : ''}><summary>${esc(title)}</summary><pre class="path">${esc(JSON.stringify(value, null, 2))}</pre></details>`
}
export const request = (path, method = 'GET', body) => api('v1/' + path, method, body)
export const post = (path, body) => request(path, 'POST', body)
export const patch = (path, body) => request(path, 'PATCH', body)
export const projectPath = (path) => `projects/${state.project.id}/${path}`
export const documentRoute = (projectId, id) =>
  'documents' + (id ? '/' + id : '') + '?projectId=' + encodeURIComponent(projectId)
export const option = (value, label, selected, disabled = false) =>
  `<option value="${esc(value)}" ${selected === value ? 'selected' : ''} ${disabled ? 'disabled' : ''}>${esc(label)}</option>`
export const agentMark = (id) =>
  `<span class="agent-mark ${esc(id || 'none')}" aria-hidden="true">${{ codex: 'C', claude: 'Cl', gemini: 'G', opencode: 'O' }[id] || icon('robot', 14)}</span>`
export const date = (time) =>
  new Date(time).toLocaleString('zh-CN', {
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
export const stamp = (time) => new Date(time).toLocaleTimeString('zh-CN', { hour12: false })
export function relative(time) {
  const seconds = Math.max(0, (Date.now() - Date.parse(time)) / 1000)
  if (seconds < 60) return '刚刚'
  if (seconds < 3600) return Math.floor(seconds / 60) + ' 分钟前'
  if (seconds < 86400) return Math.floor(seconds / 3600) + ' 小时前'
  if (seconds < 604800) return Math.floor(seconds / 86400) + ' 天前'
  return date(time)
}
export function duration(start, end) {
  let sec = Math.max(0, Math.floor(((end ? Date.parse(end) : Date.now()) - Date.parse(start)) / 1000))
  return [Math.floor(sec / 3600), Math.floor(sec / 60) % 60, sec % 60]
    .map((n) => String(n).padStart(2, '0'))
    .join(':')
}
export function callDuration(ms) {
  if (ms < 1000) return ms + ' 毫秒'
  if (ms < 60000) return (ms / 1000).toLocaleString('zh-CN', { maximumFractionDigits: 2 }) + ' 秒'
  const seconds = Math.floor(ms / 1000)
  const hours = Math.floor(seconds / 3600)
  return (hours ? hours + ' 小时 ' : '') + (Math.floor(seconds / 60) % 60) + ' 分 ' + (seconds % 60) + ' 秒'
}
export function fileSize(bytes) {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 ** 2) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / 1024 ** 2).toFixed(1) + ' MB'
}
export function button(action, label, name, style = 'btn', extra = '') {
  return `<button type="button" class="${style}" data-do="${action}" ${extra}>${name ? icon(name, 17) : ''}${label}</button>`
}
export function blueprintToggle({ id, enabled, problem }) {
  const disabled = !enabled && problem ? ` disabled title="${esc(problem)}"` : ''
  return button('toggle', enabled ? '停用' : '启用', enabled ? 'pause' : 'play', 'btn compact',
    `data-id="${esc(id)}"${disabled}`)
}
export function iconButton(action, label, name, extra = '') {
  return `<button type="button" class="icon-btn" data-do="${action}" title="${esc(label)}" aria-label="${esc(label)}" ${extra}>${icon(name)}</button>`
}
export function empty(name, title, text = '', actions = '') {
  return `<div class="empty"><span class="empty-icon">${icon(name, 28)}</span><h2>${title}</h2><p>${text}</p>${actions}</div>`
}
let leaving = false
export function returnToLogin() {
  if (leaving) return
  leaving = true
  location.reload()
}

export async function api(url, method = 'GET', body, signal) {
  const response = await fetch('/api/' + url, {
    method,
    signal,
    headers: body ? { 'Content-Type': 'application/json' } : {},
    body: body ? JSON.stringify(body) : undefined,
  })
  if (response.status === 204) return
  if (response.status === 401) returnToLogin()
  if (!response.ok) {
    const message = await response.text()
    let problem
    try {
      problem = JSON.parse(message)
    } catch {
      problem = { error: message }
    }
    throw Object.assign(new Error(problem?.error || '操作失败，请重试'), {
      status: response.status,
      code: problem?.code,
      diagnostics: problem?.diagnostics,
    })
  }
  return response.json()
}

let toastTimer
export function toast(text, error = false) {
  const el = $('#toast') || document.createElement('div')
  el.id = 'toast'
  el.setAttribute('role', 'status')
  const dialog =
    document.querySelector('dialog[open]#confirm') ||
    document.querySelector('dialog[open]#modal') ||
    document.querySelector('dialog[open]#task')
  ;(dialog || document.body).append(el)
  el.innerHTML = icon(error ? 'error' : 'check', 18) + esc(text)
  el.className = error ? 'show alert' : 'show'
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (el.className = ''), error ? 5000 : 2700)
}
export function showModal(title, content, style = '') {
  const modal = $('#modal')
  modal.className = style
  modal.innerHTML = `<div class="modal-head"><h2 id="modal-title">${title}</h2>${iconButton('close', '关闭', 'close')}</div>${content}`
  if (!modal.open) modal.showModal()
}
export async function confirmAction(title, text, action) {
  const dialog = $('#confirm')
  dialog.innerHTML = `<form method="dialog"><div class="modal-body">
    <h2 id="confirm-title">${esc(title)}</h2><p>${esc(text)}</p></div>
    <footer><button class="btn" value="no" autofocus>取消</button>
    <button class="btn danger" value="yes">${esc(action)}</button></footer></form>`
  dialog.returnValue = ''
  dialog.showModal()
  return new Promise((resolve) => (dialog.onclose = () => resolve(dialog.returnValue === 'yes')))
}

export function modalForm(title, content, label, submit, style = '', back = '取消') {
  showModal(
    esc(title),
    `<form method="post" aria-labelledby="modal-title">
 <div class="modal-body form-body">${content}<p class="form-error" role="alert"></p></div>
 <footer>${button('close', back)}<button type="submit" class="btn primary">${esc(label)}</button></footer>
 </form>`,
    style
  )
  const form = $('#modal form')
  form.onsubmit = async (e) => {
    e.preventDefault()
    const error = form.querySelector('.form-error')
    error.textContent = ''
    if (e.submitter) e.submitter.disabled = true
    try {
      const result = await submit(new FormData(form), form)
      if (result !== false && form.isConnected) $('#modal').close()
    } catch (err) {
      error.textContent = err.message
      error.scrollIntoView({ block: 'nearest' })
    } finally {
      if (e.submitter) e.submitter.disabled = false
    }
  }
  return form
}

export function field(name, label, control, help = '') {
  const id = 'in-' + uid()
  const attrs = `id="${id}" name="${esc(name)}"${help ? ' aria-describedby="' + id + '-help"' : ''}`
  return `<div class="field"><label for="${id}">${esc(label)}</label>${control.replace(/^<(input|textarea|select)/, '<$1 ' + attrs)}${help ? `<small id="${id}-help">${esc(help)}</small>` : ''}</div>`
}
export const input = (name, label, value = '', attrs = '', help = '') =>
  field(name, label, `<input value="${esc(value)}" ${attrs}>`, help)
export const area = (name, label, value = '', attrs = 'rows="4"', help = '') =>
  field(name, label, `<textarea ${attrs}>${esc(value)}</textarea>`, help)
export const select = (name, label, opts, attrs = '', help = '') =>
  field(name, label, `<select ${attrs}>${opts}</select>`, help)
export function check(name, label, enabled = false, attrs = '') {
  const id = 'check-' + uid()
  return `<div class="check-line row"><input type="checkbox" name="${esc(name)}" id="${id}" ${enabled ? 'checked' : ''} ${attrs}><label for="${id}">${esc(label)}</label></div>`
}
export function actionLink(url, label, glyph = '', style = 'btn') {
  return `<a href="#${esc(url)}" class="${style}">${glyph ? icon(glyph, 16) : ''}${esc(label)}</a>`
}
export function runRow(r) {
  return `<a class="history-row" href="#run/${r.id}"><span class="event-icon ${r.status}">${icon(r.status === 'failed' ? 'error' : r.status === 'waiting' ? 'pause' : 'network')}</span>
 <span><b>${esc(graphName(r.blueprintId))} <small>v${r.version}</small>${r.entryNumber ? ` <small>入口 ${r.entryNumber}</small>` : ''}</b>
 <span class="summary run-context"><time>${date(r.createdAt)}</time><span>${r.taskIds?.length ? '任务 #' + r.taskIds.join('、#') : '未关联任务'}</span>${r.retryOf ? '<span>重试</span>' : ''}</span></span>${badge(r.status)}</a>`
}
export const blankGraph = () => ({
  format: 1,
  variables: [],
  nodes: [],
  edges: [],
  groups: [],
  composites: [],
})
