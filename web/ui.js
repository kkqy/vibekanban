import { icon } from './icons.js'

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
  data: null,
  page: 'board',
  view: localStorage.getItem('vk-view') || 'board',
  search: '',
  project: '',
  priority: '',
  agent: '',
  status: '',
  kind: '',
  task: null,
  tab: 'overview',
}

export const pages = {
  board: ['任务看板', 'board'],
  history: ['执行记录', 'history'],
  agents: ['代理管理', 'robot'],
  extensions: ['扩展库', 'blocks'],
}
export const stages = [
  {
    id: 'todo',
    title: '待处理',
    icon: 'inbox',
    empty: '暂无待处理任务',
    states: ['draft', 'queued', 'failed', 'stopped'],
  },
  { id: 'running', title: '执行中', icon: 'bolt', empty: '暂无运行中的任务', states: ['running'] },
  { id: 'review', title: '待验收', icon: 'eye', empty: '暂无待验收任务', states: ['review'] },
  { id: 'done', title: '已完成', icon: 'check', empty: '暂无已完成任务', states: ['done'] },
]
export const statusNames = {
  draft: '草稿',
  queued: '排队中',
  running: '执行中',
  failed: '执行失败',
  stopped: '已停止',
  review: '待验收',
  done: '已完成',
}
export const priorities = { urgent: '紧急', high: '高优先级', normal: '普通', low: '低优先级' }
export const agentName = (id) => state.data.agents.find((a) => a.id === id)?.name || '未分配'
export const stageFor = (task) => stages.find((item) => item.states.includes(task.status))
export const option = (value, label, selected, disabled = false) =>
  `<option value="${esc(value)}" ${selected === value ? 'selected' : ''} ${disabled ? 'disabled' : ''}>${esc(label)}</option>`
export const agentMark = (id) =>
  `<span class="agent-mark ${esc(id || 'none')}" aria-hidden="true">${{ codex: 'C', claude: 'Cl', gemini: 'G', opencode: 'O', api: 'V' }[id] || icon('robot', 14)}</span>`
export const priority = (level) =>
  `<span class="priority ${level}"><i><b></b><b></b><b></b></i>${priorities[level]}</span>`
export const badge = (t) =>
  `<span class="badge ${t.status}">${icon(t.status === 'failed' ? 'error' : stageFor(t).id, 14)}${statusNames[t.status]}</span>`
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
export function defaultAgent() {
  const available = state.data.agents.filter((a) => a.available).map((a) => a.id)
  return (
    [localStorage.getItem('vk-agent'), state.data.defaultAgent, ...available].find((id) =>
      available.includes(id)
    ) || ''
  )
}

export function button(action, label, name, style = 'btn', extra = '') {
  return `<button type="button" class="${style}" data-do="${action}" ${extra}>${name ? icon(name, 17) : ''}${label}</button>`
}
export function iconButton(action, label, name, extra = '') {
  return `<button type="button" class="icon-btn" data-do="${action}" title="${esc(label)}" aria-label="${esc(label)}" ${extra}>${icon(name)}</button>`
}
export function empty(name, title, text = '', actions = '') {
  return `<div class="empty"><span class="empty-icon">${icon(name, 28)}</span><h2>${title}</h2><p>${text}</p>${actions}</div>`
}
export async function api(url, method = 'GET', body) {
  const response = await fetch('/api/' + url, {
    method,
    headers: body ? { 'Content-Type': 'application/json' } : {},
    body: body ? JSON.stringify(body) : undefined,
  })
  if (!response.ok) {
    const message = await response.text()
    let error
    try {
      error = JSON.parse(message).error
    } catch {
      error = message
    }
    throw new Error(error || '操作失败，请重试')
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
