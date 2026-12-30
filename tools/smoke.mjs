// 仅对 CI 新启动的临时实例执行，会创建项目、卡片、文档和操作。
import assert from 'node:assert/strict'
import { setTimeout as wait } from 'node:timers/promises'

const base = process.argv[2]
async function api(path, data) {
  const response = await fetch(
    base + '/api/v1/' + path,
    data
      ? { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(data) }
      : {}
  )
  const json = await response.json()
  assert.ok(response.ok, path + ' ' + JSON.stringify(json))
  return json
}
for (const path of [
  '/blueprint/studio.js',
  '/blueprint/replay.js',
  '/blueprint/node-config.js',
  '/blueprint/call-config.js',
  '/blueprint/versions.js',
  '/node-help.js',
  '/node-search.js',
  '/detail.js',
  '/output.js',
  '/files.js',
  '/modules/command.js',
  '/modules/document-links.js',
  '/modules/documents.js',
  '/modules/documents-editor.js',
  '/modules/document-options.js',
  '/vendor/graph.js',
  '/vendor/markdown.js',
  '/manage.js',
  '/suppliers.js',
  '/supplier-forms.js',
  '/clients.js',
  '/settings.js',
  '/modules.js',
  '/modules/agent.js',
  '/modules/agent-forms.js',
  '/maintenance.js',
  '/monitor.js',
  '/manage-forms.js',
  '/project-setup.js',
]) {
  const response = await fetch(base + path)
  assert.ok(response.ok, path)
  assert.match(response.headers.get('content-type'), /javascript/)
  assert.ok((await response.text()).length > 0)
}

const pages = await api('modules/pages')
assert.ok(pages.some(p => p.moduleId === 'agent' && p.path === 'agents'))
assert.ok(pages.some(p => p.moduleId === 'agent' && p.path === 'suppliers'))
assert.ok(pages.some(p => p.moduleId === 'command' && p.path === 'project-commands' && p.scope === 'project-settings'))
assert.ok(pages.some(p => p.moduleId === 'document' && p.path === 'documents' && p.scope === 'project'))
const settings = await api('settings')
assert.ok(settings.concurrency >= 1 && settings.projectsDir && settings.importDir)
assert.ok((await api('settings/keys')).every((key) => key.name && !('value' in key)))
const { agents } = await (await fetch(base + '/api/board')).json()
assert.deepEqual(agents, await api('providers'))
assert.ok(agents.every((client) => client.package && 'installation' in client))

const { id } = await api('projects', { name: '发行检查', mode: 'blank' })
const project = 'projects/' + id + '/'
const templates = await api(project + 'blueprints')
assert.deepEqual(templates.map((t) => t.name).sort(), ['默认开发', '项目盘点'].sort())
const nodes = await api('nodes')
const info = nodes.find(n => n.kind === 'project.info')
assert.deepEqual(info.menu.expand.map(p => p.id), ['name', 'path', 'description'])
for (const kind of ['project.command', 'event.document.edited', 'event.operation.document', 'operation.emit.document'])
  assert.equal(nodes.find(n => n.kind === kind).editor, kind)
const exits = kind => nodes.find(n => n.kind === kind).ports.filter(p => p.kind === 'exec' && p.direction === 'out').map(p => p.id)
assert.deepEqual(exits('project.command'), ['next', 'notPassed', 'fail'])
assert.deepEqual(exits('document.edit'), ['next', 'conflict', 'fail'])
assert.ok(nodes.find(n => n.kind === 'event.document.edited').configSchema.source.length)
// 已完成的卡片保留添加事件，默认开发入口不会为它启动执行。
const change = await api(project + 'tasks', { title: '验证看板', status: 'done' })
assert.equal(change.events.length, 1)
assert.equal(change.events[0].runIds.length, 0)
const doc = await api(project + 'documents', { title: '验收清单', content: '检查项目文档', taskIds: [change.task.id] })
assert.equal((await api('tasks/' + change.task.id)).documents[0].id, doc.id)
const op = await api(project + 'operations', {
  name: '报告项目名',
  target: 'project',
  pinned: false,
  params: [],
})
await api(project + 'blueprints', {
  name: '报告',
  enabled: true,
  graph: {
    format: 1,
    variables: [],
    groups: [],
    composites: [],
    nodes: [
      { id: 'entry', kind: 'event.operation.project', at: [0, 0], config: { operationId: op.id } },
      { id: 'info', kind: 'project.info', at: [0, 160], expand: info.menu.expand },
      { id: 'show', kind: 'ui.show', at: [300, 0] },
    ],
    edges: [
      { kind: 'exec', from: ['entry', 'next'], to: ['show', 'in'] },
      { kind: 'data', from: ['info', 'name'], to: ['show', 'text'] },
    ],
  },
})
const dispatch = await api('operations/' + op.id + '/trigger', { args: {} })
assert.equal(dispatch.runIds.length, 1)
const rid = dispatch.runIds[0]
let detail
for (let i = 0; i < 100; i++) {
  detail = await api('runs/' + rid)
  if (detail.run.finishedAt) break
  await wait(50)
}
assert.equal(detail.run.status, 'completed')
const step = detail.steps.at(-1)
const summary = await api('runs/' + rid + '?summary=true')
assert.equal(summary.stepCount, detail.steps.length)
assert.equal(summary.canvasSteps.at(-1).id, step.id)
assert.deepEqual((await api('runs/' + rid + '/steps?around=' + step.id)).items, detail.steps)
const result = await api('runs/' + rid + '/steps/' + step.id)
assert.equal(result.outputs.text, '发行检查')
const view = await api(project + 'board')
assert.equal(view.cards[0].task.status, 'done')
assert.equal(view.activeAgents, 0)
assert.equal((await api('monitor?projectId=' + id)).total, 0)
const backup = await api(project + 'backup')
assert.equal(backup.tasks.length, 1)
assert.equal(backup.documents[0].versions[0].content, doc.content)
assert.equal((await api('storage?days=1')).eligible.runs, 0)
console.log('已验证内嵌资源、模板、看板、项目文档和操作执行')
