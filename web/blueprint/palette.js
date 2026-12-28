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
import { typeName, summary, definition, hasSession } from '../fields.js'
import { properties, compatible, connect } from './document.js'
import { cardLayout, nodeIcon } from './cards.js'
import { sortable } from './options.js'

const sections = {
  事件入口: 'event',
  任务管理: 'action',
  控制流程: 'action',
  代理和工具: 'action',
  触发操作: 'action',
  变量: 'variable',
  项目和文件: 'function',
  开发工具: 'action',
  交互和调试: 'action',
  比较和选择: 'function',
  文本: 'function',
  数组: 'function',
  数学和时间: 'function',
  常量: 'constant',
  数组常量: 'constant',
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
  for (const kind of ['task.create', 'task.edit', 'task.archive', 'task.restore', 'task.delete', 'task.note'])
    add('任务管理', kind)
  for (const kind of ['task.session.get', 'task.session.set', 'task.session.remove']) add('任务管理', kind)
  for (const k of ['ui.show', 'ui.diff', 'ui.confirm']) add('交互和调试', k)
  if (!hasSession(type))
    add('交互和调试', 'ui.input', {
      fields: [{ id: 'reply', name: '回答', type, rule: { default: defaultValue(type) } }],
    })
  add('交互和调试', 'ui.choose', { itemType, multiple: type.endsWith('[]') })
  add('交互和调试', 'ui.buttons', {
    buttons: [
      { id: 'first', name: '接受修改' },
      { id: 'second', name: '继续修改' },
    ],
  })
  for (const k of ['debug.log', 'debug.break']) add('交互和调试', k, { type })
  add('交互和调试', 'debug.error')
  const keyType = type.startsWith('enum:')
    ? type
    : ['int', 'text'].includes(bound?.pin.type)
      ? type
      : 'enum:status'
  const cases = keyType.startsWith('enum:')
    ? []
    : [0, 1].map((i) => ({
        id: 'option' + i,
        name: '选项 ' + (i + 1),
        value: keyType === 'int' ? i : String(i),
      }))
  add('控制流程', 'branch')
  add('控制流程', 'switch', { keyType, cases })
  add('控制流程', 'fork', { outputs: ['a', 'b'] })
  add('控制流程', 'join', { count: 2 })
  add('控制流程', 'foreach', { itemType })
  for (const k of ['for', 'while', 'break', 'continue', 'delay', 'wait', 'once', 'gate', 'end'])
    add('控制流程', k)
  for (const kind of ['agent.call', 'session.continue', 'session.agent', 'mcp.call', 'agent.default', 'agent.profile'])
    add(
      '代理和工具',
      kind,
      kind === 'agent.profile'
        ? { profileId: S.project.defaultProfileId || S.profiles[0]?.id }
        : kind === 'agent.call' || kind === 'session.continue'
          ? { args: [], outputs: [], template: [] }
          : {}
    )
  for (const o of S.catalog.operations)
    add(
      '触发操作',
      'operation.emit',
      { operationId: o.id },
      '触发' + (o.target === 'task' ? '任务' : '项目') + '操作 · ' + o.name
    )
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
    'board.list',
    'board.stats',
    'task.get',
    'task.history',
    'task.results',
    'run.info',
    'file.read',
    'file.list',
    'file.exists',
    'file.search',
  ])
    add('项目和文件', k)
  for (const k of ['file.write', 'file.append', 'git.status', 'git.diff', 'git.log']) add('开发工具', k)
  add('开发工具', 'project.command', { commandId: S.project.commands?.[0]?.id || '' })
  const definitions = [...S.builtins, ...S.catalog.types]
  const shapes = [
    'task',
    'agent',
    ...definitions
      .filter((t) => t.kind === 'struct' && !['task', 'agent'].includes(t.id))
      .map((t) => 'struct:' + t.id),
  ]
  const types = [
    'text',
    'bool',
    'int',
    'decimal',
    ...shapes,
    ...definitions.filter((t) => t.kind === 'enum').map((t) => 'enum:' + t.id),
  ]
  for (const t of bound?.pin.type ? [type] : [...types, ...types.map((t) => t + '[]')]) {
    if (hasSession(t)) continue
    add(
      t.endsWith('[]') ? '数组常量' : '常量',
      'constant',
      { type: t, value: defaultValue(t) },
      typeName(t) + '常量'
    )
  }
  add('比较和选择', 'compare', { type, op: 'eq' })
  add('比较和选择', 'equals', { type })
  for (const k of ['and', 'or', 'not']) add('比较和选择', k)
  for (const k of ['provided', 'select']) add('比较和选择', k, { type })
  add('比较和选择', 'empty', { type: type.endsWith('[]') ? type : 'text' })
  add('比较和选择', 'between', { type: type === 'int' ? 'int' : 'decimal' })
  add('比较和选择', 'pick', { type, keyType, cases })
  add('比较和选择', 'coalesce', { type, count: 2 })
  if (!hasSession(type))
    add('比较和选择', 'convert', {
      of: bound?.pin.direction === 'out' ? type : 'int',
      type: bound?.pin.direction === 'in' ? type : 'text',
    })
  const argument = bound?.pin.direction === 'out' && bound.pin.type
  add(
    '文本',
    'text.format',
    argument
      ? {
          args: [{ id: 'param', name: bound.pin.name, type, rule: { optional: true } }],
          template: [{ input: 'param' }],
        }
      : { args: [], template: [] }
  )
  add('文本', 'text.concat', { count: 2 })
  for (const k of ['split', 'join', 'contains', 'replace', 'slice', 'length', 'trim', 'match'])
    add('文本', 'text.' + k)
  for (const k of [
    'make',
    'append',
    'merge',
    'remove',
    'contains',
    'find',
    'filter',
    'unique',
    'sort',
    'slice',
    'project',
    'diff',
    'intersect',
    'count',
    'at',
  ]) {
    const conf = { itemType: k === 'count' && type === 'int' ? 'task' : itemType }
    if (['make', 'merge'].includes(k)) conf.count = 2
    if (['filter', 'find'].includes(k) && itemType === 'task') conf.path = ['status']
    if (['sort', 'project'].includes(k)) {
      if (k === 'project' && !properties(itemType).length) conf.itemType = 'task'
      const fields = properties(conf.itemType).filter((f) => k === 'project' || sortable(f.type))
      const field =
        fields.find((f) => bound?.pin.direction === 'in' && f.type === itemType) ||
        fields.find((f) => f.type === 'text') ||
        fields[0]
      if (field) conf.path = field.path
      else if (k === 'sort' && !sortable(conf.itemType)) continue
    }
    add('数组', 'array.' + k, conf)
  }
  add('数学和时间', 'math', { type: type === 'int' ? 'int' : 'decimal', op: 'add' })
  add('数学和时间', 'random', { type: type === 'decimal' ? 'decimal' : 'int' })
  for (const k of ['time.now', 'time.format', 'time.add', 'time.diff']) add('数学和时间', k)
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
    : ['事件入口', '任务管理', '变量', '常量', '项目和文件']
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
    if (['constant', 'mcp.call', 'project.command', 'text.format', 'ui.buttons'].includes(item.kind))
      s.configure(id)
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
            const local = v.scope === 'run' || v.scope === 'branch'
            const active = !local && s.live.find((l) => l.variableId === v.id)
            const values =
              v.scope === 'run'
                ? s.detail?.localValues
                : s.detail?.branchValues?.[byID(s.steps, s.stepId)?.branchId]
            const val = active ? active.value : (values?.[v.id] ?? v.initial)
            const scope = v.scope === 'run' ? '本次执行' : v.scope === 'branch' ? '当前分支' : '蓝图共享'
            const id = `data-id="${esc(v.id)}"`
            return `<section class="var-row" data-var="${esc(v.id)}" draggable="${!s.readonly}">
 <div class="row spread"><b>${esc(v.name)}</b><small>${scope} · ${esc(typeName(v.type, s.catalog))}</small></div>
 <p>${esc(summary(v.type, val, s.catalog))}</p>
 <div class="row wrap">
 ${active ? (s.readonly ? '<small>当前共享值</small>' : button('variable-live', '当前值', '', 'text-btn', id)) : values && v.id in values ? '<small>当前值</small>' : '<small>初始值</small>'}
 ${s.readonly ? '' : button('variable-add', '添加节点', '', 'text-btn', id) + iconButton('variable-config', '编辑变量定义', 'settings', id)}</div></section>`
          })
          .join('')
      : '<p class="hint">本蓝图还没有变量</p>')
  host.ondragstart = (e) => {
    const id = e.target.closest('[data-var]')?.dataset.var
    if (id) e.dataTransfer.setData('application/vk-variable', id)
  }
}
