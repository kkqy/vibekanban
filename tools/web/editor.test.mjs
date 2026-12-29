import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { state } = await import('../../web/ui.js')
const { taskEditor } = await import('../../web/forms.js')
const { normalize, repeatedOperations } = await import('../../web/blueprint/document.js')
const { graphChanges } = await import('../../web/blueprint/versions.js')

test('任务表单保留打开时的项目和字段，编辑时只发修改项', async (t) => {
  const requests = []
  const form = { querySelector: () => ({}), values: {} }
  const modal = { showModal() {} }
  const toast = { setAttribute() {} }
  const controls = { '#modal': modal, '#modal form': form, '#toast': toast }
  globalThis.document = { querySelector: (key) => controls[key], body: { append() {} } }
  globalThis.window = { dispatchEvent() {} }
  t.mock.method(globalThis, 'setTimeout', () => 0)
  t.mock.method(globalThis, 'FormData', function (form) { return new Map(Object.entries(form.values)) })
  t.mock.method(globalThis, 'fetch', async (path, { method, body }) => {
    requests.push([path, method, JSON.parse(body)])
    return Response.json({})
  })
  state.project = { id: 'a', name: '原项目' }
  taskEditor(null)
  state.project = { id: 'b', name: '新项目' }
  state.search = '保留搜索'
  form.values = { title: '任务', content: '说明', status: 'todo' }
  await form.onsubmit({ preventDefault() {} })
  assert.deepEqual(requests[0], ['/api/v1/projects/a/tasks', 'POST', form.values])
  assert.equal(state.search, '保留搜索')

  const task = { id: 42, projectId: 'a', ...form.values }
  taskEditor(task)
  await form.onsubmit({ preventDefault() {} })
  assert.equal(requests.length, 1)
  task.status = 'doing'
  form.values.content = ''
  await form.onsubmit({ preventDefault() {} })
  assert.deepEqual(requests[1], ['/api/v1/tasks/42', 'PATCH', { content: '' }])
})

test('蓝图对比按标识跟踪改名和属性，连线使用两端名称', () => {
  const before = {
    g: normalize({ nodes: [{ id: 'a', label: '旧标题' }], variables: [{ id: 'v', name: '结果', initial: 0 }] }),
    layout: { a: { name: '旧标题' } },
  }
  const after = {
    g: normalize({
      nodes: [{ id: 'a', label: '<新标题>' }, { id: 'b' }],
      edges: [{ kind: 'exec', from: ['a', 'next'], to: ['b', 'in'] }],
      variables: [{ id: 'v', name: '结果', initial: 1 }],
    }),
    layout: {
      a: { name: '<新标题>', ports: [{ direction: 'out', id: 'next', name: '继续' }] },
      b: { name: '确认', ports: [{ direction: 'in', id: 'in', name: '执行' }] },
    },
  }
  const changes = graphChanges(before, after)
  assert.match(changes, /修改节点「&lt;新标题&gt;」/)
  assert.match(changes, /修改变量「结果」.*初始值/s)
  assert.match(changes, /新增执行线「&lt;新标题&gt;的继续 → 确认的执行」/)
  assert.doesNotMatch(changes, /<新标题>|移除节点/)
  assert.match(graphChanges(after, before), /移除节点「确认」/)
  assert.match(graphChanges(after, after), /相同/)
})

test('只有同时监听和触发同一操作才显示一次循环提醒', () => {
  const catalog = { operations: [{ id: 'a', name: '开始' }, { id: 'b', name: '结束' }] }
  const g = { nodes: [
    { kind: 'event.operation.project', config: { operationId: 'a' } },
    { kind: 'operation.emit.project', config: { operationId: 'b' } },
  ] }
  assert.deepEqual(repeatedOperations(g, catalog), [])
  g.nodes.push(...Array(2).fill({ kind: 'operation.emit.project', config: { operationId: 'a' } }))
  assert.deepEqual(repeatedOperations(g, catalog), ['开始'])
})
