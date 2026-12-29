import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { setupReplay } = await import('../../web/blueprint/replay.js')

const step = (id) => ({ id, nodeId: 'log', branchId: 'branch', phase: 'succeeded' })

function replay(t, pages) {
  const host = { hidden: true, isConnected: true, scrollTop: 0, querySelector: () => null }
  globalThis.document = { querySelector: (key) => key === '#timeline' ? host : { classList: { contains: () => true } } }
  t.after(() => delete globalThis.document)
  const calls = []
  t.mock.method(globalThis, 'fetch', async (path) => {
    calls.push(Object.fromEntries(new URL(path, 'http://localhost').searchParams))
    return Response.json(await pages.shift())
  })
  const s = {
    id: 'run',
    detail: { stepCount: 300, errorCount: 2 },
    layout: { log: { name: '记录', kind: 'debug.log' } },
    steps: [step(910)],
    focus(id, visit) {
      this.visit = visit
    },
    selected(ids, edge, visit) {
      this.ids = ids
      this.visit = visit
    },
  }
  return { host, calls, s, ...setupReplay(s) }
}

test('时间线收起时不读取，跨页定位后实时追加仍保留旧页和已选步骤', async (t) => {
  const page = { items: [step(43), step(55), step(64)], hasBefore: true, hasAfter: true }
  const { s, host, calls, selected, choose, refresh, actions } = replay(t, [
    page, page, { items: [step(910)], hasBefore: true }, { items: [step(920)], hasBefore: true },
  ])
  await selected()
  assert.equal(calls.length, 0)
  host.hidden = false
  await choose(55)
  assert.equal(s.visit.id, 55)
  host.scrollTop = 140
  await refresh()
  assert.deepEqual(calls, [{ around: '55' }, { after: '42' }])
  assert.match(host.innerHTML, /data-step="55" aria-pressed="true"/)
  assert.equal(host.scrollTop, 140)
  await actions['step-page']({ direction: 'last' })
  assert.equal(s.visit.id, 55)
  s.visit = null
  host.hidden = true
  await refresh()
  assert.equal(calls.length, 3)
  host.hidden = false
  await selected()
  assert.match(host.innerHTML, /data-step="920"/)
})

test('错误筛选与组合的到达记录分别翻页，切换到达记录保留组合选择', async (t) => {
  const failure = { ...step(80), phase: 'failed', error: { nodeId: 'source', message: '除数不能为零' } }
  const { s, calls, actions, arrivals } = replay(t, [
    { items: [failure] },
    { items: [failure, step(93)], hasBefore: true },
    { items: [step(14), step(32)], hasAfter: true },
  ])
  await actions['step-filter']({ filter: 'errors' })
  s.ids = ['pair']
  s.visit = failure
  const slot = { isConnected: true, querySelector: () => ({}) }
  await arrivals({ id: 'pair' }, slot)
  await actions['visit-page']({ direction: 'before' })
  assert.deepEqual(calls, [{ errors: 'true' }, { nodeId: 'pair', around: '80' }, { nodeId: 'pair', before: '80' }])
  assert.deepEqual(s.ids, ['pair'])
  assert.equal(s.visit.id, 32)
})
