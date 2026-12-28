import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { state } = await import('../../web/ui.js')
const { agentSelection, agentModels, supplierOptions } = await import('../../web/fields.js')
const { clientRoute, routeLabel } = await import('../../web/supplier-forms.js')

test('原生优先，转接方向由客户端指向供应商主要协议', () => {
  const codex = { id: 'codex', protocols: ['responses'] }
  const direct = clientRoute(codex, ['openai', 'responses'])
  assert.deepEqual(direct, { protocol: 'responses' })
  assert.equal(routeLabel(direct), '原生直连 · Responses')
  const relay = clientRoute(codex, ['anthropic', 'gemini'])
  assert.equal(routeLabel(relay), '按次转接 · Responses → Messages')
  state.suppliers = [{ id: 'gateway', name: '网关', clients: { codex: relay } }]
  assert.match(supplierOptions('codex'), /网关 · 按次转接/)
  const value = { provider: 'codex', supplierId: 'gateway' }
  assert.equal(agentSelection(value).needsModel, true)
  assert.equal(agentSelection({ ...value, model: 'model' }).needsModel, false)
  const openCode = { id: 'opencode' }
  assert.deepEqual(clientRoute(openCode, ['openai', 'gemini'], ''), { protocol: 'openai' })
  assert.deepEqual(clientRoute(openCode, ['openai', 'gemini'], 'gemini'), { protocol: 'gemini' })
})

test('代理模型候选可以共享，客户端例外只影响本客户端的默认值', () => {
  state.providers = [{
    id: 'codex',
    defaultSupplierId: 'team',
    launches: { items: [{ id: 'work', model: 'launch' }] },
  }]
  state.suppliers = [
    { id: 'team', name: '团队', clients: { codex: { models: ['code'] } }, catalog: [{ id: 'general' }, { id: 'code', contextWindow: 8000 }] },
    { id: 'local', name: '本机', clients: { codex: { models: [] }, claude: { models: ['review'] } }, catalog: [{ id: 'review' }] },
    { id: 'other', name: '仅 Claude', clients: { claude: { models: [] } } },
  ]

  const choose = (value) => agentSelection({ provider: 'codex', ...value })
  const models = agentModels(choose({ launchId: 'work' }))
  assert.deepEqual([...models.keys()], ['launch', 'code', 'general'])
  assert.equal(models.get('code').contextWindow, 8000)
  assert.equal(choose().model, 'code')
  assert.equal(choose({ launchId: 'work' }).model, 'launch')
  assert.equal(choose({ launchId: 'work', model: 'explicit' }).model, 'explicit')
  assert.equal(agentModels(choose({ supplierId: 'native' })).size, 0)
  assert.doesNotMatch(supplierOptions('codex'), /仅 Claude/)

  state.providers[0].defaultSupplierId = 'local'
  assert.deepEqual([...agentModels(choose()).keys()], ['review'])
  assert.equal(choose().model, undefined)
  assert.equal(choose({ supplierId: 'team' }).model, 'code')
})
