import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { findNodes } = await import('../../web/node-search.js')
const { nodeIndex, article } = await import('../../web/node-help.js')
const { taskEvents, documentEvents } = await import('../../web/ui.js')
const docs = Object.assign({}, ...[
  ...['agents', 'command', 'document', 'filesystem', 'git'].map(name => `internal/modules/${name}/help.json`),
  ...['workflows', 'control', 'calls', 'transforms'].map(name => `docs/design/node-help/${name}.json`),
].map(path => JSON.parse(readFileSync(new URL('../../' + path, import.meta.url), 'utf8'))))

function topic(kind, name, group, ports = []) {
  return { ...docs[kind], kind, name, group, category: 'action', ports }
}

test('各事件名称、节点标识和多词查询能命中对应说明，名称优先于正文', () => {
  const events = Object.entries({ ...taskEvents, ...documentEvents })
  const index = nodeIndex([
    topic('session.agent', '获取会话代理', '代理和工具'),
    ...events.map(([key, name]) => topic('event.' + key, name, '事件入口')),
    topic('branch', '判断', '控制流程'),
    topic('equals', '相等', '比较和选择'),
    topic('compare.ne', '不相等', '比较和选择'),
    topic('agent.call', '调用 Agent', '代理和工具'),
    topic('task.session.get', '获取任务会话', '任务管理'),
    topic('session.continue', '继续会话', '代理和工具'),
  ])
  for (const [key, name] of events) {
    assert.equal(findNodes(index, name)[0].kind, 'event.' + key)
    assert.equal(findNodes(index, key)[0].kind, 'event.' + key)
  }
  for (const term of ['AGENT.CALL', '调用agent', '调用代理']) assert.equal(findNodes(index, term)[0].kind, 'agent.call')
  assert.equal(findNodes(index, '等于')[0].kind, 'equals')
  assert.equal(findNodes(index, '不等于')[0].kind, 'compare.ne')
  assert.equal(findNodes(index, ' 会话  复用 ')[0].kind, 'session.continue')
  assert.deepEqual(findNodes(index, '复用 会话', '任务管理').map(e => e.kind), ['task.session.get'])
  assert.deepEqual(findNodes(index, '复用 会话', '事件入口'), [])
})

test('画布查询匹配实际名称和展开属性，所选节点以当前引脚替换示例且不展示自定义输入值', () => {
  const selected = {
    name: '需求<复核>', kind: 'agent.call',
    inputs: { prompt: { default: '私有的提示文本' } },
    ports: [
      { id: 'prompt', name: '提示词', kind: 'data', direction: 'in', type: 'text', rule: { default: '私有的提示文本' } },
      { id: 'answer', name: '审查<结论>', kind: 'data', direction: 'out', type: 'struct:review' },
      { id: 'fail', name: '失败', kind: 'exec', direction: 'out' },
    ],
  }
  const context = {
    catalog: {
      operations: [{ name: '验收范围', target: 'project' }],
      types: [{ id: 'review', name: '审核意见', kind: 'struct', fields: [{ id: 'passed', name: '合格', type: 'bool' }] }],
    },
    variables: [{ name: '本次审核', type: 'struct:review' }],
    nodes: [selected],
    current: selected,
  }
  const index = nodeIndex([
    topic('event.operation.project', '项目操作事件', '事件入口'),
    topic('operation.emit.project', '触发项目操作', '触发操作'),
    topic('agent.call', '调用 Agent', '代理和工具', [{ name: '样例端口', kind: 'data', direction: 'in', type: 'int' }]),
    topic('variable.set', '写入变量', '变量'),
    topic('variable.setField', '写入变量属性', '变量'),
    topic('variable.getField', '读取变量属性', '变量'),
    topic('field', '读取属性', '读取属性'),
    topic('session.continue', '继续会话', '代理和工具'),
    topic('agent.profile', '读取代理配置', '代理和工具'),
    topic('task.session.set', '设置任务会话', '任务管理'),
  ], context)
  assert.equal(findNodes(index, '验收范围')[0].kind, 'event.operation.project')
  assert.equal(findNodes(index, '触发项目操作 验收范围')[0].kind, 'operation.emit.project')
  assert.equal(findNodes(index, '设置本次审核')[0].kind, 'variable.set')
  assert.equal(findNodes(index, '设置本次审核.合格')[0].kind, 'variable.setField')
  assert.equal(findNodes(index, '读取本次审核.合格')[0].kind, 'variable.getField')
  assert.equal(findNodes(index, '审核意见.合格')[0].kind, 'field')
  assert.equal(findNodes(index, '审核意见合格')[0].kind, 'field')
  const [match] = findNodes(index, '需求<复核> 审查<结论> 审核意见')
  assert.equal(match.kind, 'agent.call')
  const html = article(match, index, context.catalog)
  assert.match(html, /当前节点引脚/)
  assert.match(html, /审查&lt;结论&gt;/)
  assert.match(html, /执行出口.*失败/)
  assert.doesNotMatch(html, /样例端口|私有的提示文本/)
  assert.deepEqual(findNodes(index, '私有的提示文本'), [])
})
