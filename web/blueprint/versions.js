import { $, esc, date, request, post, option, select } from '../ui.js'
import { comparison } from '../detail.js'
import { normalize, portAt } from './document.js'

const fields = {
  kind: '节点类型', label: '标题', at: '位置', config: '配置', inputs: '输入', expand: '展开字段',
  name: '名称', type: '类型', initial: '初始值', scope: '作用域', members: '成员', ports: '外部引脚',
}
const categories = { nodes: '节点', variables: '变量', groups: '分组', composites: '组合' }

// 节点改名或移动后仍按标识配对。连线由两端引脚和连线类型确定。
export function graphChanges(before, after) {
  const rows = []
  for (const [key, category] of Object.entries(categories)) {
    const old = new Map(before.g[key].map((item) => [item.id, item]))
    const title = (view, item) => category + '「' + (item.name || view.layout[item.id]?.name || item.kind) + '」'
    for (const item of after.g[key]) {
      const previous = old.get(item.id)
      const name = title(after, item)
      if (!previous) {
        rows.push('<p>新增' + esc(name) + '</p>')
        continue
      }
      old.delete(item.id)
      const changes = []
      for (const [field, label] of Object.entries(fields)) {
        const a = JSON.stringify(previous[field], null, 2)
        const b = JSON.stringify(item[field], null, 2)
        if (a !== b) changes.push({ title: label, before: a, after: b })
      }
      if (changes.length)
        rows.push(`<details class="values"><summary>修改${esc(name)} · ${changes.map((change) => change.title).join('、')}</summary>${changes.map(comparison).join('')}</details>`)
    }
    for (const item of old.values()) rows.push('<p>移除' + esc(title(before, item)) + '</p>')
  }
  const edgeKey = (edge) => JSON.stringify([edge.kind, edge.from, edge.to])
  function line({ layout }, edge) {
    function pin([id, key], direction) {
      const node = layout[id]
      return node.name + ' · ' + (portAt(node, direction + ':' + key)?.name || key)
    }
    return esc((edge.kind === 'exec' ? '执行线' : '数据线') + '「' + pin(edge.from, 'out') + ' → ' + pin(edge.to, 'in') + '」')
  }
  const edges = new Map(before.g.edges.map((edge) => [edgeKey(edge), edge]))
  for (const edge of after.g.edges) {
    if (!edges.delete(edgeKey(edge))) rows.push('<p>新增' + line(after, edge) + '</p>')
  }
  for (const edge of edges.values()) rows.push('<p>移除' + line(before, edge) + '</p>')
  return rows.length ? `<div class="graph-changes">${rows.join('')}</div>` : '<p class="hint">两版蓝图内容相同</p>'
}

export async function revisionView(rev) {
  const g = normalize(rev.graph)
  const layout = await post('projects/' + rev.blueprint.projectId + '/ports', { graph: g, catalog: rev.catalog })
  return { g, layout }
}

export async function versionPanel(s) {
  const host = $('#versions')
  const versions = await request('blueprints/' + s.bid + '/versions')
  const others = versions.filter((v) => v.version !== s.version)
  const choices = (list, selected) => list.map(({ version, createdAt }) => {
    const state = version === s.head.activeVersion ? ' · 已生效' : version === s.head.savedVersion ? ' · 最新保存' : ''
    return option(version, 'v' + version + ' · ' + date(createdAt) + state, selected)
  }).join('')
  host.innerHTML = select('viewVersion', '查看版本', choices(versions, s.version)) +
    (others.length
      ? select('compareVersion', '对比基准', choices(others, others[0].version)) + '<div aria-live="polite"></div>'
      : '<p class="hint">目前只有一个版本。</p>')
  const view = host.querySelector('[name=viewVersion]')
  view.onchange = () => { location.hash = 'blueprint/' + s.bid + '/' + view.value }
  if (!others.length) return
  const compare = host.querySelector('[name=compareVersion]')
  const result = host.querySelector('[aria-live]')
  compare.onchange = async () => {
    const version = compare.value
    result.textContent = '正在对比…'
    try {
      const rev = await request('blueprints/' + s.bid + '?version=' + version)
      const base = await revisionView(rev)
      if (version === compare.value)
        result.innerHTML = `<h3>v${version} → v${s.version}</h3>` + graphChanges(base, s)
    } catch (err) {
      if (version === compare.value) result.textContent = err.message
    }
  }
  await compare.onchange()
}
