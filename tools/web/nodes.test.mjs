import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { state } = await import('../../web/ui.js')
const { palette } = await import('../../web/blueprint/palette.js')
const { operationChanges, disconnectMissing } = await import('../../web/blueprint/document.js')
const { waitingLabel } = await import('../../web/blueprint/cards.js')

test('从枚举、对象数组拖线时生成对应的分支、模板参数和可排序字段', () => {
  state.project = { commands: [] }
  state.builtins = [
    { kind: 'enum', id: 'status', name: '状态', members: [{ id: 'todo', value: 'todo', name: '未完成' }] },
  ]
  state.catalog = {
    operations: [{ id: 'schedule', name: '排期', target: 'task' }],
    types: [
      {
        kind: 'struct',
        id: 'batch',
        name: '批次',
        fields: [
          { id: 'names', type: 'text[]', name: '名称' },
          { id: 'order', type: 'int', name: '序号' },
        ],
      },
    ],
  }
  const list = (type) =>
    palette({ g: { variables: [] } }, type ? { pin: { type, name: '上游', direction: 'out' } } : null)
  const fromEnum = list('enum:status')
  assert.equal(fromEnum.find((o) => o.kind === 'switch').config.keyType, 'enum:status')
  const fromList = list('struct:batch[]')
  assert.deepEqual(fromList.find((o) => o.kind === 'array.sort').config.path, ['order'])
  assert.equal(fromList.find((o) => o.kind === 'text.format').config.args[0].type, 'struct:batch[]')
  const all = list()
  assert.ok(all.some((o) => o.kind === 'operation.emit' && o.config.operationId === 'schedule'))
  assert.ok(all.some((o) => o.kind === 'constant' && o.config.type === 'struct:batch[]'))
})

test('删除复合操作参数时一起移除展开引脚、连线和原有默认值', () => {
  const op = {
    id: 'op',
    name: '汇报',
    target: 'project',
    params: [{ id: 'card', name: '任务', type: 'task' }],
  }
  const graph = {
    nodes: [
      {
        id: 'event',
        kind: 'event.operation',
        config: { operationId: 'op' },
        expand: [{ id: 'title', port: 'card', path: ['title'] }],
      },
      {
        id: 'emit',
        kind: 'operation.emit',
        config: { operationId: 'op' },
        inputs: { card: { default: { resolve: 'task', taskId: 1 } } },
      },
    ],
    edges: [
      { kind: 'data', from: ['event', 'title'], to: ['show', 'text'] },
      { kind: 'data', from: ['event', 'card'], to: ['emit', 'card'] },
      { kind: 'exec', from: ['event', 'next'], to: ['emit', 'in'] },
    ],
    composites: [],
  }
  const changes = operationChanges(graph, { operations: [op] }, { operations: [{ ...op, params: [] }] })
  assert.equal(changes.length, 2)
  disconnectMissing(graph, changes)
  assert.deepEqual(graph.nodes[0].expand, [])
  assert.deepEqual(graph.nodes[1].inputs, {})
  assert.equal(graph.edges.length, 1)
  assert.equal(graph.edges[0].kind, 'exec')
})

test('等待条件、延时和断点与等待汇合分别标注', () => {
  assert.equal(waitingLabel('wait', { wakeAt: 12 }), '等待条件')
  assert.equal(waitingLabel('delay', { wakeAt: 12 }), '延时中')
  assert.equal(waitingLabel('debug.break', { requestId: 'abc' }), '断点暂停')
  assert.equal(waitingLabel('join', {}), '待汇合')
})

test('会话连线只提供引用，不能添加会话常量、输入表单或转换节点', async () => {
  const { typeChoices, summary } = await import('../../web/fields.js')
  const { compatible } = await import('../../web/blueprint/document.js')
  state.project = { commands: [] }
  state.builtins = []
  state.catalog = { operations: [], types: [
    { kind: 'struct', id: 'context', name: '当前讨论', fields: [{ id: 'current', name: '本轮', type: 'session' }] },
  ] }
  const graph = { g: { variables: [{ id: 'main', name: '主会话', type: 'session' }] } }
  const pin = { kind: 'data', type: 'session', name: '会话', direction: 'out' }
  const list = palette(graph, { pin })
  for (const k of ['session.continue', 'session.agent', 'task.session.get', 'task.session.set', 'task.session.remove'])
    assert.ok(list.some((o) => o.kind === k))
  assert.ok(!list.some((o) => ['constant', 'ui.input', 'convert'].includes(o.kind)))
  assert.ok(!palette(graph).some((o) => o.kind === 'constant' && o.config.type.startsWith('struct:context')))
  assert.match(typeChoices('session'), /会话数组/)
  assert.doesNotMatch(typeChoices('text', true, false), /会话|当前讨论/)
  assert.equal(summary('session', { id: '123456789' }), '会话 · 12345678')
  assert.equal(compatible(pin, { ...pin, direction: 'in', type: 'agent' }), false)
  assert.equal(compatible(pin, { ...pin, direction: 'in' }), true)
})
