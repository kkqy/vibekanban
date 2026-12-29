import { state as S, esc, byID, statusNames, targetNames } from '../ui.js'
import { icon } from '../icons.js'
import { changeEventDefinition, nodeDefinition } from './options.js'
import { summary, typeName, hasSession } from '../fields.js'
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
  'project.command': 'terminal',
  'file.search.name': 'search',
  'file.search.content': 'search',
  'file.exists': 'check',
  'file.write': 'save',
  'file.append': 'edit',
  'git.status': 'git',
  'git.log': 'history',
  'git.diff.working': 'branch',
  'git.diff.staged': 'branch',
  'git.diff.versions': 'branch',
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
export function nodeIcon(kind) {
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
    case 'project.name':
      return s.readonly ? '项目属性' : S.project.name
    case 'project.description':
      return s.readonly ? '项目属性' : S.project.description || '未填写项目说明'
    case 'project.path':
      return '项目属性'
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
    case 'array.find':
    case 'array.findIndex':
    case 'array.filter': {
      const field = properties(conf.of || conf.itemType, false, s.catalog).find(
        (p) => JSON.stringify(p.path) === JSON.stringify(conf.path)
      )
      if (n.kind === 'field') return [typeName(conf.of, s.catalog), field?.name].filter(Boolean).join(' ')
      const op = nodeDefinition(n.kind).configSchema.op.find((o) => o.value === conf.op)
      return [field?.name || '整个值', op?.label, '比较值'].join('')
    }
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
    case 'array.sort':
      return conf.descending ? '降序' : '升序'
    case 'agent.call': {
      const src = source(s.g, [n.id, 'agent'])
      const agent = src ? s.layout[src[0]]?.name : summary('agent', portAt(n, 'in:agent')?.rule?.default)
      return '新对话 ' + agent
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
          array: '数组',
          text: '文本',
          time: '时间',
          git: 'Git 查询',
          file: '项目文件',
          debug: '调试',
          ui: '用户交互',
        }[n.kind.split('.')[0]] || (n.category === 'function' ? '函数' : '动作')
      )
  }
}

function chip(s, n, pin) {
  const wiredOnly = hasSession(pin.type, s.catalog)
  const inherit = n.kind === 'agent.call' && ['model', 'mcpIds', 'skillIds'].includes(pin.id)
  const showPlus = !wiredOnly && pin.rule?.optional && !inherit
  let value
  if (wiredOnly) value = s.readonly ? '未连接' : '连接'
  else if (showPlus) value = s.readonly ? '可选，未设置默认值' : '可选，点击设置默认值'
  else if (pin.rule?.optional && inherit) value = '继承代理'
  else if (n.kind.startsWith('document.') && pin.id === 'folderId' && pin.rule?.default != null)
    value = pin.rule.default === '' ? '根目录' : byID(S.documentFolders, pin.rule.default)?.name || '目录已删除'
  else if (n.kind === 'document.move' && pin.id === 'beforeId' && pin.rule?.default)
    value = byID(S.documents, pin.rule.default)?.title || '文档不可用'
  else value = summary(pin.type, pin.rule?.default, s.catalog)
  const title = esc(pin.name + ' ' + typeName(pin.type, s.catalog) + '，' + value)
  const action = s.readonly
    ? 'disabled'
    : `data-do="${wiredOnly ? 'link' : 'rule'}"${showPlus ? ' data-mode="default"' : ''} data-id="${esc(n.id)}" data-pin="${esc(keyOf(pin))}"`
  return `<button type="button" class="bp-chip${showPlus ? ' optional' : ''}" title="${title}" aria-label="${title}" ${action}>${showPlus ? icon('plus', 15) : esc(value)}</button>`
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
export function cardLayout(n) {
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
  for (const pin of n.ports) {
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
  const height = compact ? 78 : headHeight + (rows ? 20 + rows * 32 : 0)
  return { compact, start, width, height, headHeight, exec, pins }
}

function branchLabels(ports) {
  if (ports.length < 2) return ''
  return `<span class="bp-branches">${ports.map((p) => `<span style="--wire:${pinColor(p)}" title="${esc(p.name)}">${esc(p.name)}</span>`).join('')}</span>`
}

export function nodeShape(s, n) {
  const { compact, start, width, height, headHeight, exec, pins } = cardLayout(n)
  const rows = { in: [], out: [] }
  const items = []
  const [state, label] = nodeState(s, n, exec.out.length === 1)
  const status = label ? `<span class="bp-status">${esc(label)}</span>` : ''
  const title = `<b title="${esc(n.name)}">${esc(n.name || n.kind)}</b>`
  const original = n.label && ['action', 'function'].includes(n.category) && nodeDefinition(n.kind)?.name
  const sub = esc(original || caption(s, n))
  let kind = n.category
  let html
  if (start) {
    kind = 'start'
    html = icon('play', 18) + title + status
  } else if (compact) {
    kind = 'source'
    const output = n.ports[0]
    const type = esc(typeName(output.type, s.catalog))
    html = `<div class="row">${title}<span style="color:${pinColor(output)}">${type}</span></div>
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
    const link = s.view.links.get(n.id)?.get(keyOf(pin))
    let from = link?.from
    if (s.inside && !right && pin.kind === 'data' && !from) {
      const src = source(s.g, pair(n.id, pin)[0])
      if (src) from = [src[0], 'out:' + src[1]]
    }
    items.push(socket(s, pin, x, y, !!(link || from)))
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
