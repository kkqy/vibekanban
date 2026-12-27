import { Graph, Selection, MiniMap } from '../vendor/graph.js'
import { state as S, $, byID, statusNames, toast } from '../ui.js'
import { typeName, summary } from '../fields.js'
import { connect, keyOf, portAt, source, visibleGraph, realIDs, properties } from './document.js'
import { addNode, closePicker, showPicker } from './palette.js'

const width = 244
const curve = { name: 'smooth', args: { direction: 'H' } }
const colors = {
  event: '#c96638',
  action: '#3679bf',
  function: '#07836c',
  constant: '#9463bd',
  variable: '#9463bd',
  composite: '#536284',
}
const categories = {
  event: '事件',
  action: '动作',
  function: '函数',
  constant: '常量',
  variable: '变量',
  composite: '组合',
}
export function pinColor(p) {
  if (p.kind === 'exec') return p.id === 'fail' ? '#e26e67' : 'var(--second)'
  const t = p.type || ''
  if (t.endsWith('[]')) return '#b47932'
  if (t === 'bool') return '#d45361'
  if (t === 'agent') return '#8f60cf'
  if (t === 'task') return '#2781c7'
  if (t.startsWith('enum:')) return '#5481a0'
  if (t.startsWith('struct:')) return '#2e9ba5'
  if (t === 'text') return '#0f9879'
  return '#af762d'
}

function clip(str, n) {
  const text = String(str || '').replaceAll('\n', ' ')
  let score = 0
  for (let i = 0; i < text.length; i++) {
    score += text.charCodeAt(i) > 255 ? 1 : 0.56
    if (score > n) return text.slice(0, i) + '…'
  }
  return text
}
function nodeState(s, node) {
  const ids = node.members || [node.id]
  const steps = s.steps.filter((st) => ids.includes(st.nodeId) || ids.includes(st.error?.nodeId))
  const active = steps.filter((st) => !st.finishedAt)
  if (active.length) {
    const st = active.at(-1)
    const phase =
      st.phase === 'waiting'
        ? st.requestId
          ? '待回答'
          : '待汇合'
        : st.phase === 'ready'
          ? '排队中'
          : '工作中'
    return {
      label: phase + (active.length > 1 ? ' × ' + active.length : ''),
      color: st.phase === 'waiting' ? 'var(--gold)' : 'var(--blue)',
    }
  }
  if (steps.some((st) => st.error))
    return { label: steps.at(-1).phase === 'interrupted' ? '已中断' : '失败', color: 'var(--red)' }
  if (steps.length) return { label: statusNames[steps.at(-1).phase], color: 'var(--primary)' }
  if (s.issues?.some((d) => ids.includes(d.nodeId))) return { label: '需修改', color: 'var(--red)' }
  return {}
}

function caption(s, n) {
  const conf = n.config || {}
  switch (n.kind) {
    case 'constant':
      return summary(conf.type, conf.value, s.catalog)
    case 'field':
      return (
        properties(conf.of, false, s.catalog).find(
          (p) => JSON.stringify(p.path) === JSON.stringify(conf.path)
        )?.name || typeName(conf.of, s.catalog)
      )
    case 'equals':
    case 'task.edit':
    case 'task.create': {
      const key = n.kind === 'equals' ? 'right' : 'status'
      const input = portAt(n, 'in:' + key)
      if (!source(s.g, [n.id, key]) && input?.rule?.default != null)
        return summary(input.type, input.rule.default, s.catalog)
      return ''
    }
    case 'agent.profile':
      return byID(S.profiles, conf.profileId)?.name
    case 'mcp.call':
      return conf.tool
    case 'math':
      return { add: '加法', sub: '减法', mul: '乘法', div: '除法' }[conf.op]
    case 'agent.call': {
      const src = source(s.g, [n.id, 'agent'])
      return src ? s.layout[src[0]]?.name : summary('agent', portAt(n, 'in:agent')?.rule?.default)
    }
    case 'composite':
      return n.members.length + ' 个节点'
    default:
      return ''
  }
}
function nodeShape(s, n) {
  const markup = [],
    attrs = {}
  function shape(tagName, selector, a) {
    markup.push({ tagName, selector })
    attrs[selector] = a
  }
  function text(id, x, y, value, opts = {}) {
    shape('text', id, {
      refX: 0,
      refY: 0,
      x,
      y,
      text: value,
      fontFamily: 'var(--sans)',
      textVerticalAnchor: 'middle',
      textAnchor: 'start',
      fill: 'var(--ink)',
      fontSize: 12,
      pointerEvents: 'none',
      ...opts,
    })
  }
  const count = { in: 0, out: 0 }
  const total = Math.max(1, ...['in', 'out'].map((dir) => n.ports.filter((p) => p.direction === dir).length))
  const color = colors[n.category]
  const note = caption(s, n)
  const height = 58 + total * 35
  const state = nodeState(s, n)
  shape('rect', 'body', {
    width,
    height,
    rx: 11,
    fill: 'var(--paper)',
    stroke: state.color || 'var(--edge)',
    strokeWidth: state.color ? 2.5 : 1.4,
  })
  shape('path', 'accent', {
    d: 'M12 13v17',
    stroke: color,
    strokeWidth: 4,
    strokeLinecap: 'round',
    pointerEvents: 'none',
  })
  shape('path', 'split', { d: 'M1 43H243', stroke: 'var(--line)', pointerEvents: 'none' })
  const title = n.name || n.kind
  text('title', 23, 21, clip(title, note ? 9 : 12), { fontSize: 14, fontWeight: 650 })
  text('sub', width - 10, 21, clip(state.label || note || categories[n.category], 7), {
    textAnchor: 'end',
    fontSize: 11,
    fontWeight: 550,
    fill: state.color || 'var(--muted)',
  })
  const items = []
  n.ports.forEach((pin, i) => {
    const right = pin.direction === 'out'
    const x = right ? width : 0,
      y = 65 + count[pin.direction]++ * 35
    const exec = pin.kind === 'exec'
    const fill = pinColor(pin)
    const options = { textAnchor: right ? 'end' : 'start' }
    text('pin' + i, right ? width - 13 : 13, y - (exec ? 0 : 6), clip(pin.name, 8), options)
    if (!exec)
      text('type' + i, right ? width - 13 : 13, y + 8, clip(typeName(pin.type, s.catalog), 9), {
        ...options,
        fontSize: 10,
        fill: 'var(--muted)',
      })
    const shape = exec ? { tagName: 'path', selector: 'mark' } : { tagName: 'circle', selector: 'mark' }
    const tip = pin.name + (exec ? '' : ' · ' + typeName(pin.type, s.catalog))
    items.push({
      id: keyOf(pin),
      group: 'fixed',
      args: { x, y },
      markup: [shape, { tagName: 'circle', selector: 'hit' }, { tagName: 'title', selector: 'tip' }],
      attrs: {
        tip: { text: tip },
        hit: {
          magnet: !s.readonly,
          r: 11,
          fill: 'transparent',
          cursor: s.readonly ? 'default' : 'crosshair',
        },
        mark: {
          ...(exec ? { d: 'M-5 -7L7 0L-5 7Z' } : { r: 5.8 }),
          fill,
          stroke: 'var(--paper)',
          strokeWidth: 1.5,
          pointerEvents: 'none',
        },
      },
    })
  })
  return {
    id: n.id,
    x: n.at[0],
    y: n.at[1],
    width,
    height,
    shape: 'rect',
    markup,
    attrs,
    zIndex: 3,
    ports: { groups: { fixed: { position: 'absolute' } }, items },
  }
}

function groupShape(c, nodes) {
  const children = c.members.map((id) => nodes.find((n) => n.id === id))
  const x = Math.min(...children.map((n) => n.x)) - 18,
    y = Math.min(...children.map((n) => n.y)) - 44
  const width = Math.max(...children.map((n) => n.x + n.width)) - x + 18
  const height = Math.max(...children.map((n) => n.y + n.height)) - y + 18
  return {
    shape: 'rect',
    id: c.id,
    x,
    y,
    width,
    height,
    zIndex: 0,
    attrs: {
      body: {
        rx: 16,
        stroke: 'var(--ring)',
        strokeDasharray: '5 4',
        strokeWidth: 1,
        fill: 'var(--mint)',
        fillOpacity: 0.55,
      },
      label: {
        text: c.name,
        fontSize: 13,
        refX: 18,
        refY: 22,
        textAnchor: 'start',
        textVerticalAnchor: 'middle',
        fontWeight: 650,
        fill: 'var(--primary)',
      },
    },
  }
}

export function setupCanvas(s) {
  const container = $('#graph')
  const graph = new Graph({
    container,
    autoResize: true,
    async: false,
    background: { color: 'var(--soft)' },
    grid: { visible: true, size: 10, type: 'dot', args: { color: '#95a8a680', thickness: 1 } },
    panning: { enabled: true, eventTypes: ['leftMouseDown', 'mouseWheelDown'] },
    mousewheel: { enabled: true, zoomAtMousePosition: true, minScale: 0.15, maxScale: 2, factor: 1.12 },
    interacting: s.readonly
      ? false
      : { edgeMovable: false, arrowheadMovable: false, vertexMovable: false, vertexAddable: false },
    connecting: {
      allowBlank: true,
      allowLoop: true,
      allowNode: false,
      allowPort: true,
      allowEdge: false,
      allowMulti: true,
      connectionPoint: 'anchor',
      snap: { radius: 14 },
      connector: curve,
      createEdge: () =>
        graph.createEdge({
          data: { draft: true },
          attrs: { line: { stroke: 'var(--primary)', strokeWidth: 2, targetMarker: null } },
        }),
    },
  })
  graph.use(new MiniMap({ container: $('#minimap'), width: 186, height: 108, padding: 6, scalable: false }))
  graph.use(
    new Selection({
      enabled: true,
      rubberband: !s.readonly,
      modifiers: 'shift',
      multiple: !s.readonly,
      multipleSelectionModifiers: ['ctrl', 'meta', 'shift'],
      rubberEdge: false,
      showNodeSelectionBox: false,
      showEdgeSelectionBox: false,
      selectNodeOnMoved: true,
      content: false,
      pointerEvents: 'none',
      movable: !s.readonly,
    })
  )
  let updating = false
  function draw() {
    updating = true
    s.view = visibleGraph(s.g, s.layout, s.inside)
    const nodes = [...s.view.nodes.values()].map((n) => nodeShape(s, n))
    const groups = s.view.groups.map((g) => groupShape(g, nodes))
    // 相邻节点用横向曲线，跨节点和回连的线避开中间节点。分组背景不挡线。
    const detour = {
      name: 'manhattan',
      args: {
        startDirections: ['right'],
        endDirections: ['left'],
        excludeNodes: groups.map((g) => g.id),
        padding: 6,
        step: 16,
        maxLoopCount: 5000,
      },
    }
    const edges = s.view.edges.map((edge, i) => {
      const [from, pin] = edge.from
      const node = s.view.nodes.get(from)
      const gap = s.view.nodes.get(edge.to[0]).at[0] - node.at[0] - width
      const around = gap < 0 || gap > width
      const color = pinColor(portAt(node, pin))
      const exec = edge.kind === 'exec'
      return {
        shape: 'edge',
        id: 'line-' + i,
        zIndex: 1,
        source: { cell: from, port: pin },
        target: { cell: edge.to[0], port: edge.to[1] },
        router: around ? detour : undefined,
        connector: around ? { name: 'rounded', args: { radius: 15 } } : curve,
        data: { edgeIndex: i },
        attrs: {
          line: {
            stroke: color,
            strokeWidth: exec ? 2.3 : 1.8,
            strokeOpacity: exec ? 0.95 : 0.73,
            targetMarker: exec ? { name: 'block', width: 7, height: 8 } : null,
          },
        },
      }
    })
    graph.fromJSON({ nodes: [...groups, ...nodes], edges })
    s.ids = s.ids.filter((id) => graph.getCellById(id))
    graph.resetSelection(s.ids)
    $('#blank-graph').hidden = nodes.length !== 0
    $('#minimap').hidden = nodes.length < 4
    updating = false
  }
  function states() {
    for (const n of s.view.nodes.values()) {
      const node = graph.getCellById(n.id)
      const state = nodeState(s, n)
      node?.attr({
        body: { stroke: state.color || 'var(--edge)', strokeWidth: state.color ? 2.5 : 1.4 },
        sub: {
          text: clip(state.label || caption(s, n) || categories[n.category], 7),
          fill: state.color || 'var(--muted)',
        },
      })
    }
  }
  graph.on('selection:changed', () => {
    if (updating) return
    const cells = graph.getSelectedCells()
    const edge = cells.find((n) => n.isEdge() && n.getData()?.edgeIndex != null)
    s.selected(
      cells.filter((c) => c.isNode()).map((c) => c.id),
      edge?.getData().edgeIndex
    )
  })
  graph.on('node:dblclick', ({ node }) => {
    if (byID(s.g.composites, node.id)) s.enter(node.id)
    else if (!s.readonly) s.configure(node.id)
  })
  graph.on('blank:contextmenu', ({ x, y, e }) => {
    e.preventDefault()
    showPicker(s, [x, y])
  })
  graph.on('blank:dblclick', ({ x, y }) => showPicker(s, [x, y]))
  graph.on('blank:mousedown', closePicker)
  graph.on('node:moved', ({ node }) => {
    if (updating || s.readonly) return
    const moved = graph.getSelectedCells().filter((c) => c.isNode())
    if (!moved.includes(node)) moved.push(node)
    const changes = new Map()
    for (const item of moved) {
      const old =
        s.view.nodes.get(item.id)?.at ||
        groupShape(
          byID(s.g.groups, item.id),
          [...s.view.nodes.values()].map((n) => nodeShape(s, n))
        )
      const { x, y } = item.position()
      const dx = x - (old.x ?? old[0]),
        dy = y - (old.y ?? old[1])
      if (!dx && !dy) continue
      for (const child of realIDs(s.g, [item.id])) changes.set(child, [dx, dy])
    }
    if (changes.size)
      s.change(
        (g) => {
          for (const [id, [dx, dy]] of changes) {
            const n = byID(g.nodes, id)
            n.at = [n.at[0] + dx, n.at[1] + dy]
          }
        },
        s.ids,
        false
      )
  })
  // 落在空白处也需要弹出菜单。X6 的 connected 只报告端点更换，不报告坐标变化。
  graph.on('edge:mouseup', ({ edge }) => {
    if (!edge.getData()?.draft || s.readonly) return
    const from = edge.getSource(),
      to = edge.getTarget()
    const pinRef = (p) => ({ id: p.cell, pin: portAt(s.view.nodes.get(p.cell), p.port) })
    queueMicrotask(async () => {
      edge.remove()
      if (!from.port) return
      const a = pinRef(from)
      try {
        if (to.port) await s.change((g) => connect(g, a, pinRef(to)), [to.cell], false)
        else if (to.x != null) await showPicker(s, [to.x, to.y], a)
      } catch (err) {
        toast(err.message, true)
      }
    })
  })
  function zoomLabel() {
    $('#scale').textContent = Math.round(graph.zoom() * 100) + '%'
  }
  graph.on('scale', zoomLabel)
  function fit(initial = false) {
    if (graph.getNodes().length) graph.zoomToFit({ padding: 42, minScale: 0.16, maxScale: 1 })
    else graph.translate(40, 40)
    if (initial && graph.zoom() < 0.73) {
      const focal = s.steps.find((st) => !st.finishedAt)?.nodeId
      graph.zoomTo(0.9)
      const box = graph.getContentArea()
      graph.translate(
        40 - box.x * 0.9,
        Math.max(42, (container.clientHeight - box.height * 0.9) / 2) - box.y * 0.9
      )
      if (focal) center(focal)
    }
    zoomLabel()
  }
  function center(id) {
    const cell = graph.getCellById(id)
    if (cell) graph.centerCell(cell)
  }
  function middle() {
    const rect = container.getBoundingClientRect()
    const p = graph.clientToLocal(rect.left + rect.width / 2, rect.top + rect.height / 2)
    return [Math.round(p.x), Math.round(p.y)]
  }
  function freeSpot() {
    const [x, y] = middle()
    let point = [x - width / 2, y - 72]
    const last = s.view.nodes.get(s.ids.at(-1))
    if (last) point = [last.at[0] + 315, last.at[1]]
    const nodes = graph.getNodes()
    while (
      nodes.some((n) => n.getBBox().intersectsWithRect({ x: point[0], y: point[1], width, height: 164 }))
    )
      point[1] += 184
    return point
  }
  if (!s.readonly) {
    container.ondragover = (e) => {
      e.preventDefault()
      e.dataTransfer.dropEffect = 'copy'
    }
    container.ondrop = (e) => {
      e.preventDefault()
      const { x, y } = graph.clientToLocal(e.clientX, e.clientY)
      const raw = e.dataTransfer.getData('application/vk-node'),
        id = e.dataTransfer.getData('application/vk-variable')
      if (raw) addNode(s, JSON.parse(raw), [x, y])
      if (id) showPicker(s, [x, y], null, id)
    }
  }
  return {
    graph,
    draw,
    states,
    center,
    fit,
    middle,
    freeSpot,
    select(ids) {
      updating = true
      graph.resetSelection(ids)
      updating = false
    },
    destroy: () => graph.dispose(),
  }
}
