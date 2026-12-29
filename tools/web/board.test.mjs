import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null, setItem() {} }, configurable: true })
const { state } = await import('../../web/ui.js')
const { renderBoard, renderTasks, workActions } = await import('../../web/board.js')
const { renderDetail } = await import('../../web/detail.js')
const { requestsPage, renderHistory } = await import('../../web/pages.js')

const at = '2026-12-28T00:00:00Z'
const run = { id: 'x', blueprintId: 'workflow', status: 'waiting', version: 2, taskIds: [28], createdAt: at }
const task = (id, status, title) => ({ id, status, title, updatedAt: at, content: '项目内容 ' + id })
const request = { id: 'q', projectId: 'p', kind: 'choice', taskIds: [28], runId: 'x', stepId: 72, prompt: '确认 <数量>', createdAt: at }
const elements = {}
globalThis.document = { querySelector: (key) => elements[key] ??= {} }
test.beforeEach(() => {
  Object.assign(state, {
    project: { id: 'p', name: '当前项目' }, page: 'board', search: '', archived: false, view: 'board',
    catalog: { operations: [], types: [] },
    focusTaskId: undefined, query: new URLSearchParams(), style: 'a',
    cards: [
      { task: task(17, 'todo', '计划'), requestIds: [], activeRuns: [] },
      { task: task(28, 'doing', '开发'), requestIds: ['q'], activeRuns: [run] },
      { task: { ...task(39, 'done', '旧任务'), archivedAt: at }, requestIds: [], activeRuns: [] },
    ],
    requests: [request, { ...request, projectId: 'other', prompt: '外部请求', id: 'z' }],
    blueprints: [{ id: 'workflow', name: '审批', enabled: true }],
    recentRuns: [run],
  })
})

test('五种主视图都能找到待答复任务，搜索兼容原编号，归档仅显示可恢复项', () => {
  for (const style of ['a', 'b', 'c', 'd', 'e']) {
    Object.assign(state, { style, archived: false, search: 'VK-28' })
    renderBoard()
    const html = elements['#tasks'].innerHTML
    assert.match(html, /#task\/28/)
    assert.match(html, /data-do="answer" data-id="q"/)
    assert.match(html, /draggable="true"/)
    assert.doesNotMatch(html, /旧任务|计划|外部请求/)
    assert.equal(elements['#total'].textContent, '1 / 2')
    if (style === 'b') assert.match(html, /最近执行.*#run\/x/s)
    if (style === 'd') assert.match(html, /#run\/x\/72.*确认 &lt;数量&gt;/s)
    if (style === 'e') assert.match(html, /data-do="move-task" data-id="28"/)
    workActions.view({ view: 'list' })
    assert.equal(elements['#search'].value, 'VK-28')
    assert.match(elements['#tasks'].innerHTML, /work-table.*#task\/28/s)
    workActions['archive-view']()
    assert.equal(elements['#search'].value, '')
    assert.match(elements['#tasks'].innerHTML, /旧任务.*data-do="archive" data-id="39"/s)
    assert.doesNotMatch(elements['#tasks'].innerHTML, /draggable="true"|开发/)
    workActions.view({ view: 'board' })
    assert.match(elements['#tasks'].innerHTML, /计划/)
    assert.doesNotMatch(elements['#tasks'].innerHTML, /旧任务/)
  }
})

test('收件箱先打开待答复项，搜索后切换至可见任务，清空结果时不保留预览', () => {
  state.style = 'e'
  renderTasks()
  assert.equal(state.focusTaskId, 28)
  state.search = '项目内容 17'
  renderTasks()
  assert.match(elements['#tasks'].innerHTML, /#task\/17/)
  assert.doesNotMatch(elements['#tasks'].innerHTML, /data-id="28"/)
  state.search = '无匹配项'
  renderTasks()
  assert.doesNotMatch(elements['#tasks'].innerHTML, /work-focus/)
  assert.match(elements['#tasks'].innerHTML, /data-do="clear"/)
})

test('待处理页只展示当前项目的请求和关联任务', () => {
  for (const style of ['a', 'b', 'c', 'd', 'e']) {
    state.style = style
    const html = requestsPage()
    assert.match(html, /确认 &lt;数量&gt;/)
    assert.match(html, /#task\/28/)
    assert.doesNotMatch(html, /外部请求/)
  }
  state.project = null
  assert.match(requestsPage(), /没有待处理的请求/)
})

test('任务未变时抽屉同步操作和蓝图改名，保留阅读位置', async () => {
  state.page = 'task'
  state.id = '28'
  state.catalog.operations = [{ id: 'check', name: '旧操作', target: 'task' }]
  const card = state.cards[1]
  card.task.projectId = state.project.id
  const data = { card, runs: [run], resultCount: 2, documents: [{ id: 'd', title: '说明', version: 1 }] }
  const drawer = elements['#task'] = { showModal() { this.open = true } }
  const refresh = () => renderDetail(state.id, 'overview', data)
  await refresh()
  assert.match(drawer.innerHTML, /成果 2/)
  assert.match(drawer.innerHTML, /#documents\/d\?projectId=p/)
  elements['#detail-body'].scrollTop = 125
  state.catalog.operations[0].name = '新操作'
  await refresh()
  assert.match(drawer.innerHTML, /新操作/)
  state.blueprints[0].name = '最新审批'
  await refresh()
  assert.match(drawer.innerHTML, /最新审批/)
  assert.equal(elements['#detail-body'].scrollTop, 125)
})

test('执行队列切换预览保留分页及状态筛选，执行和事件链接对应选中记录', async (t) => {
  state.style = 'e'
  state.query = new URLSearchParams({ status: 'waiting', projectId: 'other' })
  const second = { ...run, id: 'y', eventId: 'new', taskIds: [17] }
  t.mock.method(globalThis, 'fetch', async (url) => {
    assert.equal(url, '/api/v1/runs?status=waiting&projectId=p')
    return Response.json({ items: [{ ...run, eventId: 'old' }, second], nextCursor: 'next' })
  })
  await renderHistory()
  assert.match(elements['#history'].innerHTML, /#run\/x.*status=waiting.*cursor=next/s)
  const item = { setAttribute() {} }
  elements['.record-pick[aria-pressed=true]'] = item
  workActions['pick-record']({ id: second.id }, item)
  assert.match(elements['.record-preview'].innerHTML, /#task\/17.*#run\/y.*#event\/new/s)
})
