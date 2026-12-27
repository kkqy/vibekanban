import { state as S, esc, byID, statusNames } from '../ui.js'
import { icon } from '../icons.js'
import { summary, typeName } from '../fields.js'
import { keyOf, portAt, source, pair, properties } from './document.js'

// 连线和引脚使用同一组类型色。数组用方形端口，执行线用箭头。
export function pinColor(pin) {
  if (pin.kind === 'exec') return '#e6edf9'
  const t = pin.type || ''
  if (t.endsWith('[]')) return '#65baff'
  if (t === 'task') return '#59e3e0'
  if (t === 'agent') return '#c4a3ff'
  if (t === 'bool') return '#ff849e'
  if (t === 'text') return '#f9a5e4'
  if (t.startsWith('enum:')) return '#ffc775'
  if (t.startsWith('struct:')) return '#8ee3ff'
  return '#6deaa1'
}

const icons = {
  'event.task': 'bolt',
  'event.operation': 'bolt',
  'operation.emit': 'play',
  'task.create': 'plus',
  'task.edit': 'edit',
  'task.archive': 'inbox',
  'task.restore': 'history',
  'task.delete': 'trash',
  'task.get': 'file',
  'board.list': 'board',
  'file.read': 'file',
  'agent.call': 'robot',
  'agent.profile': 'robot',
  'agent.default': 'robot',
  'mcp.call': 'plug',
  'ui.input': 'keyboard',
  'ui.show': 'eye',
  'ui.choose': 'list',
  'variable.get': 'cube',
  'variable.set': 'edit',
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
const symbols = { equals: '=', and: '∧', or: '∨', not: '¬', math: '±' }
export function nodeIcon(kind) {
  if (symbols[kind]) return `<b>${symbols[kind]}</b>`
  return icon(icons[kind] || 'folder', 17)
}

function nodeState(s, n, singleExit) {
  const ids = n.members || [n.id]
  const steps = s.steps.filter((st) => ids.includes(st.nodeId) || ids.includes(st.error?.nodeId))
  const active = steps.filter((st) => !st.finishedAt)
  if (active.length) {
    const st = active.at(-1)
    const waiting = st.phase === 'waiting'
    const label = waiting ? (st.requestId ? '待回答' : '待汇合') : st.phase === 'ready' ? '排队中' : '工作中'
    return [waiting ? 'waiting' : 'live', label + (active.length > 1 ? ' × ' + active.length : '')]
  }
  if (steps.some((st) => st.error)) return ['error', steps.at(-1).phase === 'interrupted' ? '已中断' : '失败']
  if (s.issues.some((d) => ids.includes(d.nodeId))) return ['error', '需修改']
  if (steps.length) {
    const phase = steps.at(-1).phase
    if (singleExit && phase === 'succeeded') return ['done']
    return ['done', statusNames[phase]]
  }
  return []
}

function caption(s, n) {
  const conf = n.config || {}
  switch (n.kind) {
    case 'event.task':
      return '任务事件'
    case 'event.operation':
      return byID(s.catalog.operations, conf.operationId)?.target === 'task' ? '任务操作' : '项目操作'
    case 'constant':
      return (n.label ? '常量 · ' : '') + summary(conf.type, conf.value, s.catalog)
    case 'project.name':
      return s.readonly ? '项目属性' : S.project.name
    case 'project.description':
      return s.readonly ? '项目属性' : S.project.description || '未填写项目说明'
    case 'project.path':
      return '项目属性'
    case 'variable.get': {
      const v = byID(s.g.variables, conf.variableId)
      const live = s.live.find((l) => l.variableId === conf.variableId)
      return v
        ? (live ? '当前值' : '初始值') + ' · ' + summary(v.type, live ? live.value : v.initial, s.catalog)
        : '变量'
    }
    case 'field': {
      const field = properties(conf.of, false, s.catalog).find(
        (p) => JSON.stringify(p.path) === JSON.stringify(conf.path)
      )
      return [typeName(conf.of, s.catalog), field?.name].filter(Boolean).join(' · ')
    }
    case 'equals':
      return typeName(conf.type, s.catalog) + '比较'
    case 'and':
    case 'or':
    case 'not':
      return '逻辑运算'
    case 'task.edit':
    case 'task.create': {
      const pin = portAt(n, 'in:status')
      return !source(s.g, [n.id, 'status']) && pin?.rule?.default != null
        ? '状态 · ' + summary(pin.type, pin.rule.default, s.catalog)
        : '任务操作'
    }
    case 'agent.profile':
      return byID(S.profiles, conf.profileId)?.name || '代理配置'
    case 'agent.default':
      return '跟随项目'
    case 'mcp.call':
      return conf.tool || '工具调用'
    case 'math':
      return { add: '加法', sub: '减法', mul: '乘法', div: '除法' }[conf.op]
    case 'agent.call': {
      const src = source(s.g, [n.id, 'agent'])
      return src ? s.layout[src[0]]?.name : summary('agent', portAt(n, 'in:agent')?.rule?.default)
    }
    case 'branch':
    case 'fork':
    case 'join':
    case 'foreach':
      return '流程控制'
    case 'ui.show':
    case 'ui.input':
    case 'ui.choose':
      return '用户交互'
    case 'composite':
      return n.members.length + ' 个节点'
    case 'variable.set':
      return '变量赋值'
    default:
      return n.category === 'function' ? '函数' : '动作'
  }
}

function chip(s, n, pin, from) {
  const [id, key] = from || []
  let value, preview
  if (from) {
    const node = s.view.nodes.get(id) || s.layout[id]
    const output = portAt(node, key)
    value = node?.name || '组合外'
    if (output && output.id !== 'value') {
      // 同一节点的多个输出可能同时接入。优先截短来源名，保留输出名。
      preview = `<span>${esc(value)}</span><span>·${esc(output.name)}</span>`
      value += ' · ' + output.name
    }
  } else if (pin.rule?.optional) {
    value = n.kind === 'agent.call' && ['mcpIds', 'skillIds'].includes(pin.id) ? '继承代理' : '可省略'
  } else value = summary(pin.type, pin.rule?.default, s.catalog)
  const title = pin.name + ' · ' + typeName(pin.type, s.catalog) + (from ? ' · 来自 ' : ' · ') + value
  const action = from
    ? `data-do="locate" data-id="${esc(id)}"`
    : `data-do="rule" data-id="${esc(n.id)}" data-pin="${esc(keyOf(pin))}"`
  return `<button type="button" class="bp-chip${from ? ' linked' : ''}" title="${esc(title)}" aria-label="${esc(title)}" ${s.readonly && !from ? 'disabled' : action}>${preview || esc(value)}</button>`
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
      tip: { text: pin.name + ' · ' + (exec ? '执行线' : typeName(pin.type, s.catalog)) },
      rim: { r: exec ? 0 : 7.7, fill: '#141c31', pointerEvents: 'none' },
      mark: {
        ...mark,
        class: 'bp-socket',
        fill: connected ? color : '#202b44',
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
  return `<span class="bp-branches">${ports.map((p) => `<span title="${esc(p.name)}">${esc(p.name)}</span>`).join('')}</span>`
}

export function nodeShape(s, n) {
  const { compact, start, width, height, headHeight, exec, pins } = cardLayout(n)
  const rows = { in: [], out: [] }
  const items = []
  const [state, label] = nodeState(s, n, exec.out.length === 1)
  const status = label ? `<span class="bp-status">${esc(label)}</span>` : ''
  const title = `<b title="${esc(n.name)}">${esc(n.name || n.kind)}</b>`
  const original = n.label && n.category === 'action' && S.nodes.find((item) => item.kind === n.kind)?.name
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
    if (['branch', 'fork', 'join', 'foreach'].includes(n.kind)) kind = 'control'
    if (n.kind === 'variable.set') kind = 'assignment'
    if (n.kind.startsWith('ui.')) kind = 'interaction'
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
    const name = `<span class="bp-pin-label${stacked ? ' stacked' : ''}"><span>${esc(pin.name)}</span>${hint}</span>`
    const content = name + (right ? '' : chip(s, n, pin, from))
    rows[dir].push(
      `<div class="bp-pin-row" style="--wire:${pinColor(pin)}" title="${esc([pin.name, type].filter(Boolean).join(' · '))}">${content}</div>`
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
