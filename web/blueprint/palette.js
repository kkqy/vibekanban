import {
  state as S,
  $,
  esc,
  uid,
  projectPath,
  post,
  taskEvents,
  byID,
  toast,
  button,
  iconButton,
  blankGraph,
} from '../ui.js'
import { icon } from '../icons.js'
import { typeName, summary, definition } from '../fields.js'
import { properties, compatible, connect } from './document.js'
import { cardLayout, nodeIcon } from './cards.js'

const sections = {
  事件入口: 'event',
  任务和交互: 'action',
  控制流程: 'action',
  代理和工具: 'action',
  触发操作: 'action',
  变量: 'variable',
  项目和文件: 'function',
  常量: 'constant',
  计算与数组: 'function',
  读取属性: 'function',
  构造结构体: 'function',
}
function defaultValue(type) {
  if (type.endsWith('[]')) return []
  if (type === 'text') return ''
  if (type === 'bool') return false
  if (type === 'task') return S.cards[0]?.task
  if (type === 'agent')
    return (
      byID(S.profiles, S.project.defaultProfileId)?.value ||
      S.profiles[0]?.value || { provider: 'codex', model: '', instructions: '', mcpIds: [], skillIds: [] }
    )
  const t = definition(type)
  if (t?.kind === 'enum') return t.members[0].value
  if (t?.kind === 'struct') return Object.fromEntries(t.fields.map((f) => [f.id, defaultValue(f.type)]))
  return 0
}

// 给泛型节点推断本次拖线需要的类型，最终候选由后端生成的引脚筛选。
export function palette(s, bound) {
  const list = []
  function add(group, kind, config = {}, name = '', extra = {}) {
    const caption = name || S.nodes.find((d) => d.kind === kind)?.name
    list.push({ group, kind, config, name: caption, ...extra })
  }
  const type = bound?.pin.type || 'text'
  const itemType = type.endsWith('[]') ? type.slice(0, -2) : bound?.pin.type || 'task'
  for (const o of S.catalog.operations) add('事件入口', 'event.operation', { operationId: o.id }, o.name)
  for (const [event, name] of Object.entries(taskEvents)) add('事件入口', 'event.task', { event }, name)
  for (const kind of ['task.create', 'task.edit', 'task.archive', 'task.restore', 'task.delete', 'ui.show'])
    add('任务和交互', kind)
  add('任务和交互', 'ui.input', {
    fields: [{ id: 'reply', name: '回答', type, rule: { default: defaultValue(type) } }],
  })
  add('任务和交互', 'ui.choose', { itemType, multiple: type.endsWith('[]') })
  add('控制流程', 'branch')
  add('控制流程', 'fork', { outputs: ['a', 'b'] })
  add('控制流程', 'join', { count: 2 })
  add('控制流程', 'foreach', { itemType })
  for (const kind of ['agent.call', 'mcp.call', 'agent.default', 'agent.profile'])
    add(
      '代理和工具',
      kind,
      kind === 'agent.profile'
        ? { profileId: S.project.defaultProfileId || S.profiles[0]?.id }
        : kind === 'agent.call'
          ? { args: [], outputs: [], template: [] }
          : {}
    )
  for (const o of S.catalog.operations.filter((o) => o.target === 'project'))
    add('触发操作', 'operation.emit', { operationId: o.id }, '触发 · ' + o.name)
  for (const v of s.g.variables) {
    const variableId = v.id
    add('变量', 'variable.get', { variableId }, '读取' + v.name, { variableId })
    add('变量', 'variable.set', { variableId, path: [] }, '设置' + v.name, { variableId })
    for (const f of properties(v.type, true))
      add('变量', 'variable.set', { variableId, path: f.path }, '设置' + v.name + '.' + f.name, {
        variableId,
      })
    for (const f of properties(v.type))
      add('变量', 'field', { of: v.type, path: f.path }, '读取' + v.name + '.' + f.name, {
        variableId,
        reader: true,
      })
  }
  for (const k of [
    'project.name',
    'project.path',
    'project.description',
    'file.read',
    'board.list',
    'task.get',
  ])
    add('项目和文件', k)
  const shapes = [
    'task',
    'agent',
    ...S.catalog.types.filter((t) => t.kind === 'struct').map((t) => 'struct:' + t.id),
  ]
  const types = [
    'text',
    'bool',
    'int',
    'decimal',
    ...shapes,
    ...[...S.builtins, ...S.catalog.types].filter((t) => t.kind === 'enum').map((t) => 'enum:' + t.id),
  ]
  for (const t of bound?.pin.type ? [type] : types)
    add('常量', 'constant', { type: t, value: defaultValue(t) }, typeName(t) + '常量')
  if (!bound) add('常量', 'constant', { type: 'text[]', value: [] }, '数组常量')
  add('计算与数组', 'equals', { type })
  for (const k of ['and', 'or', 'not']) add('计算与数组', k)
  add('计算与数组', 'math', { type: type === 'int' ? 'int' : 'decimal', op: 'add' })
  add('计算与数组', 'convert', {
    of: bound?.pin.direction === 'out' ? type : 'int',
    type: bound?.pin.direction === 'in' ? type : 'text',
  })
  for (const k of ['array.count', 'array.at', 'array.filter']) {
    const conf = { itemType: k === 'array.count' && type === 'int' ? 'task' : itemType }
    if (k === 'array.filter' && itemType === 'task') conf.path = ['status']
    add('计算与数组', k, conf)
  }
  for (const t of shapes) {
    for (const f of properties(t))
      add('读取属性', 'field', { of: t, path: f.path }, typeName(t) + '.' + f.name)
    if (t !== 'task') add('构造结构体', 'struct.make', { type: t }, '构造' + typeName(t))
  }
  return list
}

function library(list, open = []) {
  const groups = new Map()
  for (const [i, o] of list.entries()) {
    if (!groups.has(o.group)) groups.set(o.group, [])
    groups.get(o.group)
      .push(`<button type="button" draggable="true" class="palette-item" data-index="${i}" title="${esc(o.name)}">
 <span class="palette-symbol bp-${sections[o.group]}">${nodeIcon(o.kind)}</span><span>${esc(o.name)}${o.join ? `<small>${esc(o.join.name)}${o.join.type ? ' · ' + esc(typeName(o.join.type)) : ''}</small>` : ''}</span></button>`)
  }
  return (
    [...groups]
      .map(
        ([
          name,
          buttons,
        ]) => `<details class="palette-group" data-kind="${['event', 'action'].includes(sections[name]) ? 'flow' : 'data'}" ${open.includes(name) ? 'open' : ''}>
 <summary>${name}${icon('down', 13)}</summary><div class="palette-options">${buttons.join('')}</div></details>`
      )
      .join('') || '<p class="hint">没有可连接的节点</p>'
  )
}
function bindSearch(box, items, add) {
  const input = box.querySelector('input[type=search]')
  function update() {
    const term = input.value.trim().toLowerCase()
    const tabs = box.querySelector('.palette-tabs')
    const current = tabs?.querySelector('[aria-pressed=true]')?.dataset.kind
    if (tabs) tabs.hidden = !!term
    for (const group of box.querySelectorAll('details')) {
      const buttons = [...group.querySelectorAll('button')]
      for (const btn of buttons)
        btn.hidden =
          !btn.textContent.toLowerCase().includes(term) &&
          !items[btn.dataset.index].kind.includes(term) &&
          !group.querySelector('summary').textContent.includes(term)
      group.hidden = !term && current ? current !== group.dataset.kind : !buttons.some((b) => !b.hidden)
      if (term) group.open = true
    }
    box.querySelector('.no-results').hidden = !term || !!box.querySelector('details:not([hidden])')
  }
  input.oninput = update
  for (const btn of box.querySelectorAll('.palette-tabs button')) {
    btn.onclick = () => {
      for (const tab of btn.parentElement.children) tab.setAttribute('aria-pressed', btn === tab)
      update()
      box.scrollTop = 0
    }
  }
  input.onkeydown = (e) => {
    if (e.key === 'Escape' && box.id === 'node-picker') closePicker()
    if (e.key === 'Enter' && !e.isComposing) {
      e.preventDefault()
      box.querySelector('details[open]:not([hidden]) button[data-index]:not([hidden])')?.click()
    }
  }
  box.onclick = (e) => {
    const item = e.target.closest('[data-index]')
    if (item) add(items[item.dataset.index])
  }
  box.ondragstart = (e) => {
    const i = e.target.closest('[data-index]')?.dataset.index
    if (i != null) {
      e.dataTransfer.effectAllowed = 'copy'
      e.dataTransfer.setData('application/vk-node', JSON.stringify(items[i]))
    }
  }
}
const search = `<label class="search">${icon('search', 15)}<input placeholder="搜索节点" type="search" aria-label="搜索节点" autocomplete="off"></label><p class="hint no-results" hidden>没有找到匹配的节点</p>`

export function renderPalette(s) {
  const box = $('#palette')
  const input = box.querySelector('input')?.value || ''
  const scroll = box.scrollTop
  const open = box.childElementCount
    ? [...box.querySelectorAll('details[open] summary')].map((x) => x.textContent.trim())
    : ['事件入口', '任务和交互', '变量', '常量', '项目和文件']
  const items = palette(s)
  const data = !!box.querySelector('.palette-tabs [data-kind=data][aria-pressed=true]')
  box.innerHTML =
    `<div class="palette-tabs" role="group" aria-label="节点分类">
    <button type="button" data-kind="flow" aria-pressed="${!data}">${icon('workflow', 16)}流程</button>
    <button type="button" data-kind="data" aria-pressed="${data}">${icon('braces', 16)}数据</button>
  </div>` +
    search +
    library(items, open)
  bindSearch(box, items, (item) => addNode(s, item))
  box.querySelector('input').value = input
  box.querySelector('input').oninput()
  box.scrollTop = scroll
}

export function closePicker() {
  $('#node-picker')?.remove()
}
export async function showPicker(s, pos, tail, variableId) {
  closePicker()
  if (s.readonly) return
  const holder = $('#workspace')
  const popup = document.createElement('section')
  popup.id = 'node-picker'
  const rect = holder.getBoundingClientRect()
  popup.innerHTML =
    `<div class="row spread"><b>${tail ? '接到 · ' + esc(tail.pin.name) : '添加节点'}</b>${iconButton('close-picker', '关闭节点菜单', 'close')}</div>` +
    search +
    '<div class="pick-list"><small>正在加载…</small></div>'
  holder.append(popup)
  const [x, y] = pos || s.canvas.middle()
  const p = s.canvas.graph.localToClient(x, y)
  popup.style.left = Math.max(6, Math.min(p.x - rect.left, rect.width - popup.offsetWidth - 8)) + 'px'
  popup.style.top = Math.max(6, Math.min(p.y - rect.top, rect.height - 400)) + 'px'
  popup.querySelector('button').onclick = closePicker
  let items = palette(s, tail)
  if (variableId) items = items.filter((o) => o.variableId === variableId)
  if (tail) {
    const nodes = items.map((o, i) => ({ id: String(i), kind: o.kind, config: o.config, at: [0, 0] }))
    const graph = { ...blankGraph(), nodes, variables: s.g.variables }
    const layout = await post(projectPath('ports'), { graph })
    items = items.flatMap((o, i) =>
      cardLayout(layout[i])
        .pins.filter(({ pin }) => compatible(tail.pin, pin) && !(o.reader && pin.direction === 'in'))
        .map(({ pin, x, y }) => ({ ...o, join: pin, offset: [x, y] }))
    )
  }
  if (!popup.isConnected) return
  popup.querySelector('.pick-list').innerHTML = library(items, Object.keys(sections))
  bindSearch(popup, items, (item) => {
    closePicker()
    addNode(s, item, pos, tail)
  })
  popup.querySelector('input').focus()
}

export async function addNode(s, item, pos, tail) {
  const id = uid()
  const [x, y] = pos || s.canvas.freeSpot()
  // 从任意方向拉线时，都让选中的引脚落在松手位置。
  const at = s.canvas.toDocument(tail ? [x - item.offset[0], y - item.offset[1]] : [x, y])
  const node = { id, kind: item.kind, at, config: structuredClone(item.config) }
  const extra = []
  if (item.reader) {
    const other = {
      id: uid(),
      kind: 'variable.get',
      at: [at[0] - 280, at[1]],
      config: { variableId: item.variableId },
    }
    extra.push(other)
  }
  try {
    await s.change(
      (g) => {
        if (tail) connect(g, tail, { id, pin: item.join })
        if (extra.length) g.edges.push({ kind: 'data', from: [extra[0].id, 'value'], to: [id, 'value'] })
        g.nodes.push(...extra, node)
        byID(g.composites, s.inside)?.members.push(id, ...extra.map((n) => n.id))
      },
      [id]
    )
    s.added(id, pos)
    if (['constant', 'mcp.call'].includes(item.kind)) s.configure(id)
  } catch (err) {
    toast(err.message, true)
  }
}

export function variableList(s) {
  const host = $('#variables')
  const variables = s.g.variables
  host.innerHTML =
    (s.readonly ? '' : button('variable-new', '新建变量', 'plus', 'btn compact')) +
    (variables.length
      ? variables
          .map((v) => {
            const active = s.live.find((l) => l.variableId === v.id)
            const val = active ? active.value : v.initial
            const id = `data-id="${esc(v.id)}"`
            return `<section class="var-row" data-var="${esc(v.id)}" draggable="${!s.readonly}">
 <div class="row spread"><b>${esc(v.name)}</b><small>${esc(typeName(v.type, s.catalog))}</small></div>
 <p>${esc(summary(v.type, val, s.catalog))}</p>
 <div class="row wrap">
 ${active ? (s.readonly ? '<small>当前共享值</small>' : button('variable-live', '当前值', '', 'text-btn', id)) : '<small>初始值</small>'}
 ${s.readonly ? '' : button('variable-add', '添加节点', '', 'text-btn', id) + iconButton('variable-config', '编辑变量定义', 'settings', id)}</div></section>`
          })
          .join('')
      : '<p class="hint">本蓝图还没有变量</p>')
  host.ondragstart = (e) => {
    const id = e.target.closest('[data-var]')?.dataset.var
    if (id) e.dataTransfer.setData('application/vk-variable', id)
  }
}
