import {
  state as S,
  $,
  esc,
  uid,
  projectPath,
  post,
  targetNames,
  byID,
  toast,
  button,
  iconButton,
  blankGraph,
} from '../ui.js'
import { icon } from '../icons.js'
import { compact, findNodes } from '../node-search.js'
import { typeName, summary, definition, wiredOnly } from '../fields.js'
import { properties, compatible, connect, operationTarget } from './document.js'
import { cardLayout, nodeIcon } from './cards.js'
import { nodeDefinition, shapeTypes, sortable } from './options.js'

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
export function palette(s, bound, selectedVariable) {
  const list = []
  const pin = bound?.pin
  const type = pin?.type || 'text'
  const itemType = type.endsWith('[]') ? type.slice(0, -2) : pin?.type
  const definitions = [...S.builtins, ...S.catalog.types]
  const shapes = shapeTypes(definitions)
  for (const node of [...S.nodes].sort((a, b) => a.menu.order - b.menu.order)) {
    const { kind, name, menu, configSchema } = node
    if (selectedVariable && kind !== 'variable.get') continue
    const { group, style } = menu
    const add = (config, caption = name, extra) =>
      list.push({ group, style, kind, config, name: caption, ...extra })
    if (node.problem) {
      if (!bound) add({}, name, { problem: node.problem })
      continue
    }
    if (node.moduleId && !node.editor) {
      add(Object.fromEntries((node.configFields || []).map(f => [f.key, f.default ?? ''])))
      continue
    }
    const target = operationTarget(kind)
    if (target) {
      for (const o of S.catalog.operations) {
        if (o.target !== target) continue
        add({ operationId: o.id }, kind.startsWith('event.') ? o.name : '触发' + targetNames[target] + '操作 ' + o.name)
      }
      continue
    }
    const config = { ...menu.preset }
    if (config.itemType && itemType) config.itemType = itemType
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
      case 'call.return':
        for (const op of S.catalog.operations)
          add({ operationId: op.id }, '返回' + targetNames[op.target] + '操作「' + op.name + '」的结果')
        continue
      case 'ui.input':
        if (wiredOnly(type)) continue
        config.fields = [{ id: 'reply', name: '回答', type, rule: { default: defaultValue(type) } }]
        break
      case 'agent.profile':
        config.profileId = S.project.defaultProfileId || S.profiles[0]?.id
        break
      case 'project.command':
        config.commandId = S.project.commands?.[0]?.id || ''
        break
      case 'variable.get':
        for (const v of s.g.variables) {
          if (selectedVariable && v.id !== selectedVariable) continue
          const variableId = v.id
          const variable = { id: 'var:' + variableId, name: v.name }
          const folders = [variable]
          add({ variableId }, '读取' + v.name, { variableId, folders })
          add({ variableId }, '设置' + v.name, { kind: 'variable.set', variableId, folders })
          for (const write of [false, true]) {
            const kind = write ? 'variable.setField' : 'variable.getField'
            const action = write ? '设置' : '读取'
            const fields = { id: kind + ':' + variableId, name: action + '属性' }
            for (const f of properties(v.type, write))
              add({ variableId, path: f.path }, action + v.name + '.' + f.name, {
                kind, variableId, folders: [variable, fields], label: f.name,
              })
          }
        }
        continue
      case 'variable.set':
      case 'variable.getField':
      case 'variable.setField':
        continue
      case 'constant': {
        const common = ['text', 'int', 'bool', 'decimal']
        const types = [
          ...common,
          ...shapes,
          ...definitions.filter((t) => t.kind === 'enum').map((t) => 'enum:' + t.id),
        ]
        for (const t of pin?.type ? [type] : [...types, ...types.map((t) => t + '[]')]) {
          if (wiredOnly(t)) continue
          const category = t.endsWith('[]') ? '数组' + group : group
          const more = !pin?.type && !common.includes(t.replace(/\[\]$/, ''))
          add({ type: t, value: defaultValue(t) }, typeName(t) + '常量', {
            group: category,
            folders: more ? [{ id: category + ':more', name: '更多类型' }] : [],
          })
        }
        continue
      }
      case 'empty':
        if (type.endsWith('[]')) config.type = type
        break
      case 'convert':
        if (wiredOnly(type)) continue
        if (pin?.type) config[pin.direction === 'out' ? 'of' : 'type'] = type
        break
      case 'text.format':
        if (pin?.direction === 'out' && pin.type) {
          config.args = [{ id: 'param', name: pin.name, type, rule: { optional: true } }]
          config.template = [{ input: 'param' }]
        }
        break
      case 'array.count':
        if (pin?.direction === 'in' && type === 'int') config.itemType = menu.preset.itemType
        break
      case 'array.findIndex':
      case 'array.filter':
      case 'array.find':
        if (kind === 'array.findIndex' && pin?.direction === 'in') config.itemType = menu.preset.itemType
        if (config.itemType !== menu.preset.itemType || (pin?.direction === 'out' && pin.type === config.itemType))
          config.path = []
        break
      case 'array.sort':
      case 'array.project': {
        const project = kind === 'array.project'
        if (project && !properties(config.itemType).length) config.itemType = menu.preset.itemType
        const fields = properties(config.itemType).filter((f) => project || sortable(f.type))
        // 从目标数组反向连线时，提取结果必须匹配目标元素类型。
        const target = project && pin?.direction === 'in' ? itemType : null
        const preset = config.itemType === menu.preset.itemType && fields.find((f) => f.path[0] === config.path?.[0])
        if (preset && (!target || preset.type === target)) break
        const field = fields.find((f) => f.type === target) || fields.find((f) => f.type === 'text') || fields[0]
        if (field) config.path = field.path
        else if (!project && sortable(config.itemType)) config.path = []
        else continue
        break
      }
      case 'field':
        for (const t of shapes) {
          if (pin?.direction === 'out' && pin.type !== t) continue
          const object = typeName(t)
          const folders = [{ id: 'field:' + t, name: object }]
          for (const f of properties(t)) {
            if (pin?.direction === 'in' && pin.type !== f.type) continue
            add({ of: t, path: f.path }, object + '.' + f.name, { folders, label: f.name })
          }
        }
        continue
      case 'struct.make':
        for (const t of shapes)
          if (!['task', 'document', 'artifact'].includes(t)) add({ type: t }, '构造' + typeName(t))
        continue
      default:
        if (config.type && pin?.type && (!configSchema.type || configSchema.type.some(o => o.value === type)))
          config.type = type
    }
    add(config, name, menu.expand && { expand: menu.expand })
  }
  return list
}

// 搜索始终覆盖具体的创建选项，无需展开菜单或另取手册正文。
export function paletteIndex(items) {
  return items.map(({ name, kind, group, join, label }, i) => {
    const node = nodeDefinition(kind)
    const aliases = [node.name, ...(node.menu.keywords || [])]
    if (label) aliases.push(name.replaceAll('.', ''))
    const keys = [name, kind, ...aliases].map(compact)
    const pins = join ? [join.name, join.id, typeName(join.type)].join(' ').toLowerCase() : ''
    return { i, keys, pins, pin: join && compact(join.name), search: [group, ...keys, pins].join(' ').toLowerCase() }
  })
}

export function paletteGroups(items, tab) {
  const groups = new Map()
  for (const [i, item] of items.entries()) {
    const kind = ['event', 'action'].includes(item.style) ? 'flow' : 'data'
    if (tab && tab !== kind) continue
    let children = groups
    let group
    const root = { id: item.group, name: item.group }
    for (const { id, name } of [root, ...(item.folders || [])]) {
      if (!children.has(id)) children.set(id, { id, name, style: item.style, children: new Map(), indices: [] })
      group = children.get(id)
      children = group.children
    }
    group.indices.push(i)
  }
  return groups
}

const search = `<label class="search">${icon('search', 15)}<input placeholder="搜索节点" type="search" aria-label="搜索节点" autocomplete="off"></label><div class="pick-list"></div>`

const defaultGroups = () => new Set(S.nodes.filter((n) => n.menu.open).map((n) => n.menu.group))

function bindPalette(box, items, open, add) {
  const input = box.querySelector('input[type=search]')
  const tabs = box.querySelector('.palette-tabs')
  const list = box.querySelector('.pick-list')
  let index

  function option(i) {
    const { name, label, join, style, kind, problem } = items[i]
    const caption = input.value.trim() ? name : label || name
    const pin = join ? `<small>${esc(join.name)} ${esc(typeName(join.type))}</small>` : ''
    return `<button type="button" ${problem ? 'disabled' : 'draggable="true"'} class="palette-item" data-index="${i}" title="${esc(problem || name)}">
      <span class="palette-symbol bp-${style}">${nodeIcon(kind)}</span><span>${esc(caption)}${pin}${problem ? '<small>模块不可用</small>' : ''}</span></button>`
  }

  function section({ id, name, children, indices }) {
    const el = document.createElement('details')
    el.className = 'palette-group'
    el.innerHTML = `<summary>${esc(name)}${icon('down', 13)}</summary>`
    // 只渲染展开的层级。折叠父分组或清空搜索后，保留子分组的开合状态。
    function fill() {
      if (indices.length) el.insertAdjacentHTML('beforeend', `<div class="palette-options">${indices.map(option).join('')}</div>`)
      for (const child of children.values()) el.append(section(child))
    }
    if (open.has(id)) {
      el.open = true
      fill()
    }
    el.ontoggle = () => {
      if (el.open) {
        open.add(id)
        if (el.childElementCount === 1) fill()
      } else {
        open.delete(id)
        el.replaceChildren(el.firstElementChild)
      }
    }
    return el
  }

  function update() {
    const query = input.value.trim()
    if (tabs) tabs.hidden = !!query
    list.scrollTop = 0
    if (query) {
      index ||= paletteIndex(items)
      const matches = findNodes(index, query)
      list.innerHTML = matches.length
        ? `<div class="palette-options">${matches.map(({ i }) => option(i)).join('')}</div>`
        : '<p class="hint">没有找到匹配的节点</p>'
      return
    }
    const tab = tabs?.querySelector('[aria-pressed=true]').dataset.kind
    list.replaceChildren()
    for (const group of paletteGroups(items, tab).values()) list.append(section(group))
    if (!list.childElementCount) list.innerHTML = '<p class="hint">没有可连接的节点</p>'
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
    if (e.isComposing) return
    if (e.key === 'Escape' && box.id === 'node-picker') closePicker()
    if (e.key === 'Enter') {
      e.preventDefault()
      list.querySelector('button:enabled')?.click()
    }
  }
  box.onclick = (e) => {
    const item = e.target.closest('[data-index]:enabled')
    if (item) add(items[item.dataset.index])
  }
  box.ondragstart = (e) => {
    const i = e.target.closest('[data-index]')?.dataset.index
    if (i != null) {
      e.dataTransfer.effectAllowed = 'copy'
      e.dataTransfer.setData('application/vk-node', JSON.stringify(items[i]))
    }
  }
  update()
}

export function renderPalette(s) {
  const box = $('#palette')
  const input = box.querySelector('input')?.value || ''
  const scroll = box.scrollTop
  const data = !!box.querySelector('.palette-tabs [data-kind=data][aria-pressed=true]')
  box.innerHTML =
    `<div class="palette-tabs" role="group" aria-label="节点分类">
    <button type="button" data-kind="flow" aria-pressed="${!data}">${icon('workflow', 16)}流程</button>
    <button type="button" data-kind="data" aria-pressed="${data}">${icon('braces', 16)}数据</button>
  </div>` + search
  box.querySelector('input').value = input
  s.paletteOpen ??= defaultGroups()
  bindPalette(box, palette(s), s.paletteOpen, (item) => addNode(s, item))
  box.scrollTop = scroll
}

export function closePicker() {
  $('#node-picker')?.remove()
}

// 拖线时用相同的创建预设预览引脚，包含默认展开的属性。
function newNode({ kind, config, expand }, id, at) {
  return { id, kind, at, config, ...(expand && { expand }) }
}

export function connectionOptions(item, node, source) {
  // 高级参数可直接接线，落点取选中引脚接通后的布局。
  return node.ports.filter((pin) => compatible(source, pin)).map((pin) => {
    const rows = cardLayout(node, { connected: (p) => p === pin }).pins
    const { x, y } = rows.find((row) => row.pin === pin)
    return { ...item, join: pin, offset: [x, y] }
  })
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
    search
  holder.append(popup)
  const [x, y] = pos || s.canvas.middle()
  const p = s.canvas.graph.localToClient(x, y)
  popup.style.left = Math.max(6, Math.min(p.x - rect.left, rect.width - popup.offsetWidth - 8)) + 'px'
  popup.style.top = Math.max(6, Math.min(p.y - rect.top, rect.height - 400)) + 'px'
  popup.querySelector('button').onclick = closePicker
  let items = palette(s, tail, variableId)
  const open = defaultGroups()
  if (variableId) open.add('var:' + variableId)
  if (tail) {
    popup.querySelector('.pick-list').innerHTML = '<small>正在加载…</small>'
    // 执行线的方向由节点种类决定，不必把纯数据节点和常量内容发给后端。
    if (tail.pin.kind === 'exec')
      items = items.filter((item) => nodeDefinition(item.kind).ports.some((pin) => compatible(tail.pin, pin)))
    const nodes = items.map((o, i) => newNode(o, String(i), [0, 0]))
    const graph = { ...blankGraph(), nodes, variables: s.g.variables }
    const layout = await post(projectPath('ports'), { graph })
    items = items.flatMap((item, i) => connectionOptions(item, layout[i], tail.pin))
    for (const item of items) open.add(item.group)
  }
  if (!popup.isConnected) return
  bindPalette(popup, items, open, (item) => {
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
  const node = structuredClone(newNode(item, id, at))
  try {
    await s.change(
      (g) => {
        if (tail) connect(g, tail, { id, pin: item.join })
        g.nodes.push(node)
        byID(g.composites, s.inside)?.members.push(id)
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
                : s.detail?.branchValues?.[s.visit?.branchId]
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
