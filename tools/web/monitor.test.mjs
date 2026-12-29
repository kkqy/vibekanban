import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { state } = await import('../../web/ui.js')
const { historyPage } = await import('../../web/pages.js')
const { monitorContent, monitorRoute } = await import('../../web/monitor.js')

const data = {
  counts: { running: 1, queued: 2, waiting: 0, blocked: 52, failed: 1 },
  total: 52, offset: 0, limit: 50, usage: [], steps: [],
}

test('监控默认展示所有项目，状态切换返回首页，翻页保留筛选', () => {
  state.page = 'monitor'
  state.projects = [{ id: 'a', name: '订单' }]
  state.project = state.projects[0]
  state.query = new URLSearchParams()
  assert.equal(monitorRoute('', ''), 'monitor')
  assert.match(historyPage(), /所有项目.*#monitor" aria-current="page"/s)
  const query = new URLSearchParams({ projectId: 'a', state: 'blocked' })
  const html = monitorContent(query, { ...data, steps: [{
    runId: 'b', stepId: 125, label: '写入文件', state: 'blocked',
    projectName: '订单', blueprintName: '质量检查', version: 1, reason: '任务 <受阻>', at: '2026-12-28T00:00:00Z',
  }] })
  assert.match(html, /#run\/b\/125/)
  assert.match(html, /任务 &lt;受阻&gt;/)
  assert.match(html, /#monitor\?projectId=a&amp;state=blocked&amp;offset=50/)
  const last = monitorContent(query, { ...data, offset: 50 })
  assert.match(last, /#monitor\?projectId=a&amp;state=failed"/)
  assert.match(last, /pagination[^#]+#monitor\?projectId=a&amp;state=blocked"[^#]+上一页/)
  assert.doesNotMatch(last, /下一页/)
})

test('客户端实际调用数包含自动修正，部分上报、零词元和未上报分别显示', () => {
  const usage = [
    { provider: 'codex', calls: 3, durationMs: 125010, usageCalls: 2, totalTokens: 3000 },
    { provider: 'claude', calls: 1, durationMs: 150, usageCalls: 1, totalTokens: 0 },
    { provider: 'gemini', calls: 1, durationMs: 1300, usageCalls: 0 },
  ]
  const html = monitorContent(new URLSearchParams(), { ...data, usage })
  assert.match(html, /3 次调用.*2 分 5 秒.*3,000.*2 \/ 3/s)
  assert.match(html, /150 毫秒.*已报词元<\/dt><dd>0<\/dd>.*1 \/ 1/s)
  assert.match(html, /1.3 秒.*未上报.*0 \/ 1/s)
})
