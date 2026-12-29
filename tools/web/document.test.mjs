import test from 'node:test'
import assert from 'node:assert/strict'

// 图文档测试只需要读取本地视图偏好，无需启动浏览器。
Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const {
  normalize,
  boundaries,
  visibleGraph,
  assignSteps,
  selectionCopy,
  paste,
  connect,
  mergeInputs,
  operationChanges,
  disconnectMissing,
} = await import('../../web/blueprint/document.js')

const data = (id, direction, type = 'text') => ({ id, name: id, direction, kind: 'data', type })
const edge = (from, to) => ({ kind: 'data', from, to })

test('组合只给同侧可见的重名分支编号，保留原始名称和内部连线目标', () => {
  const ports = ['a', 'b', 'c'].map((id) => ({
    id,
    direction: 'out',
    kind: 'exec',
    name: '失败',
    hidden: id === 'b',
    targets: [[id, 'fail']],
  }))
  const group = { id: 'group', members: ['a', 'b', 'c'], ports }
  const g = normalize({ nodes: group.members.map((id) => ({ id, at: [0, 0] })), composites: [group] })
  const shown = visibleGraph(g, {}).nodes.get(group.id).ports
  assert.deepEqual(
    shown.map((p) => p.name),
    ['失败 1', '失败 2']
  )
  assert.deepEqual(shown[1].targets, [['c', 'fail']])
  assert.equal(ports[2].name, '失败')
})

test('步骤同时标记动作和错误来源，折叠组合与实时刷新不重复累计', () => {
  const pair = { id: 'pair', members: ['a', 'b'], ports: [] }
  const g = normalize({ nodes: ['a', 'b', 'c'].map((id) => ({ id, at: [0, 0] })), composites: [pair] })
  const first = { nodeId: 'a', error: { nodeId: 'b' } }
  const second = { nodeId: 'c', error: { nodeId: 'a' } }
  const view = visibleGraph(g, {})
  assignSteps(view, [first, second])
  assert.deepEqual(view.nodes.get('pair').steps, [first, second])
  assert.deepEqual(view.nodes.get('c').steps, [second])
  assignSteps(view, [second])
  assert.deepEqual(view.nodes.get('pair').steps, [second])
  const inside = visibleGraph(g, {}, 'pair')
  assignSteps(inside, [first, second])
  assert.deepEqual(inside.nodes.get('a').steps, [first, second])
  assert.deepEqual(inside.nodes.get('b').steps, [first])
})

test('合并输入只合并外观，展开后仍有两份独立的真实连线与默认值', () => {
  const group = { id: 'pair', name: '测试和审查', members: ['a', 'b'], ports: [] }
  const g = normalize({ nodes: ['a', 'b', 'source'].map((id) => ({ id, at: [0, 0] })), composites: [group] })
  const ports = [data('item', 'in', 'task')]
  const output = data('task', 'out', 'task')
  const layout = { a: { ports }, b: { ports }, source: { ports: [output] } }
  boundaries(g, layout, group)
  assert.equal(group.ports.length, 2)
  mergeInputs(
    g,
    group,
    group.ports.map((p) => p.id),
    '审查目标',
    { optional: true },
    null
  )
  connect(g, { id: 'pair', pin: group.ports[0] }, { id: 'source', pin: output })
  const visible = visibleGraph(g, layout)
  assert.equal(visible.edges.length, 1)
  assert.deepEqual(visible.edges[0].indices, [0, 1])
  assert.throws(
    () => connect(g, { id: 'source', pin: output }, { id: 'pair', pin: group.ports[0] }),
    /已有来源/
  )
  g.composites = []
  assert.equal(visibleGraph(g, layout).edges.length, 2)
  assert.deepEqual(
    g.edges.map((e) => e.to),
    [
      ['a', 'item'],
      ['b', 'item'],
    ]
  )
  g.nodes[0].inputs.item.optional = false
  assert.equal(g.nodes[1].inputs.item.optional, true)
})

test('复制组合重新连接内部节点，保留变量引用并断开外部来源', () => {
  const g = normalize({
    nodes: [
      { id: 'reader', at: [10, 10], config: { variableId: 'shared' } },
      { id: 'call', at: [90, 10], inputs: { prompt: { default: '测试' } } },
      { id: 'outside', at: [0, 0] },
    ],
    edges: [edge(['reader', 'value'], ['call', 'agent']), edge(['outside', 'value'], ['call', 'prompt'])],
    composites: [
      { id: 'pair', members: ['reader', 'call'], ports: [{ id: 'p', targets: [['call', 'prompt']] }] },
    ],
  })
  const [id] = paste(g, selectionCopy(g, ['pair']))
  const copy = g.composites[1]
  assert.equal(copy.id, id)
  assert.notEqual(id, 'pair')
  const [reader, call] = g.nodes.slice(3)
  assert.equal(reader.config.variableId, 'shared')
  assert.deepEqual(g.edges.slice(2), [edge([reader.id, 'value'], [call.id, 'agent'])])
  assert.deepEqual(copy.ports[0].targets, [[call.id, 'prompt']])
  call.inputs.prompt.default = '审查'
  assert.equal(g.nodes[1].inputs.prompt.default, '测试')
})

test('操作改名保留边，更换参数类型只清理失效的输入和输出', () => {
  const before = {
    operations: [{ id: 'op', name: '原操作', params: [data('common', 'out'), data('old', 'out')] }],
  }
  const after = structuredClone(before)
  after.operations[0].name = '已改名'
  const g = normalize({
    nodes: [
      { id: 'event', kind: 'event.operation.project', config: { operationId: 'op' } },
      {
        id: 'emit',
        kind: 'operation.emit.project',
        config: { operationId: 'op' },
        inputs: { old: { default: 'abc' } },
      },
    ],
    edges: [edge(['event', 'old'], ['emit', 'old']), edge(['event', 'common'], ['emit', 'common'])],
  })
  assert.deepEqual(operationChanges(g, before, after), [])
  after.operations[0].params[1] = data('new', 'out', 'int')
  const changes = operationChanges(g, before, after)
  assert.deepEqual(
    changes.map((c) => c.missing.map((p) => p.id)),
    [['old'], ['old']]
  )
  disconnectMissing(g, changes)
  assert.deepEqual(g.edges, [edge(['event', 'common'], ['emit', 'common'])])
  assert.deepEqual(g.nodes[1].inputs, {})
  assert.ok(operationChanges(g, before, after).every((c) => c.missing.length === 0))
})
