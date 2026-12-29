import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { cardLayout, nodeShape } = await import('../../web/blueprint/cards.js')

const state = { view: { links: new Map() }, issues: [] }

test('执行分支在标题内连续排列，成功、取消和失败均有标签，数据从同一行开始', () => {
  const node = {
    id: 'ask',
    name: '请求输入',
    kind: 'ui.input',
    category: 'action',
    at: [0, 0],
    ports: [
      { id: 'in', name: '执行', direction: 'in', kind: 'exec' },
      { id: 'next', name: '成功', direction: 'out', kind: 'exec' },
      { id: 'cancel', name: '取消', direction: 'out', kind: 'exec' },
      { id: 'prompt', name: '提示语', direction: 'in', kind: 'data', type: 'text' },
      { id: 'reply', name: '回答', direction: 'out', kind: 'data', type: 'text' },
      { id: 'fail', name: '失败', direction: 'out', kind: 'exec' },
      { id: 'error', name: '错误信息', direction: 'out', kind: 'data', type: 'text' },
    ],
  }
  const { pins, width, headHeight, height } = cardLayout(node)
  const at = Object.fromEntries(pins.map(({ pin, x, y }) => [pin.id, [x, y]]))
  assert.deepEqual(at.in, [0, headHeight / 2])
  assert.deepEqual(at.next, [width, 18])
  assert.deepEqual(at.cancel, [width, 46])
  assert.deepEqual(at.fail, [width, 74])
  assert.ok(at.fail[1] < headHeight)
  assert.deepEqual(at.prompt, [0, headHeight + 26])
  assert.deepEqual(at.reply, [width, headHeight + 26])
  assert.deepEqual(at.error, [width, headHeight + 58])
  assert.equal(height, headHeight + 84)

  const shape = nodeShape(state, node)
  const [header, data] = shape.attrs.content.html.split('<div class="bp-ports">')
  assert.match(header, />成功<.*>取消<.*>失败</s)
  for (const id of ['next', 'cancel', 'fail']) {
    const output = shape.ports.items.find((p) => p.id === 'out:' + id)
    assert.ok(header.includes('--wire:' + output.attrs.mark.stroke + '"'))
  }
  assert.doesNotMatch(header, />执行<|>回答</)
  assert.doesNotMatch(data, />成功<|>取消<|>失败</)
  assert.match(data, />回答<.*>错误信息</s)
})

test('汇合按入口数量标注，单个执行出口仅显示箭头', () => {
  const node = {
    id: 'join',
    name: '汇合',
    kind: 'join',
    category: 'action',
    at: [0, 0],
    ports: [
      { id: 'in0', name: '输入 1', direction: 'in', kind: 'exec' },
      { id: 'in1', name: '输入 2', direction: 'in', kind: 'exec' },
      { id: 'next', name: '继续', direction: 'out', kind: 'exec' },
    ],
  }
  const shape = nodeShape(state, node)
  assert.match(shape.attrs.content.html, />输入 1<.*>输入 2</s)
  assert.doesNotMatch(shape.attrs.content.html, /继续|bp-ports/)
  const output = shape.ports.items.find((p) => p.id === 'out:next')
  assert.deepEqual(output.args, { x: shape.width, y: shape.height / 2 })

  const step = { nodeId: 'join', phase: 'waiting' }
  node.steps = [step]
  const run = { ...state, readonly: true }
  assert.match(nodeShape(run, node).attrs.content.html, /待汇合/)
  step.phase = 'succeeded'
  step.finishedAt = '2026-12-27T06:20:00Z'
  const done = nodeShape(run, node).attrs.content
  assert.equal(done['data-state'], 'done')
  assert.doesNotMatch(done.html, /已完成|bp-status/)
})

test('数组连线使用方形端口，输入断线后还原空列表默认值', () => {
  const items = {
    id: 'items',
    name: '候选项',
    direction: 'in',
    kind: 'data',
    type: 'text[]',
    rule: { default: [] },
  }
  const n = {
    id: 'choose',
    name: '请求单选',
    kind: 'ui.choose.single',
    category: 'action',
    at: [0, 0],
    ports: [items],
  }
  const origin = {
    id: 'choices',
    name: '导出字段',
    kind: 'constant',
    category: 'constant',
    ports: [{ id: 'value', name: '值', kind: 'data', direction: 'out', type: 'text[]' }],
  }
  const { width, height, pins } = cardLayout(origin)
  assert.equal(pins[0].x, width)
  assert.equal(pins[0].y, height / 2)

  const links = new Map([['in:items', { from: ['choices', 'out:value'] }]])
  const view = { nodes: new Map([['choices', origin]]), links: new Map([['choose', links]]) }
  const state = { view, issues: [] }
  const linked = nodeShape(state, n)
  assert.equal(linked.ports.items[0].markup.find((m) => m.selector === 'mark').tagName, 'rect')
  const html = linked.attrs.content.html
  assert.match(html, /title="[^"]*来自 导出字段"/)
  assert.match(html, /data-do="locate" data-id="choices"><span>候选项<\/span>/)
  assert.doesNotMatch(html, /bp-chip|>导出字段<|0 项/)

  const group = {
    ...state,
    inside: true,
    readonly: true,
    view: { nodes: new Map(), links: new Map() },
    layout: { choices: { ...origin, ports: [{ ...origin.ports[0], id: 'after', name: '变更后' }] } },
    g: { edges: [{ kind: 'data', from: ['choices', 'after'], to: ['choose', 'items'] }] },
  }
  const inside = nodeShape(group, n).attrs.content.html
  assert.match(inside, /aria-label="[^"]*来自 导出字段的变更后"/)
  assert.match(inside, /data-do="locate" data-id="choices"/)
  assert.doesNotMatch(inside.replace(/<[^>]+>/g, ''), /导出字段|变更后/)
  assert.doesNotMatch(inside, /bp-chip|disabled/)

  links.clear()
  const detached = nodeShape(state, n)
  assert.doesNotMatch(detached.attrs.content.html, /来自 导出字段|data-do="locate"/)
  assert.match(detached.attrs.content.html, /data-do="rule"/)
  assert.match(detached.attrs.content.html, /0 项/)
  assert.deepEqual(items.rule.default, [])
})

test('未连接的会话提供选择连线入口，输入和输出同名但锚点独立', () => {
  const node = {
    id: 'resume', name: '继续会话', kind: 'session.continue', category: 'action', at: [0, 0],
    ports: [
      { id: 'in', name: '执行', direction: 'in', kind: 'exec' },
      { id: 'next', name: '成功', direction: 'out', kind: 'exec' },
      { id: 'fail', name: '失败', direction: 'out', kind: 'exec' },
      { id: 'session', name: '会话', direction: 'in', kind: 'data', type: 'session', required: true, rule: { optional: true } },
      { id: 'session', name: '会话', direction: 'out', kind: 'data', type: 'session' },
    ],
  }
  const shape = nodeShape(state, node)
  const html = shape.attrs.content.html
  assert.match(html, /data-do="link".*data-pin="in:session"/)
  assert.match(html, /运行时需要值，由连线提供/)
  assert.doesNotMatch(html, /可省略|data-do="rule"/)
  const readonly = nodeShape({ ...state, readonly: true }, node).attrs.content.html
  assert.doesNotMatch(readonly, /data-do="link"|data-do="rule"/)
  assert.match(readonly, /disabled>未连接<\/button>/)
  const ports = shape.ports.items.filter((p) => p.id.endsWith(':session'))
  assert.equal(ports.length, 2)
  assert.deepEqual(ports.map((p) => p.args.x), [0, shape.width])
})

test('可选输入用加号设置默认值，实际文本“可省略”仍按原值显示', () => {
  const pin = { id: 'prompt', name: '提示语', direction: 'in', kind: 'data', type: 'text', rule: { optional: true } }
  const node = {
    id: 'ask', name: '请求输入', kind: 'ui.input', category: 'action', at: [0, 0], ports: [pin],
  }
  const editable = nodeShape(state, node).attrs.content.html
  assert.match(editable, /title="提示语 文本，可选，点击设置默认值"/)
  assert.match(editable, /aria-label="提示语 文本，可选，点击设置默认值"/)
  assert.match(editable, /data-do="rule" data-mode="default"[^>]+data-pin="in:prompt"><svg/)
  assert.doesNotMatch(editable, /可省略/)
  const readonly = nodeShape({ ...state, readonly: true }, node).attrs.content.html
  assert.match(readonly, /可选，未设置默认值" disabled><svg/)
  assert.doesNotMatch(readonly, /点击设置默认值|data-do="rule"/)

  pin.rule = { default: '可省略' }
  const literal = nodeShape(state, node).attrs.content.html
  assert.match(literal, /data-do="rule" data-id="ask" data-pin="in:prompt">可省略<\/button>/)
  assert.doesNotMatch(literal, /bp-chip unset/)

  const origin = { id: 'text', name: '问题', ports: [{ id: 'value', name: '值', direction: 'out' }] }
  const links = new Map([['in:prompt', { from: ['text', 'out:value'] }]])
  const view = { nodes: new Map([['text', origin]]), links: new Map([['ask', links]]) }
  const wired = nodeShape({ ...state, view }, node).attrs.content.html
  assert.match(wired, /来自 问题" data-do="locate" data-id="text"/)
  assert.doesNotMatch(wired, /bp-chip|可省略/)
  links.clear()
  assert.equal(nodeShape({ ...state, view }, node).attrs.content.html, literal)
  const replay = nodeShape({ ...state, view, readonly: true }, node).attrs.content.html
  assert.match(replay, /disabled>可省略<\/button>/)
  assert.doesNotMatch(replay, /data-do="rule"/)
})

test('无默认值的必需输入不提示可选，显式的假仍然是默认值', () => {
  const pin = {
    id: 'condition', name: '条件', direction: 'in', kind: 'data', type: 'bool',
    rule: { optional: true }, required: true,
  }
  const node = { id: 'if', name: '判断', kind: 'branch', category: 'action', at: [0, 0], ports: [pin] }
  const html = nodeShape(state, node).attrs.content.html
  assert.match(html, /bp-chip unset required.*运行时需要值，点击设置默认值.*data-mode="default"/)
  assert.doesNotMatch(html, /可选|可省略/)
  pin.rule = { default: false }
  const filled = nodeShape(state, node).attrs.content.html
  assert.match(filled, /默认值 假.*>假<\/button>/)
  assert.doesNotMatch(filled, /bp-chip unset|data-mode="default"/)
})

test('高级引脚折叠时保留空列表和组合外连线，拖线菜单与卡片的落点一致', () => {
  const pin = (id, type, name) => ({
    id, type, name, direction: 'in', kind: 'data', advanced: true, rule: { optional: true },
  })
  const timeout = pin('timeout', 'int', '超时秒数')
  const node = {
    id: 'call', name: '调用 Agent', kind: 'agent.call', category: 'action', at: [60, 30],
    ports: [
      pin('model', 'text', '模型'),
      { ...pin('skillIds', 'text[]', '技能'), rule: { default: [] } },
      pin('directory', 'text', '工作目录'),
      timeout,
    ],
  }
  const run = {
    ...state, readonly: true, inside: 'pair', expandedPins: new Set(),
    layout: { limit: { name: '时限', ports: [{ id: 'value', name: '值', direction: 'out' }] } },
    view: { nodes: new Map(), links: new Map() },
    g: { edges: [{ kind: 'data', from: ['limit', 'value'], to: ['call', 'timeout'] }] },
  }
  const before = structuredClone(node)
  const collapsed = nodeShape(run, node)
  assert.deepEqual(collapsed.ports.items.map((p) => p.id), ['in:skillIds', 'in:timeout'])
  assert.match(collapsed.attrs.content.html, /0 项.*来自 时限.*aria-expanded="false".*更多参数/s)
  const target = cardLayout(node, { connected: (p) => p === timeout }).pins.find((r) => r.pin === timeout)
  assert.deepEqual(collapsed.ports.items[1].args, { x: target.x, y: target.y })
  run.expandedPins.add(node.id)
  const expanded = nodeShape(run, node)
  assert.equal(expanded.height - collapsed.height, 2 * 32)
  assert.equal(expanded.ports.items.length, 4)
  assert.match(expanded.attrs.content.html, /继承代理.*aria-expanded="true".*收起/s)
  assert.deepEqual(node, before)
})

test('编辑文档未覆盖原版本时沿用传入文档版本，指定版本后直接显示', () => {
  const version = {
    id: 'baseVersion', type: 'int', name: '原版本', direction: 'in', kind: 'data',
    advanced: true, rule: { optional: true },
  }
  const node = { id: 'edit', name: '编辑文档', kind: 'document.edit', category: 'action', at: [0, 0], ports: [version] }
  const show = nodeShape({ ...state, expandedPins: new Set(['edit']) }, node)
  assert.match(show.attrs.content.html, /未收到值时用文档版本/)
  version.rule = { default: 3 }
  const fixed = nodeShape(state, node)
  assert.match(fixed.attrs.content.html, /默认值 3/)
  assert.doesNotMatch(fixed.attrs.content.html, /更多参数|用文档版本/)
})

test('数组卡片按当前目录中的字段名称标出比较依据和方向', () => {
  const catalog = { types: [{ id: 'issue', kind: 'struct', fields: [
    { id: 'number', name: '编号', type: 'int' }, { id: 'title', name: '标题', type: 'text' },
  ] }] }
  const card = (kind, key, descending) => nodeShape({ ...state, catalog }, {
    id: 'array', name: kind, kind, category: 'function', at: [0, 0], ports: [],
    config: { itemType: 'struct:issue', path: [key], descending },
  }).attrs.content.html
  assert.match(card('array.sort', 'number'), /按编号升序/)
  assert.match(card('array.sort', 'title', true), /按标题降序/)
  assert.match(card('array.unique', 'number'), /按编号去重/)
  assert.match(card('array.project', 'title'), /提取标题/)
  assert.match(card('array.intersect', 'number'), /按编号求交集/)
  assert.match(card('array.diff', 'title'), /按标题求差集/)
})
