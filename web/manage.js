import { icon } from './icons.js'
import {
  state as S,
  $,
  $$,
  esc,
  date,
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
import { clientInstall, clientActions } from './clients.js'
import { agentSelection, launchOptions, supplierOptions } from './fields.js'
import { modelSummary } from './model-options.js'
import { extensionEditor, skillPreview, transports } from './manage-forms.js'

const tabs = [
  ['profiles', '代理配置', 'agents', 'robot'],
  ['clients', '客户端', 'agents/clients', 'terminal'],
  ['mcp', 'MCP 服务', 'extensions', 'plug'],
  ['skill', '技能', 'extensions/skills', 'skill'],
]

function clientState(client) {
  if (!client) return badge('failed', '需更换代理')
  const label = client.available ? '已检测到程序' : client.problem ? '配置不可用' : '未找到程序'
  return `<span class="agent-state ${client.available ? 'ok' : ''}"><span class="dot"></span>${label}</span>`
}

// 清单并排展开各项，其余布局共用一份可定位的列表和详情。
export function collection(items, label, selectedId, describe, render, extension = false) {
  const serial = index => String(index + 1).padStart(2, '0')
  if (S.style === 'c') {
    return `<div class="manage-ledger">${items.map((item, i) =>
      `<article><span class="manage-number">${serial(i)}</span>${render(item)}</article>`).join('')}</div>`
  }
  const rows = items.map(item => ({ item, ...describe(item) }))
  if (S.style === 'e') rows.sort((a, b) => Number(b.pending) - Number(a.pending))
  const current = rows.find(row => row.item.id === selectedId) || rows[0]
  const pending = rows.filter(row => row.pending).length
  return `<div class="manage-collection">
    <div class="manage-list">
      <div class="row spread manage-list-head"><strong>${label}</strong>
        ${pending && S.style === 'e' ? badge('review', pending + ' 项待处理') : badge('', items.length)}</div>
      ${rows.map(({ item, mark, parts, status }, i) => {
        const id = esc(item.id)
        const link = S.page === 'suppliers'
        const selected = current.item === item
        const tag = link ? 'a' : 'button'
        const target = link ? `href="#suppliers/${id}" ${selected ? 'aria-current="page"' : ''}`
          : `type="button" aria-pressed="${selected}"`
        return `<div class="manage-item">${extension ? pickExtension(item) : ''}
          <${tag} ${target} data-inspect="${id}">
            ${S.style === 'b' ? `<span class="manage-number">${serial(i)}</span>` : mark}
            <span class="manage-caption"><strong>${esc(item.name)}</strong>
              <small>${parts.filter(Boolean).map(x => '<span>' + esc(x) + '</span>').join(S.style === 'd' ? icon('arrow', 13) : ' / ')}</small></span>
            ${status}${icon('right', 15)}
          </${tag}></div>`
      }).join('')}
    </div>
    <div class="manage-detail">${render(current.item)}</div>
  </div>`
}

function describe(item) {
  if (item.kind) {
    const clients = item.clients?.map(providerName) || []
    return {
      mark: `<span class="ext-icon ${item.kind}">${icon(item.kind === 'mcp' ? 'plug' : 'skill', 20)}</span>`,
      parts: S.style === 'd' ? [transports[item.transport] || '技能', ...clients] : [item.description || item.source],
      status: clients.length ? badge('done', clients.length + ' 个客户端') : badge('', '未启用'),
      pending: false,
    }
  }
  const profile = item.value
  const { client, supplier, model, needsModel } = agentSelection(profile || { provider: item.id })
  const pending = !client?.available || supplier?.missingKey || needsModel
  const version = client?.managed?.version
  const working = ['queued', 'running'].includes(client?.installation?.status)
  let status = !client ? badge('failed', '需更换代理') : working ? badge('running', '处理中')
    : !client.available ? badge('review', client.problem ? '配置不可用' : '未安装')
    : supplier?.missingKey ? badge('review', '缺少密钥') : needsModel ? badge('review', '缺少模型') : badge('done', '已检测')
  if (profile && S.project?.defaultProfileId === item.id) status = badge('running', '项目默认')
  return {
    mark: agentMark(profile ? profile.provider : item.id),
    parts: profile ? [providerName(profile.provider), model || (needsModel ? '待指定模型' : '客户端默认')]
      : [version ? 'v' + version : item.package, supplier?.name || '原生配置'],
    status, pending: !!pending,
  }
}

function profileCard(profile) {
  const v = profile.value
  const { client, supplier, endpoint, launch, model, modelOptions, needsModel } = agentSelection(v)
  const extra = modelSummary(v.provider, modelOptions)
  const current = S.project?.defaultProfileId === profile.id
  const attrs = `data-id="${esc(profile.id)}"`
  const names = kind => {
    const ids = new Set(v[kind + 'Ids'])
    if (!v[kind + 'Only'])
      for (const e of S.data.extensions) {
        if (e.kind === kind && e.clients?.includes(v.provider)) ids.add(e.id)
      }
    return [...ids].map(id => esc(byID(S.data.extensions, id)?.name || id)).join('、') || '未启用'
  }
  const state = supplier?.missingKey ? badge('failed', '缺少密钥') : clientState(client)
  const supplierName = esc(supplier?.name || '原生配置') + (v.supplierId ? '' : '<small>跟随默认</small>') + (endpoint?.clientProtocol ? '<small>按次转接</small>' : '')
  const launchName = esc(launch?.name || '自动查找') + (v.launchId ? '<small>固定方案</small>' : '<small>跟随默认</small>')
  const modelName = esc(model || (needsModel ? '使用前需指定模型' : '客户端默认')) +
    (v.model ? '<small>固定模型</small>' : model ? '<small>跟随' + (launch?.model ? '启动方案' : '供应商') + '</small>' : '')
  const title = `<div class="row wrap">${agentMark(v.provider)}<div class="agent-name"><h2>${esc(profile.name)}</h2>
      <small>${esc(providerName(v.provider))}</small></div>${current ? badge('done', '项目默认') : ''}</div>`
  const extensions = `<dt>MCP 服务</dt><dd>${names('mcp')}</dd><dt>技能</dt><dd>${names('skill')}</dd>
    <dt>常用指令</dt><dd class="profile-instructions">${esc(v.instructions || '未填写')}</dd>`
  const actions = `<div class="actions wrap">
    ${button('profile-edit', client ? '编辑配置' : '更换代理', 'edit', S.style === 'a' ? 'btn compact' : 'btn primary', attrs)}
    ${client ? button('profile-copy', '复制', 'copy', 'btn compact', attrs) : ''}
    ${client && S.project && !current ? button('profile-default', '设为项目默认', '', 'text-btn', attrs) : ''}</div>`
  if (S.style === 'a') return `<section class="profile-row">
    <div>${title}</div><div>${supplierName}<div>${launchName}</div></div>
    <div>${modelName}<div><small>${esc(extra)}</small></div></div>${actions}
    <details><summary>扩展和指令</summary><dl class="agent-summary">${extensions}</dl></details>${state}</section>`
  return `<section class="agent-panel" aria-label="${esc(profile.name)}">
    <div class="row spread">${title}${state}</div>
    <dl class="agent-summary">
      <dt>供应商</dt><dd>${supplierName}</dd><dt>启动方案</dt><dd>${launchName}</dd>
      <dt>主模型</dt><dd>${modelName}</dd>${extra ? `<dt>模型设置</dt><dd>${esc(extra)}</dd>` : ''}
      ${extensions}
    </dl>${actions}
  </section>`
}

let quotas = []

function quotaSummary(provider) {
  const reports = quotas.filter(v => v.provider === provider)
  if (!reports.length) return '可用额度未上报'
  return reports.map(v => {
    const available = v.usedPercent != null ? (v.minutes ? v.minutes + ' 分钟内' : '') + '剩余 ' + Math.max(0, 100 - v.usedPercent) + '%' : v.text
    const reset = v.resetsAt ? ' · 预计恢复 ' + date(v.resetsAt * 1000) : ''
    return `<div>${actionLink('agent-calls/' + v.stepId, v.supplier + ' / ' + v.launch, '', 'text-btn')} · ${esc(available + reset)}<small> 上报于 ${date(v.observedAt)}</small></div>`
  }).join('')
}

export async function refreshQuotas(main) {
  quotas = await request('agent-quotas')
  for (const el of main.querySelectorAll('[data-quota]')) el.innerHTML = quotaSummary(el.dataset.quota)
}

function clientCard(a) {
  const { supplier, model, modelOptions, needsModel } = agentSelection({ provider: a.id })
  const extra = modelSummary(a.id, modelOptions)
  const attrs = `data-agent="${a.id}"`
  const profiles = S.profiles.filter(p => p.value.provider === a.id)
  const projects = S.projects.filter(project => byID(profiles, project.defaultProfileId))
  return `<section class="agent-panel" aria-label="${esc(a.name)}">
    <div class="row spread"><div class="row">${agentMark(a.id)}<h2>${esc(a.name)}</h2></div>${clientState(a)}</div>
    <div class="client-columns"><div class="stack">
      ${clientInstall(a)}
      ${button('setup', '登录与密钥', 'keyboard', 'btn compact', attrs)}
      <dl class="agent-summary">
        <dt>额度记录</dt><dd data-quota="${esc(a.id)}">${quotaSummary(a.id)}</dd>
        <dt>代理配置</dt><dd>${profiles.map(p => esc(p.name)).join('、') || '无'}</dd>
        <dt>默认使用的项目</dt><dd>${projects.map(p => esc(p.name)).join('、') || '无'}</dd>
      </dl>
    </div><div class="stack">
    <div class="client-setting field"><label for="supplier-${a.id}">默认供应商</label>
      <select data-supplier="${a.id}" id="supplier-${a.id}" aria-label="${esc(a.name)} 默认供应商">
        ${option('', '使用客户端原生配置', a.defaultSupplierId)}${supplierOptions(a.id, a.defaultSupplierId)}</select>
      ${button('supplier-new', '添加供应商', 'plus', 'btn compact', attrs)}</div>
    <div class="client-setting field"><label for="launch-${a.id}">启动方案</label>
      <select data-launch="${a.id}" id="launch-${a.id}" aria-label="${esc(a.name)} 启动方案" ${a.launches.items.length ? '' : 'disabled'}>${launchOptions(a.launches)}</select>
      ${button('launch-edit', a.launches.items.length ? '管理方案' : '新建方案', a.launches.items.length ? 'settings' : 'plus', 'btn compact', attrs)}</div>
    ${extra ? `<small class="model-info">${esc(extra)}</small>` : ''}
    <div class="row spread"><small class="${supplier?.missingKey ? 'danger-text' : ''}">${
      supplier?.missingKey
        ? button('key-edit', '配置缺少的密钥 ' + esc(supplier.keyEnv), '', 'text-btn', `data-name="${esc(supplier.keyEnv)}"`)
        : model
          ? '默认模型　' + esc(model)
          : needsModel ? '使用前需指定模型' : '使用客户端默认模型'
    }</small></div></div></div>
  </section>`
}

const pickExtension = item => `<input type="checkbox" class="pick-ext" value="${esc(item.id)}" aria-label="选择 ${esc(item.name)}">`

function extensionRow(item) {
  const mcp = item.kind === 'mcp'
  const attrs = `data-ext="${esc(item.id)}"`
  const transport = transports[item.transport]
  return `<section class="extension-row" aria-label="${esc(item.name)}">
    ${['d', 'e'].includes(S.style) ? '' : pickExtension(item)}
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
        aria-label="${esc(item.name + ' / ' + a.name)}" ${disabled ? 'disabled title="Codex 不支持 SSE"' : ''}>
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

const cards = { profiles: profileCard, clients: clientCard, skill: extensionRow, mcp: extensionRow }

function resultList(tab, items, selected) {
  if (!items.length)
    return empty(
      'search',
      '没有匹配的结果',
      '请尝试其他名称或调整筛选条件。',
      button('manage-reset', '清除筛选')
    )
  const extensions = tab === 'mcp' || tab === 'skill'
  const label = tabs.find(t => t[0] === tab)[1]
  const all = '<input type="checkbox" id="pick-all" aria-label="全选当前结果">'
  if (extensions && ['a', 'b'].includes(S.style))
    return `<div class="extension-list">
      <div class="extension-head">${all}
        <span>${label}（${items.length}）</span><span>默认启用的客户端</span><span>操作</span></div>
      ${items.map(extensionRow).join('')}</div>`
  if (tab === 'profiles' && S.style === 'a')
    return `<div class="profile-table">
      <div class="profile-row"><b>代理配置</b><b>供应商与启动方案</b><b>主模型</b><b>操作</b></div>
      ${items.map(profileCard).join('')}</div>`
  return (extensions ? `<div class="row pick-row">${all}<label for="pick-all">全选当前结果</label></div>` : '') +
    collection(items, label, selected, describe, cards[tab], extensions)
}

const picked = () => $$('.pick-ext:checked').map((el) => el.value)
function updateBatch() {
  const batch = $('[data-do=extension-batch]')
  if (!batch) return
  const count = picked().length
  const all = $('#pick-all')
  if (all) {
    all.checked = count > 0 && count === $$('.pick-ext').length
    all.indeterminate = !!count && !all.checked
  }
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
  const signature = JSON.stringify([S.style, tab, data, S.projects, S.project?.id, S.suppliers])
  if (!first && renderedData === signature && $('#agent-center')) return
  renderedData = signature
  const [, name, , glyph] = tabs.find((t) => t[0] === tab)
  const query = first ? '' : $('#manage-search')?.value || ''
  const filter = first ? '' : $('#manage-client')?.value || ''
  const selection = first ? [] : picked()
  const previous = first ? null : $('.manage-list [aria-pressed=true]')?.dataset.inspect
  const initial = previous || (tab === 'profiles' ? S.project?.defaultProfileId : null)
  const active = document.activeElement
  const openLogs = $$('.install-log[open]').map((el) => el.dataset.agent)
  const actions = {
    profiles: button('profile-new', '新建代理配置', 'plus', 'btn primary'),
    clients: actionLink('suppliers', '管理供应商', 'layers') + button('reload', '重新检测', 'refresh'),
  }
  const hint = {
    profiles: '配置可跨项目使用，每个项目可以设置一份默认配置。',
    clients: '默认设置对新对话生效，已有会话沿用原配置。默认无人值守时，代理可直接运行命令、修改文件，访问范围取决于后台进程或容器的权限。开启 Codex 实时交互后，部分操作需要你单独批准。',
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
    clients: ['未检测到客户端', '请重新检测。'],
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
    <div class="manage-nav row spread wrap"><div class="tabs manage-tabs" role="navigation" aria-label="代理中心">${tabs
      .map(
        ([id, label, link, iconName]) =>
          `<a href="#${link}" ${tab === id ? 'aria-current="page"' : ''}>${icon(iconName, 16)}${label}<small>${data[id].length}</small></a>`
      )
      .join('')}</div>
    ${S.project ? button('project-edit', esc(S.project.name) + ' 默认代理　' + esc(byID(S.profiles, S.project.defaultProfileId)?.name || '暂未设置'), 'flag', 'text-btn') : ''}</div>
    <p class="manage-intro hint">${hint[tab]}</p>
    ${
      data[tab].length && tab !== 'clients'
        ? `<div class="manage-filters row wrap">
      <label class="search">${icon('search', 16)}<input type="search" id="manage-search" aria-label="搜索${name}" placeholder="搜索${name}" value="${esc(query)}"></label>
      <select id="manage-client" aria-label="按客户端筛选">${option('', '全部客户端', filter)}
        ${S.providers.map((a) => option(a.id, (extensions ? '已启用 ' : '') + a.name, filter)).join('')}
        ${extensions ? option('none', '均未启用', filter) : ''}</select>
      ${extensions ? button('extension-batch', '批量设置', '', 'btn compact', 'disabled') : ''}</div>`
        : ''
    }
    <div id="manage-results" class="manage-${tab}"></div></div>`
  const results = $('#manage-results'),
    search = $('#manage-search'),
    scope = $('#manage-client')
  function renderItems() {
    const selected = results.querySelector('[aria-pressed=true][data-inspect]')?.dataset.inspect || initial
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
    results.innerHTML = data[tab].length ? resultList(tab, items, selected) : empty(glyph, ...blank[tab])
    if (extensions) updateBatch()
  }
  renderItems()
  results.onclick = e => {
    const target = e.target.closest('[data-inspect]')
    if (!target || target.getAttribute('aria-pressed') === 'true') return
    results.querySelector('[data-inspect][aria-pressed=true]').setAttribute('aria-pressed', 'false')
    target.setAttribute('aria-pressed', 'true')
    results.querySelector('.manage-detail').innerHTML = cards[tab](byID(data[tab], target.dataset.inspect))
  }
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
  if (tab === 'clients')
    results.onchange = async ({ target: el }) => {
      if (!el.dataset.supplier) return
      const client = byID(S.providers, el.dataset.supplier)
      try {
        await setDefault(client.id, el.value)
      } catch (err) {
        el.value = client.defaultSupplierId || ''
        el.dispatchEvent(new Event('input', { bubbles: true }))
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
    $('#manage-client').dispatchEvent(new Event('change', { bubbles: true }))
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
