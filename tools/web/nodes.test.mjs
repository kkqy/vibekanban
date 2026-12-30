import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { state } = await import('../../web/ui.js')
const { palette, paletteGroups, paletteIndex, connectionOptions, addNode } = await import('../../web/blueprint/palette.js')
const { findNodes } = await import('../../web/node-search.js')
const { operationChanges, disconnectMissing, properties } = await import('../../web/blueprint/document.js')
const { stepLabel, nodeShape, cardLayout } = await import('../../web/blueprint/cards.js')
const { fixedOptions, routeEditor } = await import('../../web/blueprint/options.js')
const { nodeConfig } = await import('../../web/blueprint/node-config.js')

const choices = (names) => Object.entries(names).map(([value, label]) => ({ value, label }))

function library(...entries) {
  return entries.map(([kind, preset, configSchema = {}], order) => ({
    kind,
    name: '节点 ' + kind,
    configSchema,
    menu: { group: '示例', style: 'function', order, preset },
  }))
}

test('从枚举、对象数组拖线时生成对应的分支、模板参数和可排序字段', () => {
  state.project = { commands: [] }
  state.nodes = library(
    ['switch', { keyType: 'enum:status' }],
    ['array.sort', { itemType: 'task' }],
    ['text.format', { args: [], template: [] }],
    ['operation.emit.task'],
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
  assert.ok(all.some((o) => o.kind === 'operation.emit.task' && o.config.operationId === 'schedule'))
  assert.ok(all.some((o) => o.kind === 'constant' && o.config.type === 'struct:batch[]'))
  assert.deepEqual(state.nodes.find((o) => o.kind === 'array.sort').menu.preset, { itemType: 'task' })
  assert.deepEqual(all.find((o) => o.kind === 'text.format').config.args, [])
})

test('目录决定菜单顺序和初值，事件各自独立，变量和项目内容按需展开', () => {
  state.project = { commands: [{ id: 'build' }], defaultProfileId: 'reviewer' }
  state.catalog = { operations: [], types: [] }
  state.builtins = []
  state.nodes = library(
    ['example', { count: 3 }],
    ['event.task.added'],
    ['event.task.status'],
    ['event.document.created'],
    ['variable.get'],
    ['variable.set'],
    ['project.command'],
    ['agent.profile']
  ).reverse()
  const variables = [{ id: 'a', name: '甲', type: 'text' }, { id: 'b', name: '乙', type: 'bool' }]
  const editor = { g: { variables } }
  const items = palette(editor)
  assert.deepEqual(items[0], {
    kind: 'example', name: '节点 example', group: '示例', style: 'function', config: { count: 3 },
  })
  const events = (list) => list.filter((o) => o.kind.startsWith('event.'))
  assert.deepEqual(events(items).map((o) => [o.kind, o.config]), [
    ['event.task.added', {}], ['event.task.status', {}], ['event.document.created', {}],
  ])
  assert.deepEqual(events(palette(editor, { pin: { type: 'task', direction: 'in' } })), events(items))
  assert.deepEqual(items.filter((o) => o.variableId).map((o) => o.name), ['读取甲', '设置甲', '读取乙', '设置乙'])
  assert.equal(items.find((o) => o.kind === 'project.command').config.commandId, 'build')
  assert.equal(items.find((o) => o.kind === 'agent.profile').config.profileId, 'reviewer')
})

test('节点库按类型和变量折叠，搜索跨过折叠层直接定位可创建的选项', () => {
  state.project = {}
  state.catalog = { operations: [], types: [] }
  state.builtins = [{ kind: 'struct', id: 'task', fields: [
    { id: 'id', name: '编号', type: 'int' },
    { id: 'title', name: '标题', type: 'text' },
  ] }]
  state.nodes = library(
    ['constant'], ['field'], ['variable.get'], ['variable.set'], ['variable.getField'], ['variable.setField'],
    ['join'], ['wait'], ['not'], ['array.filter', { itemType: 'task' }]
  )
  const groups = { constant: '常量', field: '读取属性', variable: '变量' }
  const keywords = { join: ['合流', '等待全部'], wait: ['等待'], not: ['取非'], 'array.filter': ['过滤'] }
  for (const node of state.nodes) {
    node.menu.group = groups[node.kind.split('.')[0]] || '其他'
    node.menu.keywords = keywords[node.kind]
  }
  const g = { variables: [
    { id: 'a', name: '待审核', type: 'task' }, { id: 'b', name: '负责人', type: 'text' },
  ] }
  const items = palette({ g })
  const tree = paletteGroups(items)
  for (const suffix of ['', '[]']) {
    const group = tree.get(suffix ? '数组常量' : '常量')
    assert.deepEqual(group.indices.map(i => items[i].config.type), ['text', 'int', 'bool', 'decimal'].map(t => t + suffix))
    assert.equal([...group.children.values()][0].name, '更多类型')
  }
  const variables = tree.get('变量').children
  assert.equal(variables.size, 2)
  assert.equal(variables.get('var:a').indices.length, 2)
  assert.deepEqual([...variables.get('var:a').children.values()].map(v => v.name), ['读取属性', '设置属性'])
  assert.equal(tree.get('读取属性').children.get('field:task').indices.length, 2)
  assert.deepEqual(palette({ g }, null, 'b').map(o => o.name), ['读取负责人', '设置负责人'])
  const index = paletteIndex(items)
  const first = term => items[findNodes(index, term)[0].i]
  for (const [term, kind] of Object.entries({ 合流: 'join', 等待: 'wait', 取非: 'not', 过滤: 'array.filter' }))
    assert.equal(first(term).kind, kind)
  for (const term of ['任务.标题', '任务标题', ' 标题   任务 '])
    assert.deepEqual(first(term).config, { of: 'task', path: ['title'] })
  assert.deepEqual(first('设置 待审核 标题').config, { variableId: 'a', path: ['title'] })
  assert.equal(first('任务数组常量').config.type, 'task[]')
})

test('任务数组保留目录的编号和标题预设，反向连线按结果类型选择属性', () => {
  state.catalog = { operations: [], types: [] }
  state.builtins = [{ kind: 'struct', id: 'task', fields: [
    { id: 'id', name: '编号', type: 'int' },
    { id: 'projectId', name: '项目编号', type: 'text' },
    { id: 'title', name: '标题', type: 'text' },
    { id: 'status', name: '状态', type: 'enum:status' },
  ] }]
  state.nodes = library(
    ['array.sort', { itemType: 'task', path: ['id'] }],
    ['array.project', { itemType: 'task', path: ['title'] }]
  )
  const paths = (type, direction) => palette({}, type && { pin: { type, direction } }).map(o => o.config.path)
  assert.deepEqual(paths(), [['id'], ['title']])
  assert.deepEqual(paths('task[]', 'out'), [['id'], ['title']])
  assert.deepEqual(paths('text[]', 'in'), [[], ['title']])
  assert.deepEqual(paths('int[]', 'in'), [[], ['id']])
  assert.deepEqual(paths('enum:status[]', 'in'), [[], ['status']])
})

test('项目信息从文本输入反向搜索时命中对应引脚，新建后保留展开及连线', async () => {
  state.nodes = library(['project.info'])
  state.nodes[0].menu.keywords = ['获取项目名称', '获取项目路径', '获取项目说明']
  state.nodes[0].menu.expand = ['name', 'path', 'description'].map(id => ({ id, port: 'value', path: [id] }))
  const g = { nodes: [], edges: [], composites: [] }
  const editor = {
    g, canvas: { toDocument: p => p }, change: fn => fn(g), added() {},
  }
  const tail = { id: 'dest', pin: { kind: 'data', id: 'text', type: 'text', direction: 'in' } }
  const [item] = palette(editor, tail)
  const names = ['项目名称', '项目路径', '项目说明']
  const ports = [{ id: 'value', kind: 'data', type: 'struct:projectInfo', direction: 'out' }]
  item.expand.forEach(({ id }, i) => ports.push({ id, kind: 'data', type: 'text', name: names[i], direction: 'out' }))
  const options = connectionOptions(item, { category: 'function', ports }, tail.pin)
  const [match] = findNodes(paletteIndex(options), '获取项目路径')
  await addNode(editor, options[match.i], [400, 200], tail)
  assert.deepEqual(g.nodes[0].expand, state.nodes[0].menu.expand)
  assert.deepEqual(g.edges[0].from, [g.nodes[0].id, 'path'])
})

test('拖线可以命中折叠的高级参数，其他未接线的参数不占落点高度', () => {
  const source = { kind: 'data', direction: 'out', type: 'int' }
  const timeout = { id: 'timeout', kind: 'data', type: 'int', direction: 'in', advanced: true }
  const node = { category: 'action', ports: [{ ...timeout, id: 'limit' }, timeout] }
  assert.equal(cardLayout(node).pins.length, 0)
  const options = connectionOptions({}, node, source)
  assert.deepEqual(options.map(o => o.join.id), ['limit', 'timeout'])
  const [{ x, y }] = cardLayout(node, { connected: pin => pin === timeout }).pins
  assert.deepEqual(options[1].offset, [x, y])
})

test('新建节点使用目录预设，拖线只改兼容的数值类型和对应的转换端', () => {
  const type = choices({ int: '整数', decimal: '小数' })
  state.nodes = library(
    ['math.abs', { type: 'int' }, { type }],
    ['empty', { type: 'text' }],
    ['convert', { of: 'bool', type: 'text' }]
  )
  const configs = (type, direction = 'out') =>
    palette({}, type && { pin: { type, direction } }).map((o) => o.config)
  assert.deepEqual(configs('decimal'), [
    { type: 'decimal' }, { type: 'text' }, { of: 'decimal', type: 'text' },
  ])
  assert.deepEqual(configs('text[]', 'in'), [
    { type: 'int' }, { type: 'text[]' }, { of: 'bool', type: 'text[]' },
  ])
  assert.deepEqual(configs(), state.nodes.map((n) => n.menu.preset))
})

test('从数组拖线保留对应类型，单个元素连到比较值，下标输出不改变元素类型', () => {
  const preset = { itemType: 'task', path: ['status'], op: 'eq' }
  state.nodes = library(
    ['ui.choose.single', { itemType: 'task' }],
    ['ui.choose.multiple', { itemType: 'task' }],
    ['array.find', preset],
    ['array.findIndex', preset],
    ['array.filter', preset]
  )
  const configs = (type, direction = 'out') => palette({}, { pin: { type, direction } }).map((o) => o.config)
  const items = configs('text[]')
  assert.deepEqual(items.slice(0, 2), [{ itemType: 'text' }, { itemType: 'text' }])
  for (const config of items.slice(2)) assert.deepEqual(config, { itemType: 'text', path: [], op: 'eq' })
  for (const config of configs('task').slice(2)) assert.deepEqual(config.path, [])
  for (const config of configs('task[]').slice(2)) assert.deepEqual(config.path, ['status'])
  const [,, find, index] = configs('int', 'in')
  assert.deepEqual(find, { itemType: 'int', path: [], op: 'eq' })
  assert.deepEqual(index, preset)
})

test('枚举配置只列出成员，多路分支额外显示未提供出口', () => {
  state.catalog = { types: [] }
  state.builtins = [{ kind: 'enum', id: 'status', name: '任务状态', members: [{ name: '未完成' }, { name: '已完成' }] }]
  const rows = { replaceChildren() {} }
  const fields = {
    '.route-rows': rows, '.route-hint': {}, '[name=keyType]': { value: 'enum:status' }, '[data-do=add-route]': {},
  }
  for (const kind of ['pick', 'switch']) {
    routeEditor({ querySelector: (key) => fields[key] }, kind, { keyType: 'enum:status', type: 'text' })
    const names = [...rows.innerHTML.matchAll(/class="choice">([^<]+)</g)].map(m => m[1])
    assert.deepEqual(names, kind === 'pick' ? ['未完成', '已完成'] : ['未完成', '已完成', '未提供'])
  }
})

test('数组比较方式来自当前节点，随比较字段和元素类型更新', (t) => {
  state.catalog = { types: [] }
  state.builtins = [{ kind: 'struct', id: 'task', fields: [
    { id: 'title', name: '标题', type: 'text' },
    { id: 'order', name: '顺序', type: 'int' },
  ] }]
  state.nodes = library(
    ['array.find', {}, { op: choices({ eq: '等于' }) }],
    ['array.filter', {}, { op: choices({ eq: '等于', lt: '小于', starts: '以此开头' }) }]
  )
  const type = { value: 'task' }
  const path = { value: '["title"]', selectedIndex: 1 }
  const op = { value: '' }
  const fields = { '[name=itemType]': type, '[name=path]': path, '[name=op]': op }
  globalThis.document = { createElement: () => ({ querySelector: (key) => fields[key] }) }
  t.after(() => delete globalThis.document)
  const editor = nodeConfig({ kind: 'array.filter', config: { itemType: 'task', path: ['title'], op: 'starts' } })
  assert.match(op.innerHTML, /selected[^>]*>以此开头/)
  path.selectedIndex = 2
  path.value = '["order"]'
  path.onchange()
  assert.match(op.innerHTML, /小于/)
  assert.doesNotMatch(op.innerHTML, /以此开头/)
  op.value = 'lt'
  assert.deepEqual(editor.read(), { itemType: 'task', path: ['order'], op: 'lt' })
  type.value = 'bool'
  path.selectedIndex = 0
  type.onchange()
  assert.doesNotMatch(path.innerHTML, /标题|顺序/)
  assert.doesNotMatch(op.innerHTML, /小于|以此开头/)
})

test('算术节点只提供适用的数值类型', () => {
  state.nodes = library(['math.abs', { type: 'decimal' }, { type: choices({ int: '整数', decimal: '小数' }) }])
  assert.match(fixedOptions('math.abs', 'type', 'decimal'), /整数.*selected[^>]*>小数/)
})

test('独立事件只显示目录提供的筛选项，改名后卡片仍标明事件', (t) => {
  globalThis.document = { createElement: () => ({ querySelectorAll: () => [] }) }
  t.after(() => delete globalThis.document)
  const source = choices({ '': '不限', user: '用户操作' })
  const status = choices({ '': '不限', todo: '未完成', done: '已完成' })
  state.nodes = library(
    ['event.task.added', {}, { source, status }],
    ['event.task.deleted', {}, { source, beforeStatus: status }],
    ['event.task.status', {}, { source, beforeStatus: status, status }],
    ['event.document.created', {}, { source }]
  )
  state.nodes[0].name = '任务添加'
  const fields = (kind) => [...nodeConfig({ kind }).innerHTML.matchAll(/<label [^>]*>([^<]+)</g)].map(m => m[1])
  assert.deepEqual(fields('event.task.added'), ['来源', '初始状态'])
  assert.deepEqual(fields('event.task.deleted'), ['来源', '删除前状态'])
  assert.deepEqual(fields('event.task.status'), ['来源', '变更前状态', '变更后状态'])
  assert.deepEqual(fields('event.document.created'), ['来源'])
  state.builtins = [
    { kind: 'enum', id: 'status', members: [{ value: 'todo', name: '未完成' }, { value: 'done', name: '已完成' }] },
  ]
  const card = (kind, config, label) => nodeShape(
    { issues: [] }, { id: 'n', category: 'event', kind, config, name: label, label, at: [0, 0], ports: [] }
  ).attrs.content.html
  assert.match(card('event.task.added', { status: 'todo' }, '接收需求'), />接收需求<.*>任务添加 初始状态 未完成</s)
  assert.match(card('event.task.deleted', { beforeStatus: 'done' }), />删除前状态 已完成</)
  assert.match(card('event.task.status', { beforeStatus: 'done', status: 'todo' }), />从已完成 至未完成</)
})

test('文档操作只出现在文档入口，文档变量可直接读属性但不能写属性', () => {
  state.nodes = library(
    ['event.operation.project'], ['operation.emit.task'], ['event.operation.document'], ['operation.emit.document'],
    ['variable.get'], ['variable.getField'], ['variable.set'], ['variable.setField'],
    ['constant'], ['field'], ['struct.make']
  )
  state.builtins = [{ kind: 'struct', id: 'document', fields: [{ id: 'title', type: 'text', name: '标题' }] }]
  state.catalog = { operations: [{ id: 'edit', name: '修订', target: 'document' }], types: [] }
  state.documents = [{ id: 'doc', title: '需求' }]
  const list = palette({ g: { variables: [{ id: 'doc', name: '当前文档', type: 'document' }] } })
  assert.deepEqual(list.filter(o => o.config.operationId).map(o => [o.kind, o.name]), [
    ['event.operation.document', '修订'], ['operation.emit.document', '触发文档操作 修订'],
  ])
  assert.deepEqual(list.filter(o => o.variableId).map(o => [o.kind, o.config.path]), [
    ['variable.get', undefined], ['variable.set', undefined], ['variable.getField', ['title']],
  ])
  assert.deepEqual(list.find(o => o.kind === 'constant' && o.config.type === 'document').config.value, state.documents[0])
  assert.ok(list.some(o => o.kind === 'field' && o.config.of === 'document' && o.name === '文档.标题'))
  assert.ok(!list.some(o => o.config.type === 'struct:document' || o.kind === 'struct.make' && o.config.type === 'document'))
  assert.deepEqual(properties('document', true), [])
})

test('返回节点按操作创建，产物只能从连线取得，更新输出时保留执行线', () => {
  const op = {
    id: 'export', name: '导出', target: 'project',
    outputs: [{ id: 'file', key: 'report', name: '报告', type: 'artifact' }],
  }
  state.catalog = { operations: [op], types: [] }
  state.builtins = [{ kind: 'struct', id: 'artifact', fields: [{ id: 'name', name: '文件名', type: 'text' }] }]
  state.nodes = library(['call.return'], ['field'], ['constant'], ['struct.make'], ['convert'], ['ui.input'])
  const list = palette({}, { pin: { type: 'artifact', direction: 'out' } })
  const item = list.find(o => o.kind === 'call.return')
  assert.deepEqual(item.config, { operationId: 'export' })
  assert.ok(list.some(o => o.kind === 'field' && o.config.of === 'artifact'))
  assert.ok(!list.some(o => ['constant', 'convert', 'ui.input'].includes(o.kind) || o.config.type === 'artifact'))
  assert.deepEqual(properties('artifact', true), [])
  const graph = {
    nodes: [{ id: 'done', ...item }],
    edges: [
      { kind: 'exec', from: ['publish', 'next'], to: ['done', 'in'] },
      { kind: 'data', from: ['publish', 'artifact'], to: ['done', 'file'] },
    ],
    composites: [],
  }
  const changes = operationChanges(graph, state.catalog, { operations: [{ ...op, outputs: [] }] })
  assert.deepEqual(changes[0].missing, op.outputs)
  disconnectMissing(graph, changes)
  assert.deepEqual(graph.edges.map(e => e.kind), ['exec'])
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
        kind: 'event.operation.project',
        config: { operationId: 'op' },
        expand: [{ id: 'title', port: 'card', path: ['title'] }],
      },
      {
        id: 'emit',
        kind: 'operation.emit.project',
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
