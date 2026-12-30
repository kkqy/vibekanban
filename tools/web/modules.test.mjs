import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { state, blankGraph } = await import('../../web/ui.js')
const { icon } = await import('../../web/icons.js')
const { navigation, renderProjects } = await import('../../web/navigation.js')
const { renderModules, moduleActions, moduleViews, moduleRoute } = await import('../../web/modules.js')
const { projectCommands } = await import('../../web/modules/command.js')
const { catalogPage } = await import('../../web/catalog.js')
const { palette, paletteGroups } = await import('../../web/blueprint/palette.js')
const { visibleGraph } = await import('../../web/blueprint/document.js')
const { nodeConfig } = await import('../../web/blueprint/node-config.js')
const { nodeShape } = await import('../../web/blueprint/cards.js')

const problem = '统计模块不可用，缺少分析程序'
const node = {
  kind: 'report.read', moduleId: 'report', name: '读取报告', icon: 'book', category: 'action',
  menu: { group: '统计', style: 'action', order: 1 },
  ports: [{ direction: 'in', id: 'in', name: '执行', kind: 'exec' }],
  configFields: [
    { key: 'title', name: '标题', default: '每周报告' },
    { key: 'order', name: '顺序', default: 'asc', choices: [{ value: 'asc', label: '升序' }, { value: 'desc', label: '降序' }] },
  ],
}
const type = {
  id: 'report.data', kind: 'struct', name: '统计数据', moduleId: 'report', moduleName: '统计',
  fields: [{ id: 'total', name: '数量', type: 'int' }],
}

test('模块不可用时保留原有节点、配置和连线，恢复后可重新拖线添加', () => {
  const g = blankGraph()
  g.nodes = [
    { id: 'a', kind: 'event.task.added', at: [0, 0] },
    { id: 'b', kind: node.kind, at: [1, 0], config: { order: 'desc' } },
  ]
  g.edges = [{ from: ['a', 'next'], to: ['b', 'in'], kind: 'exec' }]
  const layout = { a: { ports: [{ direction: 'out', id: 'next', kind: 'exec' }] }, b: node }
  const view = visibleGraph(g, layout)
  view.links = new Map()
  const s = { g, layout, view, issues: [] }
  const tail = { pin: layout.a.ports[0] }
  const shape = () => nodeShape(s, view.nodes.get('b')).attrs.content
  state.nodes = [{ ...node, problem }]
  assert.equal(palette(s)[0].problem, problem)
  assert.deepEqual(palette(s, tail), [])
  assert.equal(shape()['data-state'], 'error')
  assert.match(shape().html, /模块不可用/)
  assert.ok(shape().html.includes(icon('book', 17)))
  assert.equal(view.edges.length, 1)
  assert.deepEqual(view.nodes.get('b').config, { order: 'desc' })

  state.nodes = [node]
  assert.doesNotMatch(shape().html, /模块不可用/)
  assert.deepEqual(palette(s, tail)[0].config, { title: '每周报告', order: 'asc' })
})

test('同一模块的动作和函数分属流程与数据，编辑时保留空文本及已选配置', t => {
  state.nodes = [node, { ...node, kind: 'report.total', menu: { group: '统计', style: 'function', order: 2 } }]
  const items = palette({ g: blankGraph() })
  assert.deepEqual(paletteGroups(items, 'flow').get('统计').indices, [0])
  assert.deepEqual(paletteGroups(items, 'data').get('统计').indices, [1])
  const fields = [{ name: 'title', value: '标题' }, { name: 'order', value: 'asc' }]
  globalThis.document = { createElement: () => ({ querySelectorAll: () => fields }) }
  t.after(() => delete globalThis.document)
  const editor = nodeConfig({ kind: node.kind, config: { title: '', order: 'desc' } })
  assert.match(editor.innerHTML, /name="title"[^>]*value=""/)
  assert.match(editor.innerHTML, /value="desc" selected[^>]*>降序/)
  assert.deepEqual(editor.read(), { title: '标题', order: 'asc' })
})

test('受影响蓝图可编辑、可停用，不能重新启用，模块类型仅供查看', () => {
  const blueprint = { id: 'bp', name: '生成报告', activeVersion: 1, savedVersion: 1, enabled: false, problem }
  Object.assign(state, { style: 'a', page: 'blueprints', project: { id: 'a' }, blueprints: [blueprint] })
  const list = catalogPage()
  assert.ok(list.includes(problem))
  assert.match(list, /href="#blueprint\/bp"/)
  assert.match(list, /data-do="toggle"[^>]*disabled/)
  blueprint.enabled = true
  assert.match(catalogPage(), /暂停接收事件/)
  assert.doesNotMatch(catalogPage(), /data-do="toggle"[^>]*disabled/)
  state.page = 'types'
  state.builtins = [type]
  assert.match(catalogPage(), /统计数据.*「统计」模块 · 只读.*数量 整数/s)
  assert.doesNotMatch(catalogPage(), /data-do="type-edit"/)
})

test('设置中可定位跨项目依赖，停用时保留当前模块配置', async t => {
  const host = {}
  const m = {
    id: 'report', name: '统计', version: '1.0', description: '汇总数量', enabled: true, problem,
    fields: [{ key: 'program', name: '路径' }], settings: { program: 'reports' }, nodes: [node], types: [type],
    blueprints: [{ id: 'b', projectName: '<项目>', name: '生成报告' }],
  }
  renderModules(host, [m])
  assert.ok(host.innerHTML.includes(problem))
  assert.match(host.innerHTML, /读取报告.*统计数据.*href="#blueprint\/b".*&lt;项目&gt; \/ 生成报告/s)
  globalThis.document = { querySelector: key => key === '#toast' ? { setAttribute() {} } : null, body: { append() {} } }
  globalThis.window = new EventTarget()
  t.after(() => { delete globalThis.document; delete globalThis.window })
  t.mock.method(globalThis, 'setTimeout', () => 0)
  let sent
  t.mock.method(globalThis, 'fetch', async (url, { method, body }) => {
    sent = [url, method, JSON.parse(body)]
    return Response.json({ ...m, enabled: false })
  })
  await moduleActions['module-toggle']({ id: m.id })
  assert.deepEqual(sent, ['/api/v1/modules/report', 'PUT', { enabled: false, settings: m.settings }])
})

test('代理模块启停同步更新导航、最近访问和管理入口，旧扩展页仍加载代理模块', async t => {
  const panel = {}
  const shell = { classList: { toggle() {} } }
  globalThis.document = {
    documentElement: { dataset: { theme: 'light' } },
    querySelector: key => key === '#app-navigation' ? panel : shell,
  }
  t.after(() => delete globalThis.document)
  const pages = [
    { moduleId: 'agent', path: 'agents', name: '代理中心', icon: 'robot' },
    { moduleId: 'agent', path: 'suppliers', name: '供应商', icon: 'layers' },
  ]
  const host = {}
  const agent = { id: 'agent', name: 'Agent', pages, nodes: [], fields: [], types: [], blueprints: [] }
  Object.assign(state, { style: 'b', page: 'extensions', project: null, modulePages: pages })
  navigation(true)
  assert.match(panel.innerHTML, /href="#agents"[^>]*aria-current="page"/)
  assert.match(panel.innerHTML, /href="#suppliers"/)
  const view = await moduleViews.get(moduleRoute(state.page))()
  assert.equal(typeof view.actions['extension-new'], 'function')
  assert.equal(view, await moduleViews.get('suppliers')())
  renderModules(host, [{ ...agent, enabled: true }])
  assert.match(host.innerHTML, /href="#agents".*href="#suppliers"/s)

  state.modulePages = []
  navigation(true)
  renderModules(host, [{ ...agent, enabled: false }])
  assert.doesNotMatch(panel.innerHTML + host.innerHTML, /href="#(?:agents|suppliers)"/)
  assert.match(panel.innerHTML, /href="#settings"/)
})

test('文档跟随项目导航和项目列表，命令从模块管理打开项目设置', async t => {
  const panel = {}
  const shell = { classList: { toggle() {} } }
  globalThis.document = {
    documentElement: { dataset: { theme: 'light' } },
    querySelector: key => key === '#app-navigation' ? panel : shell,
  }
  t.after(() => delete globalThis.document)
  const project = { id: 'p', name: '项目' }
  const docs = { moduleId: 'document', path: 'documents', name: '项目文档', icon: 'file', scope: 'project' }
  const cmd = { moduleId: 'command', path: 'project-commands', name: '项目命令', icon: 'terminal', scope: 'project-settings' }
  Object.assign(state, { style: 'a', page: 'board', project, projects: [project], modulePages: [docs, cmd] })
  const directory = { querySelectorAll: () => [] }
  const settings = {}
  renderModules(settings, [docs, cmd].map(page => ({
    id: page.moduleId, name: page.name, enabled: true, pages: [page], nodes: [], fields: [], types: [], blueprints: [],
  })))
  assert.match(settings.innerHTML, /href="#documents"/)
  assert.match(settings.innerHTML, /data-do="project-edit"/)
  const view = await moduleViews.get('documents')()
  assert.equal(typeof view.closeEditor, 'function')
  navigation(true)
  renderProjects(directory)
  assert.match(panel.innerHTML, /project-links.*href="#documents".*href="#files"/s)
  assert.doesNotMatch(panel.innerHTML, /system-links.*href="#documents"|#project-commands/s)
  assert.match(directory.innerHTML, /data-page="documents"/)
  state.modulePages = [cmd]
  navigation(true)
  renderProjects(directory)
  assert.doesNotMatch(panel.innerHTML + directory.innerHTML, /documents/)
  assert.match(panel.innerHTML, /href="#files"/)
})

test('停用命令后只读查看原设置，验收模板需要代理和命令同时启用', () => {
  const agent = { moduleId: 'agent', path: 'agents' }
  const command = { moduleId: 'command', path: 'project-commands' }
  Object.assign(state, { page: 'blueprints', project: { id: 'p' }, blueprints: [], modulePages: [agent] })
  const host = {}
  const commands = [{ id: 'a', name: '构建', program: 'go', args: ['build', '<目标>'], directory: 'src', timeout: 15 }]
  assert.equal(projectCommands(host, commands), undefined)
  assert.match(host.innerHTML, /已停用.*构建.*go.*src.*build\n&lt;目标&gt;.*15 秒/s)
  assert.doesNotMatch(host.innerHTML, /add-command|remove-command/)
  assert.doesNotMatch(catalogPage(), /verification-new/)
  state.modulePages = [command]
  assert.doesNotMatch(catalogPage(), /verification-new/)
  state.modulePages = [command, agent]
  assert.match(catalogPage(), /verification-new/)
})

test('模块专用编辑器保留项目代理、模板预设和停用时的 MCP 签名', t => {
  const definition = (kind, preset = {}) => ({
    kind, name: kind, editor: kind, moduleId: 'agent', configSchema: {}, menu: { group: '代理和工具', style: 'action', order: 1, preset },
  })
  const preset = { args: [], outputs: [], template: [] }
  state.nodes = [definition('agent.profile'), definition('agent.call', preset), definition('session.continue', preset)]
  state.profiles = [{ id: 'review', name: '审查员' }]
  state.project = { defaultProfileId: 'review' }
  const [profile, call, resume] = palette({ g: blankGraph() })
  assert.equal(profile.config.profileId, 'review')
  assert.deepEqual(call.config, preset)
  assert.deepEqual(resume.config, preset)
  globalThis.document = { createElement: () => ({ querySelectorAll: () => [{ name: 'profileId', value: 'review' }] }) }
  t.after(() => delete globalThis.document)
  const editor = nodeConfig(profile)
  assert.match(editor.innerHTML, /审查员/)
  assert.deepEqual(editor.read(), profile.config)
  state.nodes = [{ ...definition('mcp.call'), problem: 'Agent 模块已停用' }]
  const config = { tool: 'read', serverId: 'files', inputSchema: { type: 'object' } }
  const tool = nodeConfig({ kind: 'mcp.call', config })
  assert.match(tool.textContent, /已停用/)
  assert.deepEqual(tool.read(), config)
})
