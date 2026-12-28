import { icon } from './icons.js'
import { modelSummary } from './model-options.js'
import {
  state as S, $, esc, byID, badge, empty, button, iconButton, agentMark,
  request, post, toast, confirmAction, changed, navigateOrRefresh, option,
} from './ui.js'
import { supplierEditor, modelEditor, applySupplier, saveModels, protocols, routeLabel, refreshErrors } from './supplier-forms.js'

let rendered
const count = (n) => n ? n.toLocaleString('zh-CN') : '—'
const selected = () => byID(S.suppliers, S.id) || S.suppliers[0]

function summary(s) {
  const clients = S.providers.filter((a) => s.clients[a.id])
  const bindings = S.profiles.filter((p) => p.value.supplierId === s.id)
  const address = s.baseUrl || s.clients[clients[0].id].baseUrl
  return `<section class="supplier-summary">
    <div class="row spread wrap">
      <h2>${esc(s.name)}</h2>
      <div class="row">
        ${button('supplier-edit','编辑','edit','btn compact')}
        ${iconButton('supplier-copy','复制供应商','copy')}
        ${iconButton('supplier-remove','删除供应商','trash')}
      </div>
    </div>
    <div class="supplier-url">${esc(address)}</div>
    <div class="row wrap supplier-meta">
      ${(s.protocols || [...new Set(Object.values(s.clients).map((ep) => ep.protocol))]).map((p) =>
        `<span>${protocols[p]}</span>`).join('')}
      ${s.missingKey
        ? button('key-edit','配置密钥 ' + esc(s.keyEnv),'','text-btn',`data-name="${esc(s.keyEnv)}"`)
        : s.keyEnv ? badge('done','已配置密钥') : '<small>无需密钥</small>'}
    </div>
    <div class="supplier-targets row spread wrap">
      <div class="client-routes">${clients.map((a) => {
        const ep = s.clients[a.id]
        const extra = modelSummary(a.id, ep.modelOptions)
        const model = ep.models[0] || (ep.clientProtocol || a.id === 'opencode' ? '使用前需指定模型' : '客户端默认模型')
        return `<span class="row" title="${esc(ep.baseUrl + ' · ' + model)}">
          ${agentMark(a.id)}<span>${esc(a.name)}${a.defaultSupplierId === s.id ? '<small>默认</small>' : ''}
          <small class="client-route">${routeLabel(ep)}</small>
          <small class="client-model">${esc(model)}</small>
          ${extra ? `<small class="client-model" title="${esc(extra)}">${esc(extra)}</small>` : ''}</span>
        </span>`
      }).join('')}</div>
      ${button('supplier-apply', '应用到代理', 'check', 'btn primary')}
    </div>
    ${bindings.length ? `<small>已固定到 ${bindings.map((p) => esc(p.name)).join('、')}</small>` : ''}
  </section>`
}

function modelRows(s, query) {
  const models = (s.catalog || []).filter((m) => (m.id + ' ' + (m.name || '')).toLowerCase().includes(query))
  if (!models.length)
    return query ? empty('search','没有匹配的模型','请调整搜索内容。') :
      empty('layers','还没有模型',s.missingKey ? '配置密钥后刷新模型，也可以手动添加。' : '刷新供应商的模型列表，或手动添加模型。')
  const manualIds = new Set(s.models?.map((m) => m.id))
  return `<table class="supplier-models">
    <thead><tr><th>模型</th><th>上下文</th><th>最大输出</th><th>推理</th><th>操作</th></tr></thead>
    <tbody>${models.map((m) => {
      const manual = manualIds.has(m.id)
      const attrs = `data-model="${esc(m.id)}"`
      const isDefault = s.defaultModel === m.id
      const reasoning = m.reasoning === false ? '不支持' : m.reasoningEffort || (m.reasoning ? '支持' : '—')
      return `<tr>
        <th scope="row"><div class="row wrap"><b>${esc(m.id)}</b>${isDefault ? badge('done','默认') : ''}</div>
          ${m.name ? `<small>${esc(m.name)}</small>` : ''}${manual ? '<small>手动配置</small>' : ''}</th>
        <td data-label="上下文">${count(m.contextWindow)}</td>
        <td data-label="最大输出">${count(m.maxOutputTokens)}</td>
        <td data-label="推理">${esc(reasoning)}</td>
        <td><div class="row">${button('model-default',isDefault ? '取消默认' : '设为默认','','text-btn',attrs)}
          ${iconButton('model-edit','调整 ' + m.id + ' 参数','edit',attrs)}
          ${manual ? iconButton('model-remove','移除 ' + m.id + ' 的手动配置','trash',attrs) : ''}</div></td>
      </tr>`
    }).join('')}</tbody>
  </table>`
}

export function renderSuppliers(main, first) {
  const s = selected()
  const problem = refreshErrors.get(s?.id)
  const signature = JSON.stringify([S.id,S.suppliers,S.profiles,S.providers.map((a) => a.defaultSupplierId), problem])
  if (!first && rendered === signature && $('#suppliers')) return
  rendered = signature
  const query = $('#supplier-search')?.value || ''
  const client = $('#supplier-filter')?.value || ''
  const needle = first ? '' : $('#model-search')?.value || ''
  const add = button('supplier-new','添加供应商','plus','btn primary')
  main.innerHTML = `<div id="suppliers">
    <div class="page-title"><div class="title-group"><h1>供应商</h1><span class="total">${S.suppliers.length}</span></div>${s ? add : ''}</div>
    ${!s ? empty('layers', '添加第一个供应商', '统一管理接口、密钥和模型，再应用到不同的客户端和代理配置。', add) :
      `<div class="supplier-layout"><aside>
        <label class="search">${icon('search',16)}<input id="supplier-search" aria-label="搜索供应商" type="search" placeholder="搜索供应商" value="${esc(query)}"></label>
        <select id="supplier-filter" aria-label="按客户端筛选">${option('', '全部客户端',client)}
          ${S.providers.map((a) => option(a.id,a.name,client)).join('')}</select>
        <div class="supplier-list"></div>
      </aside><div class="supplier-detail">
      ${summary(s)}
      ${s.baseUrl ? `<section class="model-panel">
        <div class="row spread wrap"><div class="title-group"><h2>模型</h2><span class="total">${s.catalog?.length || 0}</span></div>
        <div class="row">${button('model-refresh','刷新模型','refresh','btn compact',s.missingKey ? 'disabled title="请先配置密钥"' : '')}
        ${button('model-add','添加模型','plus','btn compact')}</div></div>
        <div class="row spread wrap">
          <label class="search">${icon('search',16)}<input type="search" id="model-search" aria-label="搜索模型" placeholder="按名称或标识搜索" value="${esc(needle)}"></label>
          <small>${s.defaultModel ? '默认模型 · ' + esc(s.defaultModel) : '按协议自动选择默认模型'}</small>
        </div>
        <p id="model-feedback" role="status" ${problem ? '' : 'hidden'}>${esc(problem)}</p>
        <div id="model-results"></div>
      </section>` : `<div class="model-panel"><h2>按客户端配置的接口</h2><p>编辑并保存统一地址后即可获取模型并启用按次转接。原有客户端设置会保留。</p>
        ${Object.entries(s.clients).map(([id,ep]) => `<p>${esc(byID(S.providers,id).name)} · ${esc(ep.baseUrl)} · ${esc(ep.models.join('、'))}</p>`).join('')}</div>`}
      </div></div>`}
    </div>`
  if (!s) return
  const search = $('#supplier-search')
  const scope = $('#supplier-filter')
  const showList = () => {
    const q = search.value.trim().toLowerCase()
    const items = S.suppliers.filter((v) =>
      (!scope.value || v.clients[scope.value]) &&
      [v.name,v.baseUrl,v.keyEnv,...(v.catalog || []).map((m) => m.id)].join(' ').toLowerCase().includes(q))
    $('.supplier-list').innerHTML = items.map((v) =>
      `<a href="#suppliers/${esc(v.id)}" ${s.id === v.id ? 'aria-current="page"' : ''}>
        <span class="supplier-initial">${esc([...v.name][0].toUpperCase())}</span>
        <span><strong>${esc(v.name)}</strong><small>${v.missingKey ? '缺少密钥' : v.baseUrl ? (v.catalog?.length || 0) + ' 个模型' : '按客户端配置'}</small></span>
      </a>`).join('') || '<small>没有匹配的供应商</small>'
  }
  search.oninput = scope.onchange = showList
  showList()
  const list = $('.supplier-list')
  const current = list.querySelector('[aria-current]')
  if (current && list.scrollWidth > list.clientWidth)
    list.scrollLeft = current.offsetLeft - list.offsetLeft
  else if (first) current?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  const filter = $('#model-search')
  if (filter) {
    filter.oninput = () => { $('#model-results').innerHTML = modelRows(s, filter.value.trim().toLowerCase()) }
    filter.oninput()
  }
}

export const supplierActions = {
  'supplier-new': ({agent}) => supplierEditor({}, agent),
  'supplier-edit': () => supplierEditor(selected()),
  'supplier-copy': () => {
    const s = selected()
    return supplierEditor({ ...s, id: '', name: s.name + ' 副本' })
  },
  'supplier-apply': () => applySupplier(selected()),
  'supplier-remove': async () => {
    const s = selected()
    if (!await confirmAction('删除供应商？', '将移除「' + s.name + '」及其模型设置。已有调用记录和独立保存的密钥会保留。','删除')) return
    await request('suppliers/' + s.id, 'DELETE')
    refreshErrors.delete(s.id)
    navigateOrRefresh('suppliers')
    toast('已删除供应商')
  },
  'model-refresh': async (_, button) => {
    const feedback = $('#model-feedback')
    const id = selected().id
    feedback.hidden = false
    feedback.textContent = '正在获取模型…'
    button.disabled = true
    try {
      const s = await post('suppliers/' + id + '/models/refresh')
      refreshErrors.delete(id)
      feedback.hidden = true
      toast('已刷新，共 ' + s.catalog.length + ' 个模型')
      changed()
    } catch (err) {
      feedback.textContent = err.message + '。原有模型配置已保留。'
      refreshErrors.set(id, feedback.textContent)
    } finally {
      button.disabled = false
    }
  },
  'model-add': () => modelEditor(selected()),
  'model-edit': ({model}) => modelEditor(selected(), model),
  'model-default': async ({model}) => {
    const s = selected()
    await saveModels(s,s.models || [],s.defaultModel === model ? '' : model)
  },
  'model-remove': async ({model}) => {
    const s = selected()
    const note = s.defaultModel === model ? '它仍是供应商默认模型。' : ''
    if (!await confirmAction('移除手动配置？','移除「' + model + '」的手动参数。若供应商提供该模型，将恢复自动参数。' + note,'移除')) return
    await saveModels(s, s.models.filter((m) => m.id !== model), s.defaultModel)
  },
}
