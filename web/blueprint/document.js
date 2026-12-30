import { uid, byID, blankGraph } from '../ui.js'
import { definition } from '../fields.js'

export const same = (a, b) => a?.[0] === b?.[0] && a?.[1] === b?.[1]
export const keyOf = (port) => port.direction + ':' + port.id
export const compatible = (a, b) => a.direction !== b.direction && a.kind === b.kind && a.type === b.type
export const portAt = (desc, key) => desc?.ports.find((p) => keyOf(p) === key)
export const pair = (id, p) => p.targets || [[id, p.id]]
export const source = (g, target) => g.edges.find((e) => e.kind === 'data' && same(target, e.to))?.from

export function properties(type, write = false, catalog) {
  if (write && (type === 'document' || type === 'artifact')) return []
  const items = []
  for (const f of definition(type, catalog)?.fields || []) {
    if (type === 'task' && write && !['title', 'content', 'status'].includes(f.id)) continue
    items.push({ type: f.type, name: f.name, path: [f.id] })
    for (const sub of properties(f.type, write, catalog)) {
      items.push({ type: sub.type, name: f.name + '.' + sub.name, path: [f.id, ...sub.path] })
    }
  }
  return items
}

export function normalize(g) {
  const graph = blankGraph()
  for (const key of Object.keys(graph)) graph[key] = g[key] ?? graph[key]
  return graph
}

// 组合只改变端点的外观，所有执行和数据线始终指向真实节点。
export function boundaries(g, layout, c) {
  const existing = c.ports || []
  const ports = []
  for (const id of c.members) {
    for (const pin of layout[id]?.ports || []) {
      const target = [id, pin.id]
      const out = pin.direction === 'out'
      const related = g.edges.filter((e) => same(out ? e.from : e.to, target))
      if (related.length && related.every((e) => c.members.includes((out ? e.to : e.from)[0]))) continue
      const prev = existing.find(
        (p) =>
          p.direction === pin.direction &&
          p.type === pin.type &&
          p.kind === pin.kind &&
          p.targets.some((t) => same(t, target))
      )
      const merged = prev && byID(ports, prev.id)
      if (merged) {
        merged.targets.push(target)
        if (pin.required) merged.required = true
        if (!pin.advanced) delete merged.advanced
        continue
      }
      ports.push({
        ...pin,
        id: prev?.id || uid(),
        name: prev?.name || pin.name,
        targets: [target],
        hidden: prev?.hidden || false,
      })
    }
  }
  c.ports = ports
}

export function visibleGraph(g, layout, inside) {
  const active = byID(g.composites, inside)
  const insideIDs = active && new Set(active.members)
  const visible = new Map(),
    wrappers = new Map()
  if (!active && g.composites.length) {
    const nodes = new Map(g.nodes.map((n) => [n.id, n]))
    for (const c of g.composites) {
      const members = c.members.map((id) => nodes.get(id)).filter(Boolean)
      if (!members.length) continue
      const at = [Math.min(...members.map((n) => n.at[0])), Math.min(...members.map((n) => n.at[1]))]
      for (const n of members) wrappers.set(n.id, c)
      const ports = c.ports.filter((p) => !p.hidden)
      const branches = ports.filter((p) => p.kind === 'exec')
      visible.set(c.id, {
        ...c,
        at,
        category: 'composite',
        kind: 'composite',
        // 多个内部动作可能各有一个「失败」出口。仅在视图中给同侧重名分支编号。
        ports: ports.map((p) => {
          if (p.kind !== 'exec') return p
          const peers = branches.filter((b) => b.direction === p.direction && b.name === p.name)
          return peers.length > 1 ? { ...p, name: p.name + ' ' + (peers.indexOf(p) + 1) } : p
        }),
      })
    }
  }
  for (const n of g.nodes) {
    if (wrappers.has(n.id) || (insideIDs && !insideIDs.has(n.id))) continue
    visible.set(n.id, { ...n, ...layout[n.id] })
  }
  const edges = new Map()
  function endpoint(pair, dir) {
    const wrapper = wrappers.get(pair[0])
    if (!wrapper) return visible.has(pair[0]) ? [pair[0], dir + ':' + pair[1]] : null
    const p = wrapper.ports.find(
      (p) => p.direction === dir && !p.hidden && p.targets.some((t) => same(t, pair))
    )
    return p ? [wrapper.id, keyOf(p)] : null
  }
  for (const [index, edge] of g.edges.entries()) {
    const from = endpoint(edge.from, 'out'),
      to = endpoint(edge.to, 'in')
    if (!from || !to || (from[0] === to[0] && wrappers.has(edge.from[0]))) continue
    if (!portAt(visible.get(from[0]), from[1]) || !portAt(visible.get(to[0]), to[1])) continue
    const key = JSON.stringify([from, to])
    const match = edges.get(key)
    if (match) match.indices.push(index)
    else edges.set(key, { from, to, kind: edge.kind, indices: [index] })
  }
  const groups = g.groups.filter((c) => c.members.every((id) => visible.has(id)))
  return { nodes: visible, edges: [...edges.values()], groups, wrappers }
}

// 按到达顺序归入可见节点。动作和报错来源在同一组合内时只计一次。
export function assignSteps(view, steps) {
  const owner = (id) => view.nodes.get(view.wrappers.get(id)?.id ?? id)
  for (const node of view.nodes.values()) node.steps = []
  for (const step of steps) {
    const node = owner(step.nodeId)
    node?.steps.push(step)
    if (step.error?.nodeId) {
      const cause = owner(step.error.nodeId)
      if (cause !== node) cause?.steps.push(step)
    }
  }
}

export function connect(g, a, b) {
  if (!compatible(a.pin, b.pin)) throw Error('请选择方向相反、类型相同的引脚')
  const [from, to] = a.pin.direction === 'out' ? [a, b] : [b, a]
  const kind = from.pin.kind
  const origin = pair(from.id, from.pin)[0]
  const targets = pair(to.id, to.pin)
  if (kind === 'exec' && g.edges.some((e) => e.kind === kind && same(e.from, origin)))
    throw Error('执行出口已有后继。需要多路执行时请添加并发节点。')
  if (kind === 'data' && targets.some((t) => source(g, t))) throw Error('输入已有来源，请先断开原连线。')
  for (const target of targets) g.edges.push({ kind, from: origin, to: target })
}
export function setRule(g, targets, rule) {
  for (const [id, key] of targets) {
    const n = byID(g.nodes, id)
    n.inputs ??= {}
    n.inputs[key] = structuredClone(rule)
  }
}

export function mergeInputs(g, c, selected, name, rule, origin) {
  const ports = c.ports.filter((p) => selected.includes(p.id))
  if (
    ports.length < 2 ||
    ports.some((p) => p.kind !== 'data' || p.direction !== 'in' || p.type !== ports[0].type)
  )
    throw Error('请勾选至少两个相同类型的数据输入')
  const targets = ports.flatMap((p) => p.targets)
  setRule(g, targets, rule)
  g.edges = g.edges.filter((e) => !targets.some((t) => same(t, e.to)))
  if (origin) for (const t of targets) g.edges.push({ kind: 'data', from: origin, to: t })
  Object.assign(ports[0], { name, targets, rule, hidden: false })
  c.ports = c.ports.filter((p) => !ports.slice(1).includes(p))
}

export function realIDs(g, ids) {
  return [
    ...new Set(ids.flatMap((id) => byID(g.groups, id)?.members || byID(g.composites, id)?.members || [id])),
  ]
}
export function selectionCopy(g, selection) {
  const ids = realIDs(g, selection)
  const keep = (c) => c.members.every((id) => ids.includes(id))
  return structuredClone({
    nodes: g.nodes.filter((n) => ids.includes(n.id)),
    edges: g.edges.filter((e) => ids.includes(e.from[0]) && ids.includes(e.to[0])),
    groups: g.groups.filter(keep),
    composites: g.composites.filter((c) => selection.includes(c.id)),
  })
}
export function paste(g, clip, inside) {
  const copy = structuredClone(clip),
    map = new Map()
  const remap = (t) => [map.get(t[0]), t[1]]
  for (const n of copy.nodes) {
    map.set(n.id, uid())
    n.id = map.get(n.id)
    n.at = [n.at[0] + 48, n.at[1] + 48]
    g.nodes.push(n)
  }
  for (const edge of copy.edges) g.edges.push({ ...edge, from: remap(edge.from), to: remap(edge.to) })
  for (const c of [...copy.groups, ...copy.composites]) {
    c.id = uid()
    c.members = c.members.map((id) => map.get(id))
    for (const p of c.ports || []) {
      p.id = uid()
      p.targets = p.targets.map(remap)
    }
  }
  g.groups.push(...copy.groups)
  const container = byID(g.composites, inside)
  if (container) container.members.push(...map.values())
  else g.composites.push(...copy.composites)
  const wrapped = container ? [] : copy.composites.flatMap((c) => c.members)
  return [...map.values()]
    .filter((id) => !wrapped.includes(id))
    .concat(container ? [] : copy.composites.map((c) => c.id))
}
export function removeNodes(g, ids) {
  const del = realIDs(g, ids)
  g.edges = g.edges.filter((e) => !del.includes(e.from[0]) && !del.includes(e.to[0]))
  g.nodes = g.nodes.filter((n) => !del.includes(n.id))
  for (const name of ['groups', 'composites']) {
    for (const c of g[name]) c.members = c.members.filter((id) => !del.includes(id))
    g[name] = g[name].filter((c) => c.members.length)
  }
}

export function operationTarget(kind) {
  if (kind.startsWith('event.operation.') || kind.startsWith('operation.emit.')) return kind.split('.')[2]
}

export function repeatedOperations(g, catalog) {
  const listeners = new Set()
  const triggers = new Set()
  for (const node of g.nodes) {
    if (node.kind.startsWith('event.operation.')) listeners.add(node.config.operationId)
    if (node.kind.startsWith('operation.emit.')) triggers.add(node.config.operationId)
  }
  return catalog.operations.filter((op) => listeners.has(op.id) && triggers.has(op.id)).map((op) => op.name)
}

// 操作按字段标识匹配。只有牵涉连线、默认值或组合端口的旧字段需要作者手工处理。
export function operationChanges(g, previous, current) {
  const changes = []
  for (const node of g.nodes) {
    if (!operationTarget(node.kind) && node.kind !== 'call.return') continue
    const id = node.config?.operationId
    const before = byID(previous.operations, id)
    const after = byID(current.operations, id)
    if (!before || !after) continue
    const fields = node.kind === 'call.return' ? 'outputs' : 'params'
    const oldFields = before[fields] || []
    const newFields = after[fields] || []
    if (JSON.stringify(oldFields) === JSON.stringify(newFields)) continue
    const removed = oldFields.filter(
      (p) => !newFields.some((next) => p.id === next.id && p.type === next.type)
    )
    const direction = node.kind.startsWith('event.') ? 'out' : 'in'
    const end = direction === 'out' ? 'from' : 'to'
    const missing = removed.filter((p) => {
      const target = [node.id, p.id]
      return (
        (direction === 'in' && node.inputs?.[p.id]) ||
        (direction === 'out' && node.expand?.some((x) => x.port === p.id)) ||
        g.edges.some((e) => same(e[end], target)) ||
        g.composites.some((c) =>
          c.ports.some((port) => port.direction === direction && port.targets.some((t) => same(t, target)))
        )
      )
    })
    changes.push({ id: node.id, name: after.name, missing, end })
  }
  return changes
}
export function disconnectMissing(g, changes) {
  for (const { id, missing, end } of changes) {
    const node = byID(g.nodes, id)
    for (const param of missing) {
      if (end === 'to' && node.inputs) delete node.inputs[param.id]
      const ids = [param.id]
      if (end === 'from' && node.expand) {
        ids.push(...node.expand.filter((x) => x.port === param.id).map((x) => x.id))
        node.expand = node.expand.filter((x) => x.port !== param.id)
      }
      g.edges = g.edges.filter((e) => e[end][0] !== id || !ids.includes(e[end][1]))
    }
  }
}
