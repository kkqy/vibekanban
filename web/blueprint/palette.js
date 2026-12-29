import {
  state as S,
  $,
  esc,
  uid,
  projectPath,
  post,
  taskEvents,
  documentEvents,
  targetNames,
  byID,
  toast,
  button,
  iconButton,
  blankGraph,
} from '../ui.js'
import { icon } from '../icons.js'
import { typeName, summary, definition, hasSession, builtinShapes } from '../fields.js'
import { properties, compatible, connect } from './document.js'
import { cardLayout, nodeIcon } from './cards.js'
import { sortable } from './options.js'

function defaultValue(type) {
  if (type.endsWith('[]')) return []
  if (type === 'text') return ''
  if (type === 'bool') return false
  if (type === 'task') return S.cards[0]?.task
  if (type === 'document') return S.documents[0]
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

// 节点库提供静态分组与初值。项目内容和拖线类型决定本次创建的选项，连接前仍由后端生成引脚。
export function palette(s, bound) {
  const list = []
  const pin = bound?.pin
  const type = pin?.type || 'text'
  const itemType = type.endsWith('[]') ? type.slice(0, -2) : pin?.type || 'task'
  const definitions = [...S.builtins, ...S.catalog.types]
  const shapes = [
    ...builtinShapes,
    ...definitions
      .filter((t) => t.kind === 'struct' && !builtinShapes.includes(t.id))
      .map((t) => 'struct:' + t.id),
  ]
  for (const { kind, name, menu } of [...S.nodes].sort((a, b) => a.menu.order - b.menu.order)) {
    const { group, style } = menu
    const add = (config, caption = name, extra) =>
      list.push({ group, style, kind, config, name: caption, ...extra })
    const config = { ...menu.preset }
    if (config.type && pin?.type) config.type = type
    if (config.itemType) config.itemType = itemType
    if (config.keyType) {
      if (type.startsWith('enum:') || ['int', 'text'].includes(pin?.type)) config.keyType = type
      config.cases = config.keyType.startsWith('enum:')
        ? []
        : [0, 1].map((i) => ({
            id: 'option' + i,
            name: '选项 ' + (i + 1),
            value: type === 'int' ? i : String(i),
          }))
    }
    switch (kind) {
      case 'event.operation':
      case 'operation.emit':
        for (const o of S.catalog.operations)
          add(
            { operationId: o.id },
            kind === 'event.operation' ? o.name : '触发' + targetNames[o.target] + '操作 ' + o.name
          )
        continue
      case 'event.task':
      case 'event.document':
        for (const [event, label] of Object.entries(kind === 'event.document' ? documentEvents : taskEvents)) add({ event }, label)
        continue
      case 'ui.input':
        if (hasSession(type)) continue
        config.fields = [{ id: 'reply', name: '回答', type, rule: { default: defaultValue(type) } }]
        break
      case 'ui.choose':
        config.multiple = type.endsWith('[]')
        break
      case 'agent.profile':
        config.profileId = S.project.defaultProfileId || S.profiles[0]?.id
        break
      case 'project.command':
        config.commandId = S.project.commands?.[0]?.id || ''
        break
      case 'variable.get':
        // 每个变量的读取、写入与属性选项排在一起。
        for (const v of s.g.variables) {
          const variableId = v.id
          add({ variableId }, '读取' + v.name, { variableId })
          const setter = { kind: 'variable.set', variableId }
          add({ variableId, path: [] }, '设置' + v.name, setter)
          for (const f of properties(v.type, true))
            add({ variableId, path: f.path }, '设置' + v.name + '.' + f.name, setter)
          for (const f of properties(v.type))
            add({ of: v.type, path: f.path }, '读取' + v.name + '.' + f.name, {
              kind: 'field',
              variableId,
              reader: true,
            })
        }
        continue
      case 'variable.set':
        continue
      case 'constant': {
        const types = [
          'text',
          'bool',
          'int',
          'decimal',
          ...shapes,
          ...definitions.filter((t) => t.kind === 'enum').map((t) => 'enum:' + t.id),
        ]
        for (const t of pin?.type ? [type] : [...types, ...types.map((t) => t + '[]')]) {
          if (!hasSession(t))
            add({ type: t, value: defaultValue(t) }, typeName(t) + '常量', {
              group: t.endsWith('[]') ? '数组' + group : group,
            })
        }
        continue
      }
      case 'empty':
        config.type = type.endsWith('[]') ? type : 'text'
        break
      case 'between':
      case 'math':
        config.type = type === 'int' ? 'int' : 'decimal'
        break
      case 'random':
        config.type = type === 'decimal' ? 'decimal' : 'int'
        break
      case 'convert':
        if (hasSession(type)) continue
        config.of = pin?.direction === 'out' ? type : 'int'
        config.type = pin?.direction === 'in' ? type : 'text'
        break
      case 'text.format':
        if (pin?.direction === 'out' && pin.type) {
          config.args = [{ id: 'param', name: pin.name, type, rule: { optional: true } }]
          config.template = [{ input: 'param' }]
        }
        break
      case 'array.count':
        if (type === 'int') config.itemType = 'task'
        break
      case 'array.filter':
      case 'array.find':
        if (itemType === 'task') config.path = ['status']
        break
      case 'array.sort':
      case 'array.project': {
        const project = kind === 'array.project'
        if (project && !properties(itemType).length) config.itemType = 'task'
        const fields = properties(config.itemType).filter((f) => project || sortable(f.type))
        const field =
          fields.find((f) => pin?.direction === 'in' && f.type === itemType) ||
          fields.find((f) => f.type === 'text') ||
          fields[0]
        if (field) config.path = field.path
        else if (!project && !sortable(config.itemType)) continue
        break
      }
      case 'field':
        for (const t of shapes)
          for (const f of properties(t))
            add({ of: t, path: f.path }, typeName(t) + '.' + f.name)
        continue
      case 'struct.make':
        for (const t of shapes)
          if (t !== 'task' && t !== 'document') add({ type: t }, '构造' + typeName(t))
        continue
    }
    add(config)
  }
  return list
}

function library(list, open) {
  const groups = new Map()
  for (const [i, o] of list.entries()) {
    if (!groups.has(o.group)) groups.set(o.group, { style: o.style, buttons: [] })
    groups.get(o.group).buttons.push(`<button type="button" draggable="true" class="palette-item" data-index="${i}" title="${esc(o.name)}">
 <span class="palette-symbol bp-${o.style}">${nodeIcon(o.kind)}</span><span>${esc(o.name)}${o.join ? `<small>${esc(o.join.name)}${o.join.type ? ' ' + esc(typeName(o.join.type)) : ''}</small>` : ''}</span></button>`)
  }
  return (
    [...groups]
      .map(
        ([
          name,
          { style, buttons },
        ]) => `<details class="palette-group" data-kind="${['event', 'action'].includes(style) ? 'flow' : 'data'}" ${!open || open.includes(name) ? 'open' : ''}>
 <summary>${esc(name)}${icon('down', 13)}</summary><div class="palette-options">${buttons.join('')}</div></details>`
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
    : S.nodes.filter((n) => n.menu.open).map((n) => n.menu.group)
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
    `<div class="row spread"><b>${tail ? '接到 ' + esc(tail.pin.name) : '添加节点'}</b>${iconButton('close-picker', '关闭节点菜单', 'close')}</div>` +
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
  popup.querySelector('.pick-list').innerHTML = library(items)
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
 <div class="row spread"><b>${esc(v.name)}</b><small>${scope} ${esc(typeName(v.type, s.catalog))}</small></div>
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
