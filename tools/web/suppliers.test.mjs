import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { state } = await import('../../web/ui.js')
const { agentSelection, agentModels, supplierOptions } = await import('../../web/fields.js')
const { clientRoute } = await import('../../web/supplier-forms.js')
const { modelFields, modelSummary, routeLabel } = await import('../../web/model-options.js')
const { callAgent } = await import('../../web/blueprint/config.js')

test('原生优先，转接方向由客户端指向供应商主要协议', () => {
  const codex = { id: 'codex', protocols: ['responses'] }
  const direct = clientRoute(codex, ['openai', 'responses'])
  assert.deepEqual(direct, { protocol: 'responses' })
  assert.equal(routeLabel(direct), '原生直连 Responses')
  const relay = clientRoute(codex, ['anthropic', 'gemini'])
  assert.equal(routeLabel(relay), '按次转接 Responses → Messages')
  state.suppliers = [{ id: 'gateway', name: '网关', clients: { codex: relay } }]
  assert.match(supplierOptions('codex'), /网关（按次转接）/)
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

test('模型选项逐项继承，切换到原生时不再使用供应商和 Gemini 调查模型', () => {
  const launch = { id: 'work', model: 'main', modelOptions: { sonnetModel: 'launch', subagentModel: 'worker' } }
  state.providers = [
    { id: 'claude', defaultSupplierId: 's', launches: { activeId: launch.id, items: [launch] } },
    { id: 'gemini', defaultSupplierId: 's', launches: { items: [] } },
  ]
  state.suppliers = [{ id: 's', clients: {
    claude: { models: ['base'], modelOptions: { haikuModel: 'fast', sonnetModel: 'default', subagentModel: 'other' } },
    gemini: { models: ['flash'], modelOptions: { investigatorModel: 'inherit' } },
  } }]
  const agent = { provider: 'claude', modelOptions: { sonnetModel: '', subagentModel: 'agent', fallbackModel: 'backup' } }
  assert.deepEqual(agentSelection(agent).modelOptions, {
    haikuModel: 'fast', sonnetModel: 'launch', subagentModel: 'agent', fallbackModel: 'backup',
  })
  const fixed = agentSelection({ ...agent, supplierId: 'native', launchId: 'native' })
  assert.equal(fixed.model, undefined)
  assert.deepEqual(fixed.modelOptions, { subagentModel: 'agent', fallbackModel: 'backup' })
  assert.equal(agentSelection({ provider: 'gemini' }).modelOptions.investigatorModel, 'inherit')
  assert.deepEqual(agentSelection({ provider: 'gemini', supplierId: 'native', modelOptions: { investigatorModel: 'flash' } }).modelOptions, {})
  const options = { smallModel: 'lab/mini', reasoningEffort: 'high' }
  assert.equal(modelSummary('opencode', options), '轻量模型 lab/mini')
  const codex = modelFields('codex', { modelOptions: options })
  assert.match(codex, /value="high" selected\s*>高（high）/)
  assert.match(codex, /value="max".*value="ultra"/)
  assert.doesNotMatch(codex, /smallModel|lab\/mini|follow-main-model/)
  assert.match(modelFields('gemini', {}), /name="investigatorModel".*data-do="follow-main-model"/)
})

test('蓝图主模型候选沿用代理引脚绑定，未知连线不误用项目默认值', () => {
  state.project = { defaultProfileId: 'default' }
  state.profiles = [
    { id: 'default', value: { provider: 'codex', model: 'project' } },
    { id: 'custom', value: { provider: 'claude', model: 'other' } },
  ]
  const agent = { id: 'agent', direction: 'in', rule: { default: { resolve: 'projectAgent' } } }
  const source = { id: 'pick', kind: 'agent.profile', config: { profileId: 'custom' } }
  const s = { layout: { call: { ports: [agent] } }, g: { nodes: [source], edges: [] } }
  assert.equal(callAgent(s, 'call').model, 'project')
  s.g.edges.push({ kind: 'data', from: ['pick', 'agent'], to: ['call', 'agent'] })
  assert.equal(callAgent(s, 'call').model, 'other')
  source.kind = 'session.agent'
  assert.equal(callAgent(s, 'call'), null)
})

test('并排查看供应商时，设置默认模型只更新操作所在栏', async (t) => {
  const { supplierActions } = await import('../../web/suppliers.js')
  state.id = 'first'
  state.suppliers = [
    { id: 'first', defaultModel: 'code' },
    { id: 'second', models: [{ id: 'code', contextWindow: 8000 }] },
  ]
  const button = { closest: () => ({ dataset: { sourceId: 'second' } }) }
  const modal = { close() {} }
  globalThis.window = new EventTarget()
  globalThis.document = {
    querySelector: key => ({ '#modal': modal, '#toast': { setAttribute() {} } })[key],
    body: { append() {} },
  }
  t.mock.method(globalThis, 'setTimeout', () => 0)
  const send = t.mock.method(globalThis, 'fetch', async () => new Response(null, { status: 204 }))
  await supplierActions['model-default']({ model: 'code' }, button)
  const [url, { method, body }] = send.mock.calls[0].arguments
  assert.equal(url, '/api/v1/suppliers/second/models')
  assert.equal(method, 'PUT')
  assert.deepEqual(JSON.parse(body), { models: state.suppliers[1].models, defaultModel: 'code' })
})
