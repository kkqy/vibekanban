import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { renderMaintenance, backupSummary } = await import('../../web/maintenance.js')

test('清理先预览全部影响，取消或没有可清理记录时都不提交', async (t) => {
  const requests = []
  const counts = { events: 2, runs: 3, steps: 5, logs: 9, interactions: 1, versions: 4 }
  let eligible = counts
  let choice = 'no'
  const confirm = { showModal() {
    queueMicrotask(() => {
      confirm.returnValue = choice
      confirm.onclose()
    })
  } }
  globalThis.document = { querySelector: () => confirm }
  t.mock.method(globalThis, 'fetch', async (url, { method, body }) => {
    requests.push([url, method, body && JSON.parse(body)])
    return Response.json({ databaseBytes: 1024, walBytes: 0, records: counts, eligible, removed: counts })
  })
  const form = { isConnected: true, elements: { days: { value: '15' } }, querySelector: () => ({}) }
  const result = {}
  const host = {
    dataset: {},
    querySelector: (key) => ({ form, '.cleanup-result': result })[key] || {},
  }
  renderMaintenance(host, { dataset: {}, querySelector: () => ({}) }, 0)
  const preview = () => form.onsubmit({ preventDefault() {} })
  await preview()
  assert.equal(requests.at(-1)[0], '/api/v1/storage?days=15')
  assert.match(confirm.innerHTML, /保留最近 15 天.*执行 3 条.*交互记录 1 条.*蓝图版本 4 条.*无法撤销/)
  choice = 'yes'
  eligible = {}
  await preview()
  assert.ok(requests.every(([, method]) => method === 'GET'))
  eligible = counts
  await preview()
  assert.deepEqual(requests.at(-1), ['/api/v1/storage/cleanup', 'POST', { days: 15 }])
  assert.match(result.textContent, /已清理事件 2 条/)
})

test('备份摘要识别重名项目并区分空列表和不完整备份', () => {
  const backup = {
    format: 1, project: { name: 'Review', commands: [] },
    tasks: [{ id: 1 }], blueprints: [], types: [], operations: [],
  }
  const label = backupSummary(backup, [{ name: 'review' }, { name: 'Review-2' }])
  assert.match(label, /1 个任务、0 张蓝图.*Review-3/)
  assert.match(backupSummary({ ...backup, documents: [{ id: 'spec' }] }, []), /1 篇文档/)
  assert.throws(() => backupSummary({ ...backup, types: null }, []), /不完整/)
  assert.throws(() => backupSummary({ ...backup, format: 2 }, []), /不支持/)
})

test('恢复只替换缺失的代理，默认配置和同名配置都需用户选择', async (t) => {
  const { state } = await import('../../web/ui.js')
  const button = {}
  const controls = { '.restore-profiles': {}, '[type=submit]': {}, '.form-error': {}, '.restore-summary': {} }
  const form = { elements: { file: {} }, querySelector: (key) => controls[key] }
  const modal = { showModal() {}, close() {} }
  const elements = { '#modal': modal, '#modal form': form, '#toast': { setAttribute() {} } }
  globalThis.document = { querySelector: (key) => elements[key], body: { append() {} } }
  globalThis.location = { hash: '#settings' }
  localStorage.setItem = () => {}
  const selected = new Map()
  Object.defineProperty(globalThis, 'sessionStorage', { value: { setItem: selected.set.bind(selected) }, configurable: true })
  t.mock.method(globalThis, 'setTimeout', () => 0)
  t.mock.method(globalThis, 'FormData', function () {
    return new Map([['name', ''], ['path', ''], ['profile-old', 'new'], ['profile-default', 'keep']])
  })
  let sent
  t.mock.method(globalThis, 'fetch', async (_, { body }) => {
    sent = JSON.parse(body)
    return Response.json({ id: 'restored', name: '测试' })
  })
  renderMaintenance({ dataset: { retention: '0' } }, {
    dataset: {}, querySelector: (key) => key === '[data-do=backup-restore]' ? button : null,
  }, 0)
  button.onclick()
  const backup = {
    format: 1, project: { name: '测试', commands: [], defaultProfileId: 'default' },
    tasks: [], blueprints: [], types: [], operations: [],
    profileNames: { old: '审查', keep: '开发' },
  }
  const load = () => form.elements.file.onchange({ target: { files: [{ text: async () => JSON.stringify(backup) }] } })
  await load()
  assert.match(controls['.restore-profiles'].innerHTML, /模块管理/)
  state.modulePages = [{ moduleId: 'agent', path: 'agents' }]
  await load()
  assert.match(controls['.restore-profiles'].innerHTML, /前往代理中心/)
  assert.equal(controls['[type=submit]'].disabled, true)
  state.profiles = [
    { id: 'keep', name: '开发', value: { provider: 'codex' } },
    { id: 'new', name: '审查', value: { provider: 'claude' } },
  ]
  await load()
  const html = controls['.restore-profiles'].innerHTML
  assert.match(html, /name="profile-old" required/)
  assert.match(html, /项目默认代理.*name="profile-default" required/s)
  assert.doesNotMatch(html, /name="profile-keep"|value="new" selected/)
  await form.onsubmit({ preventDefault() {} })
  assert.deepEqual(sent.profileBindings, { old: 'new', default: 'keep' })
  assert.deepEqual(sent.backup, backup)
  assert.equal(selected.get('vk-project'), 'restored')

  backup.profileNames = { keep: '开发' }
  backup.project.defaultProfileId = 'keep'
  await load()
  assert.equal(controls['.restore-profiles'].innerHTML, '')
  await form.onsubmit({ preventDefault() {} })
  assert.equal('profileBindings' in sent, false)
})
