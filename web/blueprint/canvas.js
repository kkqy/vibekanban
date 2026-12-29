import { Graph, Selection, MiniMap } from '../vendor/graph.js'
import { $, byID, toast } from '../ui.js'
import { assignSteps, connect, portAt, visibleGraph, realIDs } from './document.js'
import { addNode, closePicker, showPicker } from './palette.js'
import { nodeShape, pinColor } from './cards.js'

// 旧蓝图按 244 像素宽度排布。只在视图中拉开列距，写回文档时换回原坐标。
const columnScale = 1.5
const curve = { name: 'smooth', args: { direction: 'H' } }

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
        class: 'bp-group',
        rx: 16,
        stroke: 'var(--bp-group, #7285b6)',
        strokeWidth: 1.5,
        fill: 'var(--bp-group-fill, #536da81f)',
      },
      label: {
        text: c.name,
        fontSize: 13,
        refX: 18,
        refY: 22,
        textAnchor: 'start',
        textVerticalAnchor: 'middle',
        fontWeight: 650,
        fill: 'var(--bp-group-label, #dce5ff)',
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
    grid: 10,
    // 输入按钮自行处理赋值和来源定位，避免同时选中节点、打开属性面板并缩放画布。
    guard: (e) => !!e.target.closest('button[data-do]'),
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
      createEdge: ({ sourceCell, sourcePort }) => {
        const pin = portAt(s.view.nodes.get(sourceCell.id), sourcePort)
        return graph.createEdge({
          data: { draft: true },
          attrs: {
            line: {
              stroke: pin ? pinColor(pin) : 'var(--bp-exec)',
              strokeWidth: 2.7,
              strokeDasharray: '6 6',
              targetMarker: null,
            },
          },
        })
      },
    },
  })
  graph.use(new MiniMap({ container: $('#minimap'), width: 186, height: 108, padding: 6, scalable: false }))
  const modifiers = ['ctrl', 'meta', 'shift']
  const selection = new Selection({
    enabled: true,
    rubberband: !s.readonly,
    modifiers: 'shift',
    multiple: !s.readonly,
    multipleSelectionModifiers: modifiers,
    rubberEdge: false,
    showNodeSelectionBox: false,
    showEdgeSelectionBox: false,
    selectNodeOnMoved: true,
    content: false,
    pointerEvents: 'none',
    movable: !s.readonly,
  })
  graph.use(selection)
  let updating = false
  let positions
  function draw() {
    updating = true
    s.view = visibleGraph(s.g, s.layout, s.inside)
    assignSteps(s.view, s.steps)
    s.view.links = new Map()
    for (const n of s.view.nodes.values()) {
      n.at = [n.at[0] * columnScale, n.at[1]]
      s.view.links.set(n.id, new Map())
    }
    for (const edge of s.view.edges) {
      for (const [id, key] of [edge.from, edge.to]) s.view.links.get(id).set(key, edge)
    }
    const nodes = [...s.view.nodes.values()].map((n) => nodeShape(s, n))
    const groups = s.view.groups.map((g) => groupShape(g, nodes))
    positions = new Map([...groups, ...nodes].map((n) => [n.id, n]))
    // 相邻节点用横向曲线，跨节点和回连的线避开中间节点。分组背景不挡线。
    const detour = {
      name: 'manhattan',
      args: {
        startDirections: ['right'],
        endDirections: ['left'],
        excludeNodes: groups.map((g) => g.id),
        padding: 14,
        step: 16,
        maxLoopCount: 5000,
      },
    }
    const edges = s.view.edges.map((edge, i) => {
      const [from, pin] = edge.from
      const node = s.view.nodes.get(from)
      const a = positions.get(from),
        b = positions.get(edge.to[0])
      const gap = b.x - a.x - a.width
      const around =
        gap <= 14 ||
        (gap > 228 &&
          nodes.some(
            (c) =>
              c.x > a.x + a.width &&
              c.x + c.width < b.x &&
              c.y <= Math.max(a.y + a.height, b.y + b.height) &&
              c.y + c.height >= Math.min(a.y, b.y)
          ))
      const color = pinColor(portAt(node, pin))
      const exec = edge.kind === 'exec'
      return {
        shape: 'edge',
        id: 'line-' + i,
        zIndex: 1,
        source: { cell: from, port: pin },
        target: { cell: edge.to[0], port: edge.to[1] },
        router: around ? detour : undefined,
        connector: around ? { name: 'rounded', args: { radius: 24 } } : curve,
        data: { edgeIndex: i },
        attrs: {
          wrap: { strokeWidth: 16, vectorEffect: 'non-scaling-stroke' },
          line: {
            stroke: color,
            strokeWidth: exec ? 3.2 : 2.7,
            strokeLinecap: 'round',
            targetMarker: null,
          },
        },
      }
    })
    // 重画会替换 X6 节点对象。先清空旧对象，确保同名节点重新获得选中高亮。
    graph.resetSelection([])
    graph.fromJSON({ nodes: [...groups, ...nodes], edges })
    s.ids = s.ids.filter((id) => graph.getCellById(id))
    graph.resetSelection(s.ids)
    $('#blank-graph').hidden = nodes.length !== 0
    $('#minimap').hidden = !s.minimap || !nodes.length
    updating = false
  }
  function states() {
    assignSteps(s.view, s.steps)
    for (const n of s.view.nodes.values()) {
      const node = graph.getCellById(n.id)
      node.attr({ content: nodeShape(s, n).attrs.content })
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
  graph.on('node:dblclick', ({ node, e }) => {
    if (e.target.closest('button')) return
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
      const old = positions.get(item.id)
      const { x, y } = item.position()
      const dx = (x - old.x) / columnScale,
        dy = y - old.y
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
    const scale = graph.zoom()
    $('#scale').textContent = Math.round(scale * 100) + '%'
    const spacing = scale * (scale < 0.45 ? 40 : 20)
    container.style.backgroundSize = spacing + 'px ' + spacing + 'px'
  }
  // 只在自动取景时跟随面板和窗口大小重新排布视野，保留用户手动缩放或平移后的视角。
  let framing
  graph.on('scale', () => {
    framing = null
    zoomLabel()
  })
  graph.on('translate', ({ tx, ty }) => {
    framing = null
    container.style.backgroundPosition = tx + 'px ' + ty + 'px'
  })
  // 适应画布和定位节点都以浮窗之外最宽的一段为中心。
  function space() {
    const { left, width, height } = container.getBoundingClientRect()
    const panels = [...$('#workspace').querySelectorAll('aside:not(.docked)')]
      .map((p) => p.getBoundingClientRect())
      .filter((r) => r.width)
      .sort((a, b) => a.left - b.left)
    let x = 0,
      free = 0,
      cursor = 0
    for (const panel of panels) {
      if (panel.left - left - cursor > free) {
        x = cursor
        free = panel.left - left - cursor
      }
      cursor = Math.max(cursor, panel.right - left)
    }
    if (width - cursor > free) {
      x = cursor
      free = width - cursor
    }
    if (free < 280) {
      x = 0
      free = width
    }
    return { x: x + 22, y: 66, width: free - 44, height: Math.max(80, height - 132) }
  }
  function fit(initial = false) {
    if (!positions.size) {
      graph.translate(40, 40)
      zoomLabel()
      return
    }
    const area = space()
    const box = graph.getContentArea()
    let width = box.width,
      height = box.height,
      left = area.x
    let scale = Math.min(1, area.width / width, area.height / height)
    // 长蓝图初次打开时，先展示能看清文字的前几列。点「显示全部节点」仍可总览全图。
    if (initial && scale < 0.73) {
      const nodes = [...positions.values()]
      const first = nodes.filter((n) => n.x + n.width - box.x <= area.width / 0.76)
      width = Math.max(1, ...first.map((n) => n.x + n.width - box.x))
      height = Math.max(1, ...first.map((n) => n.y + n.height - box.y))
      scale = Math.min(1, area.width / width, Math.max(0.76, area.height / height))
      const next = Math.min(...nodes.map((n) => n.x - box.x).filter((x) => x > width))
      // 窗口高度限制缩放时，留足右侧间距，避免只露出下一列的一条边。
      left = Math.max(area.x, area.x + area.width + 30 - next * scale)
      left = Math.min(left, area.x + area.width - width * scale)
    }
    graph.zoomTo(Math.max(0.15, scale))
    scale = graph.zoom()
    graph.translate(
      Math.max(left, area.x + (area.width - width * scale) / 2) - box.x * scale,
      area.y + Math.max(0, (area.height - height * scale) / 2) - box.y * scale
    )
    const active = initial && s.steps.find((st) => !st.finishedAt)
    if (active) {
      const node = [...s.view.nodes.values()].find(
        (n) => n.id === active.nodeId || n.members?.includes(active.nodeId)
      )
      if (node) revealNode(node.id)
    }
    zoomLabel()
    framing = initial ? 'initial' : 'all'
  }
  function adjust() {
    if (framing) fit(framing === 'initial')
    if (s.ids.length === 1) revealNode(s.ids[0])
  }
  graph.on('resize', adjust)
  function center(id) {
    const node = positions.get(id)
    if (!node) return
    const area = space()
    const scale = graph.zoom()
    graph.translate(
      area.x + area.width / 2 - (node.x + node.width / 2) * scale,
      area.y + area.height / 2 - (node.y + node.height / 2) * scale
    )
  }
  function revealNode(id) {
    const node = positions.get(id)
    if (!node) return
    const area = space()
    const rect = container.getBoundingClientRect()
    const p = graph.localToClient(node.x, node.y)
    const x = p.x - rect.left,
      y = p.y - rect.top
    if (
      x < area.x - 4 ||
      x + node.width * graph.zoom() > area.x + area.width + 4 ||
      y < area.y - 4 ||
      y + node.height * graph.zoom() > area.y + area.height + 4
    )
      center(id)
  }
  function middle() {
    const rect = container.getBoundingClientRect()
    const p = graph.clientToLocal(rect.left + rect.width / 2, rect.top + rect.height / 2)
    return [Math.round(p.x), Math.round(p.y)]
  }
  function freeSpot() {
    const [x, y] = middle()
    const width = 342
    let point = [x - width / 2, y - 72]
    const last = positions.get(s.ids.at(-1))
    if (last) point = [last.x + last.width + 86, last.y]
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
    revealNode,
    adjust,
    fit,
    middle,
    freeSpot,
    toDocument: ([x, y]) => [x / columnScale, y],
    multi(active) {
      graph.setRubberbandModifiers(active ? null : 'shift')
      selection.options.multipleSelectionModifiers = active ? null : modifiers
      if (active) graph.disablePanning()
      else graph.enablePanning()
    },
    select(ids) {
      updating = true
      graph.resetSelection(ids)
      updating = false
    },
    destroy() {
      graph.off('resize', adjust)
      graph.dispose()
    },
  }
}
