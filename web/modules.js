import { state as S, actionLink, badge, button, byID, changed, esc, input, modalForm, option, request, select, toast } from './ui.js'
import { icon } from './icons.js'

// 前端登记随程序打包的页面入口，服务端决定哪些页面可见。保留原有扩展页链接。
const agent = () => import('./modules/agent.js')
export const moduleViews = new Map([
  ['agents', agent],
  ['agent-calls', () => import('./modules/agent-calls.js')],
  ['suppliers', agent],
  ['documents', () => import('./modules/documents.js')],
])
export const moduleRoute = path => path === 'extensions' ? 'agents' : path

// 模块设置与单个节点的配置共用字段定义。
export function moduleFields(fields, values) {
  return fields.map(field => {
    const { key, name, choices, description } = field
    const value = values[key] ?? field.default
    return choices?.length
      ? select(key, name, choices.map(o => option(o.value, o.label, value)).join(''), '', description)
      : input(key, name, value, '', description)
  }).join('')
}

let modules
export function renderModules(host, items) {
  modules = items
  host.innerHTML = `<p class="hint">模块设置适用于所有项目。模块不可用时，相关蓝图暂停接收新事件，已有执行继续运行。模块恢复可用后，已启用的蓝图会自动恢复接收事件。</p>
    ${items.map(m => {
      const attrs = `data-id="${esc(m.id)}"`
      const pages = m.enabled && !m.problem ? m.pages?.filter(page => !page.scope || S.project) : []
      const status = !m.enabled ? badge('stopped', '已停用') : m.problem ? badge('failed', '不可用') : badge('done', '可用')
      return `<section class="panel stack">
        <div class="row spread wrap">
          <div class="row wrap">${icon(m.icon || 'blocks', 20)}<h2>${esc(m.name)}</h2>${status}
            <small>内置模块 · 版本 ${esc(m.version)}</small></div>
          <div class="actions wrap">
            ${m.fields.length ? button('module-edit', '配置', 'settings', 'btn compact', attrs) : ''}
            ${button('module-toggle', m.enabled ? '停用' : '启用', m.enabled ? 'pause' : 'play', 'btn compact', attrs)}
          </div>
        </div>
        <p>${esc(m.description)}</p>
        ${m.enabled && m.problem ? `<p class="notice">${esc(m.problem)}</p>` : ''}
        ${pages?.length ? '<div class="actions wrap">' + pages.map(page =>
          page.scope === 'project-settings' ? button('project-edit', esc(page.name), page.icon, 'btn compact')
            : actionLink(page.path, page.name, page.icon, 'btn compact')
        ).join('') + '</div>' : ''}
        <div class="row wrap"><b>节点</b>${esc(m.nodes.map(n => n.name).join('、'))}</div>
        ${m.types.length ? `<div class="row wrap"><b>只读类型</b>${esc(m.types.map(t => t.name).join('、'))}</div>` : ''}
        ${m.blueprints.length ? '<div class="row wrap"><b>受影响的蓝图</b>' + m.blueprints.map(b =>
          actionLink('blueprint/' + b.id, b.projectName + ' / ' + b.name, 'network', 'text-btn')
        ).join('') + '</div>' : '<small>暂无蓝图使用此模块</small>'}
      </section>`
    }).join('')}`
}

async function saveModule(id, enabled, settings) {
  const result = await request('modules/' + encodeURIComponent(id), 'PUT', { enabled, settings })
  changed()
  toast(result.enabled && result.problem ? result.problem : '已更新「' + result.name + '」模块')
}

export const moduleActions = {
  'module-edit': ({ id }) => {
    const m = byID(modules, id)
    modalForm('配置模块 · ' + m.name, moduleFields(m.fields, m.settings), '保存配置',
      data => saveModule(id, m.enabled, Object.fromEntries(data)))
  },
  'module-toggle': ({ id }) => {
    const m = byID(modules, id)
    return saveModule(id, !m.enabled, m.settings)
  },
}
