import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { state } = await import('../../web/ui.js')
const { palette } = await import('../../web/blueprint/palette.js')
const { operationChanges, disconnectMissing, properties } = await import('../../web/blueprint/document.js')
const { stepLabel } = await import('../../web/blueprint/cards.js')

function library(...entries) {
  return entries.map(([kind, preset], order) => ({
    kind,
    name: '节点 ' + kind,
    menu: { group: '示例', style: 'function', order, preset },
  }))
}

test('从枚举、对象数组拖线时生成对应的分支、模板参数和可排序字段', () => {
  state.project = { commands: [] }
  state.nodes = library(
    ['switch', { keyType: 'enum:status' }],
    ['array.sort', { itemType: 'task' }],
    ['text.format', { args: [], template: [] }],
    ['operation.emit'],
    ['constant']
  )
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
  assert.deepEqual(state.nodes.find((o) => o.kind === 'array.sort').menu.preset, { itemType: 'task' })
  assert.deepEqual(all.find((o) => o.kind === 'text.format').config.args, [])
})

test('目录决定静态菜单顺序和初值，同种节点仍可按事件、变量和项目展开', () => {
  state.project = { commands: [{ id: 'build' }], defaultProfileId: 'reviewer' }
  state.catalog = { operations: [], types: [] }
  state.builtins = []
  state.nodes = library(
    ['example', { count: 3 }],
    ['event.task'],
    ['variable.get'],
    ['variable.set'],
    ['project.command'],
    ['agent.profile']
  ).reverse()
  const variables = [{ id: 'a', name: '甲', type: 'text' }, { id: 'b', name: '乙', type: 'bool' }]
  const items = palette({ g: { variables } })
  assert.deepEqual(items[0], {
    kind: 'example', name: '节点 example', group: '示例', style: 'function', config: { count: 3 },
  })
  const events = items.filter((o) => o.kind === 'event.task')
  assert.equal(new Set(events.map((e) => e.config.event)).size, 6)
  assert.deepEqual(items.filter((o) => o.variableId).map((o) => o.name), ['读取甲', '设置甲', '读取乙', '设置乙'])
  assert.equal(items.find((o) => o.kind === 'project.command').config.commandId, 'build')
  assert.equal(items.find((o) => o.kind === 'agent.profile').config.profileId, 'reviewer')
})

test('文档可用作引用和事件目标，读取属性时不提供构造或逐字段赋值', () => {
  state.nodes = library(['event.document'], ['event.operation'], ['operation.emit'], ['constant'], ['field'], ['struct.make'])
  state.builtins = [{ kind: 'struct', id: 'document', fields: [{ id: 'title', type: 'text', name: '标题' }] }]
  state.catalog = { operations: [{ id: 'edit', name: '修订', target: 'document' }], types: [] }
  state.documents = [{ id: 'doc', title: '需求' }]
  const list = palette({ g: { variables: [] } })
  assert.equal(list.filter(o => o.kind === 'event.document').length, 5)
  assert.ok(list.some(o => o.kind === 'operation.emit' && o.name === '触发文档操作 修订'))
  assert.deepEqual(list.find(o => o.kind === 'constant' && o.config.type === 'document').config.value, state.documents[0])
  assert.ok(list.some(o => o.kind === 'field' && o.config.of === 'document' && o.name === '文档.标题'))
  assert.ok(!list.some(o => o.config.type === 'struct:document' || o.kind === 'struct.make' && o.config.type === 'document'))
  assert.deepEqual(properties('document', true), [])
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

test('代理受阻与等待回答、等待条件、延时、断点和汇合分别标注', () => {
  assert.equal(stepLabel('agent.call', { phase: 'failed', error: { code: 'agent_blocked' } }), '受阻')
  assert.equal(stepLabel('ui.input', { phase: 'waiting', requestId: 'abc' }), '待回答')
  assert.equal(stepLabel('wait', { phase: 'waiting', wakeAt: 12 }), '等待条件')
  assert.equal(stepLabel('delay', { phase: 'waiting', wakeAt: 12 }), '延时中')
  assert.equal(stepLabel('debug.break', { phase: 'waiting', requestId: 'abc' }), '断点暂停')
  assert.equal(stepLabel('join', { phase: 'waiting' }), '待汇合')
})

test('会话连线只提供引用，不能添加会话常量、输入表单或转换节点', async () => {
  const { typeChoices, summary } = await import('../../web/fields.js')
  const { compatible } = await import('../../web/blueprint/document.js')
  state.project = { commands: [] }
  state.nodes = library(
    ['session.continue'], ['session.agent'], ['task.session.get'], ['task.session.set'], ['task.session.remove'],
    ['constant'], ['ui.input'], ['convert']
  )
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
  assert.equal(summary('session', { id: '123456789' }), '会话 12345678')
  assert.equal(compatible(pin, { ...pin, direction: 'in', type: 'agent' }), false)
  assert.equal(compatible(pin, { ...pin, direction: 'in' }), true)
})
