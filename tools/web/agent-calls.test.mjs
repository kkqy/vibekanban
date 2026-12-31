import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { timeline } = await import('../../web/modules/agent-calls.js')
const { reviewLines, workspacePanel } = await import('../../web/modules/workspace.js')

test('分段消息与最终回复合并，重复渲染不会修改已读事件', () => {
  const raw = '{"status":"completed","summary":"<已完成>","outputs":null}'
  const rows = [
    ['round_started', { reason: 'start', text: '检查改动' }],
    ['session', { available: true }],
    ['message', { id: 'a', text: raw.slice(0, 12) }],
    ['message', { id: 'a', text: raw.slice(12) }],
    ['quota', { usedPercent: 32 }],
    ['reply', { text: raw }],
  ].map(([kind, payload], id) => ({ kind, payload, id, round: 1, createdAt: '2026-12-31T00:00:00Z' }))
  const html = timeline(rows)
  assert.equal(timeline(rows), html)
  assert.equal(html.match(/&lt;已完成&gt;/g).length, 1)
  assert.doesNotMatch(html, /<已完成>|"summary"|event-session/)
  assert.match(html, /剩余 68%/)
  const output = JSON.stringify({ status: 'completed', reason: '', summary: '', outputs: { result: '导出订单' } })
  const named = timeline([{ ...rows.at(-1), payload: { text: output } }])
  assert.equal(named.match(/导出订单/g).length, 1)
  assert.doesNotMatch(named, /"status"|"outputs"/)
})

test('跨轮次的同名消息分开显示，命令折叠并转义，问答只显示一次', () => {
  const events = [
    [1, 'message', { id: 'a', text: '读取需求' }],
    [1, 'tool', { tool: 'command_execution', status: 'completed', target: 'echo <x>', exitCode: 0 }],
    [
      1,
      'reply',
      { text: JSON.stringify({ status: 'needs_input', summary: '', reason: '范围？', outputs: null }) },
    ],
    [1, 'question', { text: '范围？' }],
    [1, 'answer', { text: '导出全部' }],
    [2, 'round_started', { reason: 'answer', text: '用户回答：导出全部' }],
    [2, 'message', { id: 'a', text: '执行导出' }],
  ].map(([round, kind, payload], id) => ({ kind, round, payload, id, createdAt: '2026-12-31T00:00:00Z' }))
  const html = timeline(events)
  assert.match(html, /<details><summary>echo &lt;x&gt;.*退出码 0/s)
  assert.equal(html.match(/范围？/g).length, 1)
  assert.equal(html.match(/导出全部/g).length, 1)
  assert.match(html, /第 2 轮 · 继续会话.*执行导出/s)
})

test('验收意见引用正确文件和新旧行号，非验收模式只读', () => {
  const patch =
    'diff --git a/订单.txt b/订单.txt\n--- a/订单.txt\n+++ b/订单.txt\n@@ -6,2 +6,3 @@\n 标题\n-<旧>\n+新\n+新增\n@@ -32 +33 @@\n-前\n+后\ndiff --git a/a b/a\n--- a/a\n+++ /dev/null\n@@ -1 +0,0 @@\n-删除'
  const html = reviewLines(patch, true)
  for (const location of ['订单.txt:原7', '订单.txt:7', '订单.txt:8', '订单.txt:原32', '订单.txt:33', 'a:原1'])
    assert.ok(html.includes('data-location="' + location + '"'))
  assert.doesNotMatch(html, /<旧>/)
  const panel = workspacePanel({
    branch: '任务分支',
    target: '开发',
    diff: patch,
    report: '审查通过',
    tests: '测试成功',
    files: ['订单.txt', 'a'],
  })
  assert.match(panel, /测试成功.*审查通过.*改动文件（2）/s)
  assert.doesNotMatch(panel, /data-location/)
})

test('时间线补读新消息时保留阅读位置和展开的运行日志', async (t) => {
  const { state } = await import('../../web/ui.js')
  const { render } = await import('../../web/modules/agent-calls.js')
  state.id = '42'
  globalThis.location = { hash: '#agent-calls/42' }
  t.after(() => delete globalThis.location)
  const call = { stepId: 42, status: 'running', tasks: [], detail: { logs: [{ message: '已启动' }] } }
  let id = 0
  t.mock.method(globalThis, 'fetch', async (url) => {
    if (!url.includes('/events')) return Response.json(call)
    assert.ok(url.endsWith('?after=' + id))
    const item = { id: ++id, kind: 'message', round: 1, payload: { text: '新消息' } }
    return Response.json({ items: [item], nextAfter: id, hasMore: false })
  })
  const latest = { hidden: true }
  let feed, logs
  const main = {
    querySelectorAll: () => [],
    querySelector: (selector) => {
      if (selector === '.agent-events') return feed
      if (selector.includes('details')) return !selector.includes('[open]') || logs.open ? logs : null
      return latest
    },
    set innerHTML(html) {
      if (feed) feed.scrollTop = 0
      feed = { scrollTop: 0, scrollHeight: 900, clientHeight: 300 }
      logs = {
        open: false,
        setAttribute(key) {
          this[key] = true
        },
      }
    },
  }
  await render(main, true)
  feed.scrollTop = 170
  logs.open = true
  await render(main, false)
  assert.equal(feed.scrollTop, 170)
  assert.equal(logs.open, true)
  assert.equal(latest.hidden, false)
})

test('客户端详情来回切换仍显示先前上报的额度', async (t) => {
  const { state } = await import('../../web/ui.js')
  const { render } = await import('../../web/modules/agent.js')
  const providers = ['codex', 'claude'].map((id) => ({ id, name: id, launches: { items: [] } }))
  Object.assign(state, { page: 'agents', id: 'clients', style: 'a', data: { extensions: [] }, providers })
  const detail = {}
  const results = {
    querySelector: (key) => (key === '.manage-detail' ? detail : { dataset: {}, setAttribute() {} }),
  }
  globalThis.document = {
    querySelectorAll: () => [],
    querySelector: (key) => (key === '#manage-results' ? results : null),
  }
  t.after(() => delete globalThis.document)
  t.mock.method(globalThis, 'fetch', async () =>
    Response.json([{ provider: 'codex', stepId: 42, usedPercent: 35 }])
  )
  await render({ querySelectorAll: () => [] }, true)
  for (const id of ['claude', 'codex']) {
    const row = { dataset: { inspect: id }, getAttribute: () => 'false', setAttribute() {} }
    results.onclick({ target: { closest: () => row } })
    if (id === 'claude') assert.match(detail.innerHTML, /可用额度未上报/)
    else assert.match(detail.innerHTML, /#agent-calls\/42.*剩余 65%/s)
  }
})
