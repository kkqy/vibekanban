import { icon } from './icons.js'
import {
  state as S,
  $,
  $$,
  esc,
  byID,
  providerName,
  option,
  agentMark,
  badge,
  empty,
  button,
  iconButton,
  actionLink,
  request,
  changed,
  toast,
  select,
  modalForm,
} from './ui.js'
import { projectPicker } from './board.js'
import { clientInstall, clientActions } from './clients.js'
import { agentSelection, launchOptions, supplierOptions } from './fields.js'
import { modelSummary } from './model-options.js'
import { extensionEditor, skillPreview, transports } from './manage-forms.js'

const tabs = [
  ['profiles', '代理配置', 'agents', 'robot'],
  ['clients', '客户端', 'agents/clients', 'terminal'],
  ['mcp', 'MCP 服务', 'extensions', 'plug'],
  ['skill', 'Skills', 'extensions/skills', 'skill'],
]

function clientState(client) {
  if (!client) return badge('failed', '需更换代理')
  const label = client.available ? '已检测到程序' : client.problem ? '配置不可用' : '未找到程序'
  return `<span class="agent-state ${client.available ? 'ok' : ''}"><span class="dot"></span>${label}</span>`
}

function profileCard(profile) {
  const v = profile.value
  const { client, supplier, endpoint, launch, model, modelOptions, needsModel } = agentSelection(v)
  const extra = modelSummary(v.provider, modelOptions)
  const current = S.project?.defaultProfileId === profile.id
  const attrs = `data-id="${esc(profile.id)}"`
  const count = (kind) => {
    const ids = new Set(v[kind + 'Ids'])
    if (!v[kind + 'Only'])
      for (const e of S.data.extensions) {
        if (e.kind === kind && e.clients?.includes(v.provider)) ids.add(e.id)
      }
    return ids.size
  }
  const status = supplier?.missingKey
    ? badge('failed', '缺少密钥')
    : v.launchId && v.launchId !== client?.launches.activeId
      ? badge('', '固定启动方案')
      : clientState(client)
  return `<section class="panel agent-panel" aria-label="${esc(profile.name)}">
    <div class="row">${agentMark(v.provider)}<div class="agent-name"><h2>${esc(profile.name)}</h2>
      <small>${esc(providerName(v.provider))}</small></div>
      ${current ? badge('done', '项目默认') : ''}</div>
    <dl class="agent-summary">
      <dt>供应商</dt><dd>${esc(supplier?.name || '原生配置')}${v.supplierId ? '' : '<small>跟随默认</small>'}${endpoint?.clientProtocol ? '<small>按次转接</small>' : ''}</dd>
      <dt>启动方案</dt><dd>${esc(launch?.name || '自动查找')}${v.launchId ? '' : '<small>跟随默认</small>'}</dd>
      <dt>主模型</dt><dd>${esc(model || (needsModel ? '使用前需指定模型' : '客户端默认'))}${!v.model && model ? '<small>跟随' + (launch?.model ? '启动方案' : '供应商') + '</small>' : ''}</dd>
      ${extra ? `<dt>模型设置</dt><dd>${esc(extra)}</dd>` : ''}
      <dt>扩展</dt><dd>${count('mcp')} 个 MCP 服务 · ${count('skill')} 项技能</dd>
    </dl>
    <div class="row spread">${status}<div class="actions">
    ${client && S.project && !current ? button('profile-default', '设为默认', '', 'text-btn', attrs) : ''}
    ${client ? iconButton('profile-copy', '复制代理配置', 'copy', attrs) : ''}
    ${button('profile-edit', client ? '编辑' : '更换代理', 'edit', 'btn compact', attrs)}</div></div>
  </section>`
}

function clientCard(a) {
  const { supplier, model, modelOptions, needsModel } = agentSelection({ provider: a.id })
  const extra = modelSummary(a.id, modelOptions)
  const attrs = `data-agent="${a.id}"`
  return `<section class="panel agent-panel" aria-label="${esc(a.name)}">
    <div class="row spread"><div class="row">${agentMark(a.id)}<h2>${esc(a.name)}</h2></div>${clientState(a)}</div>
    ${clientInstall(a)}
    <div class="client-setting"><label for="supplier-${a.id}">默认供应商</label>
      <select data-supplier="${a.id}" id="supplier-${a.id}" aria-label="${esc(a.name)} 默认供应商">
        ${option('', '使用客户端原生配置', a.defaultSupplierId)}${supplierOptions(a.id, a.defaultSupplierId)}</select>
      ${button('supplier-new', '添加供应商', 'plus', 'btn', attrs)}</div>
    <div class="client-setting"><label for="launch-${a.id}">启动方案</label>
      <select data-launch="${a.id}" id="launch-${a.id}" aria-label="${esc(a.name)} 启动方案" ${a.launches.items.length ? '' : 'disabled'}>${launchOptions(a.launches)}</select>
      ${button('launch-edit', a.launches.items.length ? '管理方案' : '新建方案', a.launches.items.length ? 'settings' : 'plus', 'btn', attrs)}</div>
    ${extra ? `<small class="model-info">${esc(extra)}</small>` : ''}
    <div class="row spread"><small class="${supplier?.missingKey ? 'danger-text' : ''}">${
      supplier?.missingKey
        ? button('key-edit', '配置缺少的密钥 ' + esc(supplier.keyEnv), '', 'text-btn', `data-name="${esc(supplier.keyEnv)}"`)
        : model
          ? '默认模型 · ' + esc(model)
          : needsModel ? '使用前需指定模型' : '使用客户端默认模型'
    }</small>
      ${button('setup', '登录与密钥', '', 'text-btn', attrs)}</div>
  </section>`
}

function extensionRow(item) {
  const mcp = item.kind === 'mcp'
  const attrs = `data-ext="${esc(item.id)}"`
  const transport = transports[item.transport]
  return `<section class="extension-row" aria-label="${esc(item.name)}">
    <input type="checkbox" class="pick-ext" value="${esc(item.id)}" aria-label="选择 ${esc(item.name)}">
    <div class="extension-main row">
      <span class="ext-icon ${item.kind}">${icon(mcp ? 'plug' : 'skill', 21)}</span>
      <div class="agent-name"><div class="row wrap"><h2>${esc(item.name)}</h2>${mcp ? badge('', transport) : ''}</div>
        ${item.description && item.description !== transport ? `<p>${esc(item.description)}</p>` : ''}
        <span class="source" title="${esc(item.source)}">${esc(item.source)}</span></div>
    </div>
    <div class="client-toggles">${S.providers
      .map((a) => {
        const active = item.clients?.includes(a.id) || false
        const disabled = item.transport === 'sse' && a.id === 'codex'
        return `<button type="button" data-do="extension-toggle" ${attrs} data-agent="${a.id}" aria-pressed="${active}"
        aria-label="${esc(item.name + ' · ' + a.name)}" ${disabled ? 'disabled title="Codex 不支持 SSE"' : ''}>
        ${icon(active ? 'check' : 'plus', 14)}${esc(a.name)}</button>`
      })
      .join('')}</div>
    <div class="actions">
      ${mcp ? button('test', '测试连接', 'activity', 'btn compact', attrs) : button('skill-preview', '预览', 'eye', 'btn compact', attrs)}
      ${iconButton('extension-edit', '编辑' + (mcp ? '服务' : '技能'), 'edit', attrs)}
      ${iconButton('remove-ext', '移除' + (mcp ? '服务' : '技能'), 'trash', attrs)}
    </div>
  </section>`
}

function resultList(tab, items) {
  if (!items.length)
    return empty(
      'search',
      '没有匹配的结果',
      '请尝试其他名称或调整筛选条件。',
      button('manage-reset', '清除筛选')
    )
  if (tab === 'mcp' || tab === 'skill')
    return `<div class="extension-list">
    <div class="extension-head"><input type="checkbox" id="pick-all" aria-label="全选当前结果">
      <span>${tab === 'mcp' ? 'MCP 服务' : '技能'} · ${items.length}</span><span>默认启用的客户端</span><span>操作</span></div>
    ${items.map(extensionRow).join('')}</div>`
  const card = { profiles: profileCard, clients: clientCard }[tab]
  return `<div class="agent-grid ${tab === 'clients' ? 'client-grid' : ''}">${items.map(card).join('')}</div>`
}

const picked = () => $$('.pick-ext:checked').map((el) => el.value)
function updateBatch() {
  const all = $('#pick-all')
  if (!all) return
  const count = picked().length
  all.checked = count > 0 && count === $$('.pick-ext').length
  all.indeterminate = !!count && !all.checked
  const batch = $('[data-do=extension-batch]')
  batch.disabled = !count
  batch.textContent = count ? `批量设置 (${count})` : '批量设置'
}

let renderedData
export function renderManager(main, first) {
  const extensions = S.page === 'extensions'
  const tab = extensions
    ? S.id === 'skills'
      ? 'skill'
      : 'mcp'
    : S.id === 'clients'
      ? S.id
      : 'profiles'
  const data = {
    profiles: S.profiles,
    clients: S.providers,
    mcp: S.data.extensions.filter((e) => e.kind === 'mcp'),
    skill: S.data.extensions.filter((e) => e.kind === 'skill'),
  }
  const signature = JSON.stringify([tab, data, S.projects, S.project?.id, S.suppliers])
  if (!first && renderedData === signature && $('#agent-center')) return
  renderedData = signature
  const [, name, , glyph] = tabs.find((t) => t[0] === tab)
  const query = first ? '' : $('#manage-search')?.value || ''
  const filter = first ? '' : $('#manage-client')?.value || ''
  const selection = first ? [] : picked()
  const active = document.activeElement
  const openLogs = $$('.install-log[open]').map((el) => el.dataset.agent)
  const actions = {
    profiles: button('profile-new', '新建代理配置', 'plus', 'btn primary'),
    clients: actionLink('suppliers', '管理供应商', 'layers') + button('reload', '重新检测', 'refresh'),
  }
  const hint = {
    profiles: '配置可跨项目使用，每个项目可以设置一份默认配置。',
    clients: '默认设置对新对话生效，已有会话沿用原配置。代理运行本机命令、修改文件时无需确认，可访问的范围取决于后台进程或容器的权限。',
    mcp: '点击客户端名称即可切换默认启用状态。只影响看板发起的调用。',
    skill: '启用后，看板会在调用对应客户端时附加技能指令。',
  }
  const controls = extensions
    ? button('import', '导入扩展', 'download') +
      button(
        'extension-new',
        tab === 'mcp' ? '新建服务' : '新建技能',
        'plus',
        'btn primary',
        `data-kind="${tab}"`
      )
    : actions[tab]
  const blank = {
    profiles: [
      '还没有代理配置',
      '先检查客户端，再选择供应商、模型和扩展。',
      actionLink('agents/clients', '查看客户端', 'terminal'),
    ],
    mcp: [
      '还没有 MCP 服务',
      '可导入已有客户端的配置，也可以手动添加本地命令或远程服务。',
      button('import', '从已有代理导入', 'download'),
    ],
    skill: [
      '还没有技能',
      '从本机扫描、上传 SKILL.md 或直接编写技能指令。',
      button('import', '从已有代理导入', 'download'),
    ],
  }
  main.innerHTML = `<div id="agent-center">
    <div class="page-title"><h1>代理中心</h1><div class="actions">${controls}</div></div>
    <div class="tabs manage-tabs" role="navigation" aria-label="代理中心">${tabs
      .map(
        ([id, label, link, iconName]) =>
          `<a href="#${link}" ${tab === id ? 'aria-current="page"' : ''}>${icon(iconName, 16)}${label}<small>${data[id].length}</small></a>`
      )
      .join('')}</div>
    <div class="manage-intro row wrap">${tab === 'profiles' && S.project ? projectPicker() : ''}<p class="hint">${hint[tab]}</p></div>
    ${
      data[tab].length && tab !== 'clients'
        ? `<div class="manage-filters row wrap">
      <label class="search">${icon('search', 16)}<input type="search" id="manage-search" aria-label="搜索${name}" placeholder="搜索${name}" value="${esc(query)}"></label>
      <select id="manage-client" aria-label="按客户端筛选">${option('', '全部客户端', filter)}
        ${S.providers.map((a) => option(a.id, (extensions ? '已启用 · ' : '') + a.name, filter)).join('')}
        ${extensions ? option('none', '均未启用', filter) : ''}</select>
      ${extensions ? button('extension-batch', '批量设置', '', 'btn compact', 'disabled') : ''}</div>`
        : ''
    }
    <div id="manage-results"></div></div>`
  const results = $('#manage-results'),
    search = $('#manage-search'),
    scope = $('#manage-client')
  function renderItems() {
    const client = scope?.value
    const needle = search?.value.trim().toLowerCase()
    const items = data[tab].filter((it) => {
      if (client) {
        if (tab === 'profiles' && it.value.provider !== client) return false
        if (extensions && (client === 'none' ? it.clients?.length : !it.clients?.includes(client)))
          return false
      }
      if (!needle) return true
      const fields = [it.name, it.source, it.description, it.transport, it.keyEnv]
      if (tab === 'profiles') {
        const { client, supplier, launch, model, modelOptions } = agentSelection(it.value)
        fields.push(client?.name, supplier?.name, launch?.name, model, ...Object.values(modelOptions))
      }
      return fields.join(' ').toLowerCase().includes(needle)
    })
    results.innerHTML = data[tab].length ? resultList(tab, items) : empty(glyph, ...blank[tab])
    if (extensions) updateBatch()
  }
  renderItems()
  if (tab === 'clients') {
    for (const log of $$('.install-log')) log.open = openLogs.includes(log.dataset.agent)
    if (!first && active?.closest('.client-install'))
      $$('[data-do][data-agent]').find((el) => el.dataset.do === active.dataset.do && el.dataset.agent === active.dataset.agent)?.focus({preventScroll:true})
  }
  if (search) {
    search.oninput = scope.onchange = renderItems
    if (!first && active?.id === 'manage-search') {
      search.focus({ preventScroll: true })
      search.setSelectionRange(active.selectionStart, active.selectionEnd)
    }
  }
  if (extensions) {
    for (const box of $$('.pick-ext')) box.checked = selection.includes(box.value)
    updateBatch()
    results.onchange = ({ target }) => {
      if (target.id === 'pick-all') for (const box of $$('.pick-ext')) box.checked = target.checked
      updateBatch()
    }
    if (!first && active?.dataset.do === 'extension-toggle')
      $$('[data-do=extension-toggle]')
        .find((b) => b.dataset.ext === active.dataset.ext && b.dataset.agent === active.dataset.agent)
        ?.focus({ preventScroll: true })
  }
  for (const el of $$('[data-supplier]'))
    el.onchange = async () => {
      const client = byID(S.providers, el.dataset.supplier)
      try {
        await setDefault(client.id, el.value)
      } catch (err) {
        el.value = client.defaultSupplierId
        toast(err.message, true)
      }
    }
}

async function setDefault(agent, id) {
  await request('providers/' + agent + '/supplier', 'PUT', { supplierId: id })
  toast(providerName(agent) + ' 已切换为' + (byID(S.suppliers, id)?.name || '客户端原生配置'))
  changed()
}
async function activate(ids, client, enabled) {
  await request('extensions/activation', 'PUT', { ids, client, enabled })
  toast(`已为 ${providerName(client)} ${enabled ? '启用' : '停用'} ${ids.length} 项扩展`)
  changed()
}

export const manageActions = {
  ...clientActions,
  'manage-reset': () => {
    $('#manage-search').value = ''
    $('#manage-client').value = ''
    $('#manage-search').oninput()
    $('#manage-search').focus()
  },
  'extension-new': ({ kind }) => extensionEditor(kind),
  'extension-edit': async ({ ext }) => {
    const item = await request('extensions/' + encodeURIComponent(ext))
    extensionEditor(item.kind, item)
  },
  'skill-preview': ({ ext }) => skillPreview(ext),
  'extension-toggle': async ({ ext, agent }, el) => {
    const enabled = el.getAttribute('aria-pressed') !== 'true'
    await activate([ext], agent, enabled)
    el.setAttribute('aria-pressed', enabled)
  },
  'extension-batch': () => {
    const ids = picked()
    const selected = $('#manage-client').value
    modalForm(
      '批量设置',
      `<p>已选择 ${ids.length} 项扩展，保留其他客户端的设置。</p>` +
        select('agent', '客户端', S.providers.map((a) => option(a.id, a.name, selected)).join('')) +
        select('operation', '操作', option('on', '默认启用') + option('off', '停用')),
      '应用设置',
      async (data) => {
        await activate(ids, data.get('agent'), data.get('operation') === 'on')
        for (const box of $$('.pick-ext')) box.checked = false
        updateBatch()
      }
    )
  },
}
