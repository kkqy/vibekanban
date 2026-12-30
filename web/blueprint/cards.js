import { state as S, esc, byID, statusNames, targetNames } from '../ui.js'
import { icon } from '../icons.js'
import { changeEventDefinition, nodeDefinition } from './options.js'
import { summary, typeName, wiredOnly } from '../fields.js'
import { keyOf, portAt, source, pair, properties } from './document.js'

// 连线和引脚使用同一组类型色。数组用方形端口，执行线用箭头。
export function pinColor(pin) {
  if (pin.kind === 'exec') {
    if (pin.direction === 'out') {
      if (pin.id === 'fail') return 'var(--bp-fail, var(--bp-exec))'
      if (['cancel', 'no', 'notPassed', 'reject', 'conflict'].includes(pin.id)) return 'var(--bp-cancel, var(--bp-exec))'
      if (['成功', '通过', '真', '确认'].includes(pin.name)) return 'var(--bp-pass, var(--bp-exec))'
    }
    return 'var(--bp-exec)'
  }
  const t = pin.type || ''
  if (t.endsWith('[]')) return 'var(--bp-array, #65baff)'
  if (t === 'task') return 'var(--bp-data)'
  if (t === 'document') return 'var(--bp-document, #9cd7ff)'
  if (t === 'artifact') return 'var(--bp-artifact, #f4cb7e)'
  if (t === 'agent') return 'var(--bp-agent, #c4a3ff)'
  if (t === 'session') return 'var(--bp-session, #ff996f)'
  if (t === 'bool') return 'var(--bp-bool, #ff849e)'
  if (t === 'text') return 'var(--bp-text, #f9a5e4)'
  if (t.startsWith('enum:')) return 'var(--bp-enum, #ffc775)'
  if (t.startsWith('struct:')) return 'var(--bp-struct, #8ee3ff)'
  return 'var(--bp-number, #6deaa1)'
}

const controls = [
  'branch',
  'switch',
  'fork',
  'join',
  'foreach',
  'for',
  'while',
  'break',
  'continue',
  'once',
  'gate',
  'wait',
  'delay',
  'end',
]
const icons = {
  'document.create': 'plus',
  'document.edit': 'edit',
  'document.read': 'file',
  'document.append': 'edit',
  'document.move': 'folder',
  'document.delete': 'trash',
  'document.list': 'list',
  'document.search': 'search',
  'task.documents': 'book',
  'task.document.link': 'plus',
  'task.document.unlink': 'minus',
  'task.history': 'history',
  'task.results': 'review',
  'task.note': 'edit',
  'board.stats': 'board',
  'run.info': 'activity',
  'call.info': 'info',
  'call.progress': 'activity',
  'call.return': 'check',
  'call.error': 'error',
  'artifact.publish': 'upload',
  'project.command': 'terminal',
  'file.search.name': 'search',
  'file.search.content': 'search',
  'file.exists': 'check',
  'file.write': 'save',
  'file.append': 'edit',
  'ui.diff.text': 'branch',
  'ui.diff.patch': 'branch',
  'ui.buttons': 'keyboard',
  'ui.confirm': 'check',
  'debug.log': 'terminal',
  'debug.break': 'pause',
  'debug.error': 'error',
  switch: 'branch',
  while: 'refresh',
  for: 'refresh',
  break: 'stop',
  continue: 'right',
  delay: 'clock',
  wait: 'clock',
  once: 'bolt',
  gate: 'play',
  end: 'stop',
  'text.format': 'braces',
  'text.match': 'search',
  'text.contains': 'search',
  'array.find': 'search',
  'array.findIndex': 'search',
  'array.sort': 'filter',
  pick: 'list',
  select: 'branch',
  coalesce: 'layers',
  provided: 'check',
  empty: 'inbox',
  between: 'target',
  random: 'grid',
  'task.create': 'plus',
  'task.edit': 'edit',
  'task.status': 'board',
  'task.archive': 'inbox',
  'task.restore': 'history',
  'task.delete': 'trash',
  'task.get': 'file',
  'board.list': 'board',
  'file.read': 'file',
  'agent.call': 'robot',
  'session.continue': 'session',
  'session.agent': 'robot',
  'task.session.get': 'session',
  'task.session.set': 'save',
  'task.session.remove': 'close',
  'agent.profile': 'robot',
  'agent.default': 'robot',
  'mcp.call': 'plug',
  'ui.input': 'keyboard',
  'ui.show': 'eye',
  'ui.choose.single': 'list',
  'ui.choose.multiple': 'list',
  'variable.get': 'cube',
  'variable.getField': 'braces',
  'variable.set': 'edit',
  'variable.setField': 'edit',
  'struct.make': 'blocks',
  'array.filter': 'filter',
  'array.count': 'list',
  'array.at': 'target',
  branch: 'branch',
  fork: 'network',
  join: 'git',
  foreach: 'refresh',
  composite: 'layers',
  constant: 'flag',
  field: 'braces',
  convert: 'refresh',
}
const symbols = {
  equals: '=', and: '∧', or: '∨', not: '¬',
  'compare.ne': '≠', 'compare.lt': '<', 'compare.le': '≤', 'compare.gt': '>', 'compare.ge': '≥',
  'math.add': '+', 'math.sub': '−', 'math.mul': '×', 'math.div': '÷', 'math.mod': '%', 'math.pow': 'xⁿ',
  'math.abs': '|x|', 'math.floor': '⌊x⌋', 'math.ceil': '⌈x⌉',
}
export function nodeIcon(kind, glyph = nodeDefinition(kind)?.icon) {
  if (glyph) return icon(glyph, 17)
  if (symbols[kind]) return `<b>${esc(symbols[kind])}</b>`
  const group = kind.split('.')[0]
  return icon(icons[kind] || { event: 'bolt', operation: 'play', array: 'list', time: 'clock', text: 'file', math: 'grid' }[group] || 'folder', 17)
}

export function stepLabel(kind, step) {
  if (step.error?.code === 'agent_blocked') return '受阻'
  if (step.phase !== 'waiting') return statusNames[step.phase]
  if (step.wakeAt) return kind === 'delay' ? '延时中' : '等待条件'
  if (kind === 'debug.break') return '断点暂停'
  return step.requestId ? '待回答' : '待汇合'
}
function nodeState(s, n, singleExit) {
  if (!s.detail && (nodeDefinition(n.kind)?.problem || n.members?.some(id => nodeDefinition(s.layout[id].kind)?.problem)))
    return ['error', '模块不可用']
  const steps = n.steps || []
  const active = steps.filter((st) => !st.finishedAt)
  if (active.length) {
    const st = active.at(-1)
    const waiting = st.phase === 'waiting'
    const label = waiting
      ? stepLabel(n.members ? s.layout[st.nodeId].kind : n.kind, st)
      : st.phase === 'ready' || (st.phase === 'evaluating' && n.kind === 'session.continue')
        ? '排队中'
        : '工作中'
    return [waiting ? 'waiting' : 'live', label + (active.length > 1 ? ' × ' + active.length : '')]
  }
  const failure = steps.findLast((st) => st.error)
  if (failure) return ['error', stepLabel(n.kind, failure)]
  if (s.issues.some((d) => n.id === d.nodeId || n.members?.includes(d.nodeId))) return ['error', '需修改']
  if (steps.length) {
    const phase = steps.at(-1).phase
    if (singleExit && phase === 'succeeded') return ['done']
    return ['done', statusNames[phase]]
  }
  return []
}

function caption(s, n) {
  const conf = n.config || {}
  function fieldName() {
    const field = properties(conf.of || conf.itemType, false, s.catalog).find(
      (p) => JSON.stringify(p.path) === JSON.stringify(conf.path)
    )
    return field?.name || '整个值'
  }
  const definition = nodeDefinition(n.kind)
  if (definition?.moduleId) return (!s.detail && definition.problem) || (n.label ? definition.name : definition.menu.group)
  const original = n.label && ['action', 'function'].includes(n.category) && definition?.name
  if (original && !n.kind.startsWith('array.')) return original
  const event = changeEventDefinition(n.kind)
  if (event) {
    const parts = []
    if (n.label && n.label !== event.name) parts.push(event.name)
    if (conf.source) parts.push(summary('enum:source', conf.source, s.catalog))
    for (const { key, label, prefix } of event.filters) {
      if (conf[key]) parts.push((prefix || label + ' ') + summary('enum:status', conf[key], s.catalog))
    }
    return parts.join(' ') || (event.filters.length ? '来源和状态不限' : '来源不限')
  }
  if (n.kind.startsWith('event.operation.')) return targetNames[n.kind.split('.')[2]] + '操作'
  if (n.kind.startsWith('math.'))
    return nodeDefinition(n.kind).configSchema.type ? typeName(conf.type, s.catalog) + '运算' : '小数转整数'
  if (n.kind.startsWith('compare.') || n.kind === 'equals') return typeName(conf.type, s.catalog) + '比较'
  switch (n.kind) {
    case 'constant':
      return (n.label ? '常量 ' : '') + summary(conf.type, conf.value, s.catalog)
    case 'project.info':
      return s.readonly ? '项目属性' : S.project?.name || '当前项目'
    case 'call.info':
      return '当前操作调用'
    case 'call.progress':
      return '进度范围 0 到 100'
    case 'call.return':
      return '返回操作结果'
    case 'call.error':
      return '结束调用并说明原因'
    case 'artifact.publish':
      return '保存项目文件副本'
    case 'variable.get':
    case 'variable.getField': {
      const v = byID(s.g.variables, conf.variableId)
      if (!v) return '变量'
      const type = portAt(n, 'out:value')?.type
      if (v.scope === 'branch') return '当前分支 ' + typeName(type, s.catalog)
      if (v.scope === 'run') return '本次执行 ' + typeName(type, s.catalog)
      const live = s.live.find((l) => l.variableId === conf.variableId)
      const value = (conf.path || []).reduce((value, key) => value?.[key], live ? live.value : v.initial)
      return (live ? '当前值' : '初始值') + ' ' + summary(type, value, s.catalog)
    }
    case 'field':
      return typeName(conf.of, s.catalog) + ' ' + fieldName()
    case 'array.find':
    case 'array.findIndex':
    case 'array.filter': {
      const op = nodeDefinition(n.kind).configSchema.op.find((o) => o.value === conf.op)
      return [fieldName(), op?.label, '比较值'].join('')
    }
    case 'array.project':
      return '提取' + fieldName()
    case 'array.sort':
      return '按' + fieldName() + (conf.descending ? '降序' : '升序')
    case 'array.unique':
      return '按' + fieldName() + '去重'
    case 'array.intersect':
      return '按' + fieldName() + '求交集'
    case 'array.diff':
      return '按' + fieldName() + '求差集'
    case 'array.remove':
    case 'array.contains':
      return '按' + fieldName() + '匹配'
    case 'and':
    case 'or':
    case 'not':
      return '逻辑运算'
    case 'task.status':
    case 'task.create': {
      const pin = portAt(n, 'in:status')
      return !source(s.g, [n.id, 'status']) && pin?.rule?.default != null
        ? '状态 ' + summary(pin.type, pin.rule.default, s.catalog)
        : '任务操作'
    }
    case 'agent.profile':
      return byID(S.profiles, conf.profileId)?.name || '代理配置'
    case 'agent.default':
      return '跟随项目'
    case 'mcp.call':
      return conf.tool || '工具调用'
    case 'project.command':
      return byID(S.project?.commands || [], conf.commandId)?.name || '请选择命令'
    case 'pick':
    case 'switch':
      return '匹配 ' + typeName(conf.keyType, s.catalog)
    case 'gate':
      return conf.open ? '初始打开' : '初始关闭'
    case 'ui.show':
      return conf.format === 'plain' ? '纯文本' : 'Markdown'
    case 'agent.call': {
      const agent = portAt(n, 'in:agent')?.rule?.default
      return !agent || source(s.g, [n.id, 'agent']) ? '新对话' : '新对话 ' + summary('agent', agent)
    }
    case 'session.continue':
      return '沿用原会话的上下文'
    case 'session.agent':
      return '读取首轮代理配置'
    case 'task.session.get':
    case 'task.session.set':
    case 'task.session.remove':
      return portAt(n, 'in:name')?.rule?.default || '任务会话'
    case 'fork':
    case 'join':
    case 'foreach':
      return '流程控制'
    case 'composite':
      return n.members.length + ' 个节点'
    case 'variable.set':
    case 'variable.setField':
      return '变量赋值'
    default:
      if (controls.includes(n.kind)) return '流程控制'
      return (
        {
          array: original || '数组',
          text: '文本',
          time: '时间',
          file: '项目文件',
          debug: '调试',
          ui: '用户交互',
        }[n.kind.split('.')[0]] || (n.category === 'function' ? '函数' : '动作')
      )
  }
}

// 连线没有传来值时，部分输入会沿用节点自身的配置或文档快照。
export function inputFallback(n, pin, layout) {
  if (pin.targets && layout) {
    const labels = pin.targets.map(([node, id]) => inputFallback(layout[node], { id }))
    if (labels.every((label) => label === labels[0])) return labels[0]
    return pin.required ? undefined : '沿用各自规则'
  }
  if (n.kind === 'agent.call' && ['model', 'mcpIds', 'skillIds'].includes(pin.id)) return '继承代理'
  if (n.kind === 'document.edit' && pin.id === 'baseVersion') return '用文档版本'
  if (['agent.call', 'session.continue'].includes(n.kind) && pin.id === 'prompt') return '用提示词模板'
}

export function defaultText(s, n, pin) {
  const value = pin.rule.default
  if (n.kind.startsWith('document.') && pin.id === 'folderId')
    return value === '' ? '根目录' : byID(S.documentFolders, value)?.name || '目录已删除'
  if (n.kind === 'document.move' && pin.id === 'beforeId' && value)
    return byID(S.documents, value)?.title || '文档不可用'
  return summary(pin.type, value, s.catalog)
}

function chip(s, n, pin) {
  const needsWire = wiredOnly(pin.type, s.catalog)
  const hasDefault = pin.rule?.default !== undefined
  const fallback = inputFallback(n, pin, s.layout)
  const showPlus = !needsWire && !hasDefault && !fallback
  const missing = !hasDefault && pin.required
  const need = missing ? '运行时需要值' : '可选'
  let value, hint
  if (needsWire) {
    value = s.readonly ? '未连接' : '连接'
    hint = need + '，由连线提供'
  } else if (showPlus) {
    hint = need + (s.readonly ? '，未设置默认值' : '，点击设置默认值')
  } else {
    value = hasDefault ? defaultText(s, n, pin) : fallback
    hint = (hasDefault ? '默认值 ' : '未收到值时') + value
  }
  const title = esc(pin.name + ' ' + typeName(pin.type, s.catalog) + '，' + hint)
  const action = s.readonly
    ? 'disabled'
    : `data-do="${needsWire ? 'link' : 'rule'}"${showPlus ? ' data-mode="default"' : ''} data-id="${esc(n.id)}" data-pin="${esc(keyOf(pin))}"`
  return `<button type="button" class="bp-chip${showPlus ? ' unset' : ''}${missing ? ' required' : ''}" title="${title}" aria-label="${title}" ${action}>${showPlus ? icon('plus', 15) : esc(value)}</button>`
}

function socket(s, pin, x, y, connected) {
  const exec = pin.kind === 'exec'
  const array = pin.type?.endsWith('[]')
  const color = pinColor(pin)
  const mark = exec
    ? { d: 'M-6 -6H0L6 0L0 6H-6Z' }
    : array
      ? { x: -5, y: -5, width: 10, height: 10, rx: 2 }
      : { r: 5 }
  return {
    id: keyOf(pin),
    group: 'fixed',
    args: { x, y },
    markup: [
      { tagName: 'circle', selector: 'rim' },
      { tagName: exec ? 'path' : array ? 'rect' : 'circle', selector: 'mark' },
      { tagName: 'circle', selector: 'hit' },
      { tagName: 'title', selector: 'tip' },
    ],
    attrs: {
      tip: { text: pin.name + ' ' + (exec ? '执行线' : typeName(pin.type, s.catalog)) },
      rim: { r: exec ? 0 : 7.7, fill: 'var(--bp-bg)', pointerEvents: 'none' },
      mark: {
        ...mark,
        class: 'bp-socket',
        fill: connected ? color : 'var(--bp-empty, #202b44)',
        stroke: color,
        strokeWidth: 2,
        strokeLinejoin: 'round',
        pointerEvents: 'none',
      },
      hit: { magnet: !s.readonly, r: 13, fill: 'transparent', cursor: s.readonly ? 'default' : 'crosshair' },
    },
  }
}

// 执行引脚在标题两侧各自居中，分支文字和拖线落点共用相同的行距。
const branchStep = 28
export function cardLayout(n, { expanded = false, connected = () => false } = {}) {
  const compact =
    n.category !== 'composite' &&
    n.ports.length === 1 &&
    n.ports[0].kind === 'data' &&
    n.ports[0].direction === 'out'
  const start = n.category === 'event' && n.ports.length === 1
  const width = start
    ? 192
    : compact
      ? 228
      : n.category === 'event'
        ? 252
        : n.category === 'function'
          ? 304
          : 342
  const exec = { in: [], out: [] }
  const data = { in: [], out: [] }
  let canToggle = false
  for (const pin of n.ports) {
    if (pin.advanced && pin.rule?.default === undefined && !connected(pin)) {
      canToggle = true
      if (!expanded) continue
    }
    const group = pin.kind === 'exec' ? exec : data
    group[pin.direction].push(pin)
  }
  const headHeight = Math.max(54, Math.max(exec.in.length, exec.out.length) * branchStep + 8)
  const pins = []
  for (const dir of ['in', 'out']) {
    const x = dir === 'out' ? width : 0
    const top = (headHeight - (exec[dir].length - 1) * branchStep) / 2
    exec[dir].forEach((pin, i) => pins.push({ pin, x, y: top + i * branchStep }))
    data[dir].forEach((pin, i) => pins.push({ pin, x, y: compact ? 39 : headHeight + 26 + i * 32 }))
  }
  const rows = Math.max(data.in.length, data.out.length)
  const height = compact ? 78 : headHeight + (rows ? 20 + rows * 32 : 0) + (canToggle ? 28 : 0)
  return { compact, start, width, height, headHeight, exec, pins, canToggle }
}

function branchLabels(ports) {
  if (ports.length < 2) return ''
  return `<span class="bp-branches">${ports.map((p) => `<span style="--wire:${pinColor(p)}" title="${esc(p.name)}">${esc(p.name)}</span>`).join('')}</span>`
}

export function nodeShape(s, n) {
  const expanded = s.expandedPins?.has(n.id) || false
  function origin(pin) {
    const link = s.view.links.get(n.id)?.get(keyOf(pin))
    if (link) return link.from
    if (s.inside && pin.direction === 'in' && pin.kind === 'data') {
      const src = source(s.g, pair(n.id, pin)[0])
      if (src) return [src[0], 'out:' + src[1]]
    }
  }
  const { compact, start, width, height, headHeight, exec, pins, canToggle } =
    cardLayout(n, { expanded, connected: origin })
  const rows = { in: [], out: [] }
  const items = []
  const [state, label] = nodeState(s, n, exec.out.length === 1)
  const status = label ? `<span class="bp-status">${esc(label)}</span>` : ''
  const title = `<b title="${esc(n.name)}">${esc(n.name || n.kind)}</b>`
  const sub = esc(caption(s, n))
  let kind = n.category
  let html
  if (start) {
    kind = 'start'
    html = icon('play', 18) + title + status
  } else if (compact) {
    kind = 'source'
    const output = n.ports[0]
    const type = esc(typeName(output.type, s.catalog))
    const glyph = nodeDefinition(n.kind)?.moduleId ? nodeIcon(n.kind) : ''
    html = `<div class="row">${glyph}${title}<span style="color:${pinColor(output)}">${type}</span></div>
     <div class="row"><small title="${sub}">${sub}</small>${status}</div>`
  } else {
    if (controls.includes(n.kind)) kind = 'control'
    if (n.kind === 'variable.set' || n.kind === 'variable.setField') kind = 'assignment'
    if (n.kind.startsWith('ui.') || n.kind.startsWith('debug.')) kind = 'interaction'
    const outputs = branchLabels(exec.out)
    const grip = s.readonly || outputs ? '' : '<i class="bp-grip"></i>'
    html = `<div class="bp-heading" style="height:${headHeight}px;--branch-step:${branchStep}px">
     ${branchLabels(exec.in)}<span class="bp-symbol">${nodeIcon(n.kind)}</span>
     <div>${title}<small title="${sub}">${sub}</small></div>
     ${status || grip}${outputs}</div>`
  }
  for (const { pin, x, y } of pins) {
    const dir = pin.direction
    const right = dir === 'out'
    const from = origin(pin)
    items.push(socket(s, pin, x, y, !!from))
    if (pin.kind === 'exec' || compact) continue
    const type = typeName(pin.type, s.catalog)
    const stacked =
      type &&
      type !== pin.name &&
      n.category !== 'event' &&
      (pin.name.length + type.length > 6 || type.length > 4)
    const hint = type && pin.name !== type ? `<span class="bp-pin-type">${esc(type)}</span>` : ''
    const label = `<span>${esc(pin.name)}</span>${hint}`
    const className = 'bp-pin-label' + (stacked ? ' stacked' : '')
    let content
    if (!right && from) {
      const [id, key] = from
      const node = s.view.nodes.get(id) || s.layout[id]
      const output = portAt(node, key)
      let origin = node?.name || '组合外'
      if (output && output.id !== 'value') origin += '的' + output.name
      const title = esc(`${pin.name} ${type}，来自 ${origin}`)
      content = `<button type="button" class="${className}" title="${title}" aria-label="${title}" data-do="locate" data-id="${esc(id)}">${label}</button>`
    } else {
      content = `<span class="${className}">${label}</span>`
      if (!right) content += chip(s, n, pin)
    }
    rows[dir].push(
      `<div class="bp-pin-row" style="--wire:${pinColor(pin)}" title="${esc([pin.name, type].filter(Boolean).join(' '))}">${content}</div>`
    )
  }
  if (rows.in.length || rows.out.length)
    html += `<div class="bp-ports"><div>${rows.in.join('')}</div><div>${rows.out.join('')}</div></div>`
  if (canToggle)
    html += `<button type="button" class="bp-more" data-do="toggle-pins" data-id="${esc(n.id)}" aria-expanded="${expanded}">${icon(expanded ? 'up' : 'down', 15)}${expanded ? '收起' : '更多参数'}</button>`
  return {
    id: n.id,
    x: n.at[0],
    y: n.at[1],
    width,
    height,
    shape: 'rect',
    zIndex: 3,
    markup: [
      { tagName: 'rect', selector: 'body' },
      {
        tagName: 'foreignObject',
        selector: 'card',
        children: [{ tagName: 'div', ns: 'http://www.w3.org/1999/xhtml', selector: 'content' }],
      },
    ],
    attrs: {
      body: { width, height, rx: 14, fill: 'transparent', stroke: 'none' },
      card: { width, height, overflow: 'visible' },
      content: { class: 'bp-card bp-' + kind, 'data-state': state || '', html },
    },
    ports: { groups: { fixed: { position: 'absolute' } }, items },
  }
}
