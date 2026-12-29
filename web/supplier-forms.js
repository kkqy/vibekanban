import {
  state as S, $, esc, input, select, option, check, modalForm, request, post, toast, byID,
  changed, navigateOrRefresh,
} from './ui.js'
import { sectionEditor } from './manage-forms.js'
import { effortField, modelFields, readModelFields } from './model-options.js'

export const protocols = {
  responses: 'OpenAI Responses',
  openai: 'OpenAI Chat Completions',
  anthropic: 'Anthropic Messages',
  gemini: 'Gemini API',
}
export const refreshErrors = new Map()
const templates = [
  ['OpenAI', 'https://api.openai.com/v1', ['responses', 'openai']],
  ['Anthropic', 'https://api.anthropic.com', ['anthropic']],
  ['Google Gemini', 'https://generativelanguage.googleapis.com', ['gemini']],
  ['CLIProxyAPI', 'http://127.0.0.1:8317', Object.keys(protocols)],
  ['多协议网关', '', Object.keys(protocols)],
]
const shortProtocol = { responses: 'Responses', openai: 'Chat', anthropic: 'Messages', gemini: 'Gemini' }

export function clientRoute(provider, selected, openCode) {
  if (provider.id === 'opencode') return { protocol: openCode || selected[0] }
  const protocol = provider.protocols[0]
  return selected.includes(protocol) ? { protocol } : { protocol: selected[0], clientProtocol: protocol }
}

export function routeLabel({ protocol, clientProtocol }) {
  return clientProtocol
    ? '按次转接 ' + shortProtocol[clientProtocol] + ' → ' + shortProtocol[protocol]
    : '原生直连 ' + shortProtocol[protocol]
}

const protocolOptions = (values, chosen) => values.map((id) => option(id, protocols[id], chosen)).join('')
const modelOptions = (s) => (s.catalog || []).map((m) => option(m.id, m.name ? m.id + '（' + m.name + '）' : m.id)).join('')

export async function supplierEditor(s = {}, preferred) {
  const keys = await request('settings/keys')
  const legacy = s.clients && !s.baseUrl
  const overrides = legacy ? s.clients : s.overrides || {}
  const routes = Object.values(overrides)
  const enabled = s.protocols || (legacy ? [...new Set(routes.map((ep) => ep.protocol))] :
    [byID(S.providers, preferred)?.protocols[0] || 'responses'])
  const base = s.baseUrl || routes[0]?.baseUrl || ''
  const auth = s.auth || (legacy && overrides.claude?.auth) || 'api-key'
  const authOptions = (value) => option('api-key', 'API Key（x-api-key）', value) + option('bearer', 'Bearer（Authorization）', value)
  const form = modalForm(
    s.id ? '编辑供应商' : '添加供应商',
    (!s.id ? `<div class="source-presets row wrap"><small>快速填写</small>${templates.map(([name], i) =>
      `<button type="button" class="btn compact" data-preset="${i}">${name}</button>`).join('')}</div>` : '') +
    input('name', '供应商名称', s.name, 'required autofocus placeholder="例如团队网关"') +
    input('baseUrl', '接口地址', base, 'required type="url" placeholder="https://api.example.com/v1" spellcheck="false"',
      '填写接口根地址，保存后自动获取模型。') +
    select('primary', '主要协议', protocolOptions(Object.keys(protocols), enabled[0])) +
    select('keyMode', '访问密钥',
      option('new', '输入新密钥', !s.id && !s.keyEnv ? 'new' : '') +
      option('ref', '引用已有密钥或环境变量', s.keyEnv ? 'ref' : '') +
      option('none', '无需密钥', s.id && !s.keyEnv ? 'none' : '')) +
    input('apiKey', 'API 密钥', '', 'type="password" autocomplete="new-password" placeholder="粘贴密钥"', '单独保存在服务端，可在系统设置中管理。') +
    input('keyEnv', '密钥名称', s.keyEnv, 'list="known-keys" autocomplete="off" spellcheck="false" placeholder="例如 TEAM_API_KEY"') +
    `<datalist id="known-keys">${keys.map((key) => option(key.name, key.saved ? '已保存' : key.environment ? '环境变量' : '待配置')).join('')}</datalist>` +
    `<div class="field"><b>其他兼容协议</b><div class="enabled-clients">${Object.entries(protocols).map(([id, name]) =>
      check('protocols', name, enabled.slice(1).includes(id), `value="${id}"`)).join('')}</div>
      <small>只勾选供应商本身支持的协议。协议不匹配时，每次调用会通过本机转接到主要协议。</small>
      <div id="compatible" aria-live="polite"></div></div>` +
    select('auth', 'Anthropic 认证方式', authOptions(auth)) +
    input('defaultModel', '默认模型', s.defaultModel, 'list="known-models" placeholder="留空时按协议自动选择" spellcheck="false"') +
    `<datalist id="known-models">${modelOptions(s)}</datalist>
    <fieldset class="supplier-options"><legend>按客户端调整</legend>
      <p class="hint">可分别设置模型和接口地址。留空使用统一设置。转接时填写供应商对应协议的接口根地址。</p>
      ${S.providers.map((p) => {
        const ep = overrides[p.id] || {}
        return `<details name="supplier-client" data-client="${p.id}" ${preferred === p.id ? 'open' : ''}>
          <summary>${esc(p.name)}${overrides[p.id] ? '（已单独设置）' : ''}</summary>
          ${modelFields(p.id, { model: ep.models?.[0], modelOptions: ep.modelOptions }, '默认模型', 'known-models')}
          ${p.id === 'opencode' ? select('opencode-protocol', 'OpenCode 协议', '') : ''}
          ${p.id === 'claude' ? select('claude-auth', 'Claude Code 认证方式',
            option('', '跟随供应商') + authOptions(s.overrides?.claude?.auth)) : ''}
          ${input(p.id + '-address', p.name + ' 接口地址', ep.baseUrl, 'type="url" placeholder="使用统一地址" spellcheck="false"')}
        </details>`
      }).join('')}</fieldset>`,
    '保存并获取模型',
    async (data, node) => {
      const chosen = [data.get('primary'), ...data.getAll('protocols')]
      const clients = {}
      for (const p of S.providers) {
        const { model, modelOptions } = readModelFields(node.querySelector(`[data-client="${p.id}"]`))
        const address = data.get(p.id + '-address')?.trim()
        const { protocol } = clientRoute(p, chosen, data.get('opencode-protocol'))
        const clientAuth = p.id === 'claude' && data.get('claude-auth')
        if (model || modelOptions || address || clientAuth || p.id === 'opencode' && protocol !== chosen[0]) {
          const models = model ? [model, ...(overrides[p.id]?.models?.slice(1) || [])] : []
          clients[p.id] = { protocol, baseUrl: address, models, modelOptions }
          if (clientAuth) clients[p.id].auth = clientAuth
        }
      }
      const models = [...(s.models || [])]
      if (legacy) {
        const ids = new Set(routes.flatMap((ep) => ep.models))
        for (const id of ids) models.push({ id })
      }
      const body = {
        name: data.get('name'), baseUrl: data.get('baseUrl'), protocols: chosen,
        keyEnv: data.get('keyEnv') || '', apiKey: data.get('apiKey') || '', auth: data.get('auth') || '',
        defaultModel: data.get('defaultModel'), models, overrides: clients,
      }
      const submit = node.querySelector('[type=submit]')
      submit.textContent = '正在保存并获取模型…'
      try {
        const saved = s.id ? await request('suppliers/' + s.id, 'PUT', body) : await post('suppliers', body)
        if (saved.refreshError) refreshErrors.set(saved.id, saved.refreshError)
        else refreshErrors.delete(saved.id)
        if (node.isConnected) $('#modal').close()
        if (!s.id && $('#supplier-search')) {
          $('#supplier-search').value = ''
          $('#supplier-filter').value = ''
        }
        navigateOrRefresh('suppliers/' + saved.id)
        if (saved.refreshError) toast('供应商已保存。' + saved.refreshError, true)
        else if (saved.missingKey) toast('已保存。请先配置 ' + saved.keyEnv + '，再刷新模型。')
        else toast('已保存供应商，可选模型 ' + (saved.catalog?.length || 0) + ' 个')
      } finally {
        submit.textContent = '保存并获取模型'
      }
    }, 'editor management-editor supplier-editor'
  )
  sectionEditor(form, [
    ['接口地址', 'network', '.source-presets, .field:has([name=name], [name=baseUrl])'],
    ['协议与认证', 'plug', '.field:has([name=primary], [name=protocols], [name=auth])'],
    ['访问密钥', 'keyboard', '.field:has([name=keyMode], [name=apiKey], [name=keyEnv]), #known-keys'],
    ['模型与客户端', 'cube', '.field:has([name=defaultModel]), #known-models, .supplier-options'],
  ])
  const fields = form.elements
  $('#modal').addEventListener('close', () => form.reset(), { once: true })
  const extra = [...form.querySelectorAll('[name=protocols]')]
  const openCode = fields['opencode-protocol']
  const toggle = (field, active, required = true) => {
    field.closest('.field').hidden = field.disabled = !active
    field.required = active && required
  }
  function update() {
    toggle(fields.keyEnv, fields.keyMode.value === 'ref')
    toggle(fields.apiKey, fields.keyMode.value === 'new')
    const primary = fields.primary.value
    const selected = [primary]
    for (const box of extra) {
      box.closest('.check-line').hidden = box.disabled = box.value === primary
      if (!box.disabled && box.checked) selected.push(box.value)
    }
    toggle(fields.auth, selected.includes('anthropic'))
    toggle(fields['claude-auth'], selected.includes('anthropic'), false)
    const chosen = openCode.options.length ? openCode.value : overrides.opencode?.protocol
    openCode.innerHTML = option('', '跟随主要协议', chosen) + protocolOptions(selected.slice(1), chosen)
    form.querySelector('#compatible').innerHTML = S.providers.map((p) => {
      const route = clientRoute(p, selected, openCode.value)
      return `<small><b>${esc(p.name)}</b> ${routeLabel(route)}</small>`
    }).join('')
  }
  form.onchange = () => update()
  for (const btn of form.querySelectorAll('[data-preset]')) {
    btn.onclick = () => {
      const [name, address, choices] = templates[btn.dataset.preset]
      if (!fields.name.value || templates.some(([n]) => n === fields.name.value)) fields.name.value = name
      if (address || templates.some(([,url]) => url === fields.baseUrl.value)) fields.baseUrl.value = address
      fields.primary.value = choices[0]
      for (const box of extra) box.checked = choices.slice(1).includes(box.value)
      openCode.value = ''
      fields.primary.dispatchEvent(new Event('change', { bubbles: true }))
      if (!address) fields.baseUrl.focus()
    }
  }
  update()
}

export async function saveModels(s, models, defaultModel) {
  await request('suppliers/' + s.id + '/models', 'PUT', { models, defaultModel })
  $('#modal').close()
  changed()
  toast('已更新模型配置')
}

export function modelEditor(s, id) {
  const model = byID(s.catalog || [], id)
  const override = byID(s.models || [], id)
  const attr = 'type="number" min="1" step="1" inputmode="numeric"'
  const form = modalForm(
    id ? '调整模型参数' : '添加模型',
    input('id', '模型标识', id, 'required spellcheck="false" ' + (id ? 'readonly' : 'autofocus placeholder="输入供应商提供的模型 ID"')) +
    input('name', '显示名称', override?.name, `placeholder="${esc(!override?.name && model?.name || '自动')}"`) +
    `<div class="two-col">${input('contextWindow', '上下文窗口', override?.contextWindow,
      attr + ` placeholder="${!override?.contextWindow && model?.contextWindow || '自动'}"`)}${input('maxOutputTokens', '最大输出', override?.maxOutputTokens,
      attr + ` placeholder="${!override?.maxOutputTokens && model?.maxOutputTokens || '自动'}"`)}</div>` +
    `<small>单位为 Token。留空时优先使用供应商返回的参数，其次使用内置模型目录。</small>` +
    `<div class="two-col">${select('reasoning', '推理能力', option('', '自动', '') +
      option('true', '支持', String(override?.reasoning)) + option('false', '不支持', String(override?.reasoning)))}
    ${effortField(override?.reasoningEffort)}</div>` +
    check('default', '设为供应商默认模型', !!id && s.defaultModel === id),
    '保存模型',
    async (data) => {
      const next = { id: data.get('id').trim() }
      const name = data.get('name').trim()
      if (name) next.name = name
      if (!id && byID(s.catalog || [], next.id)) throw new Error('这个模型已经存在，请在列表中调整参数。')
      for (const key of ['contextWindow', 'maxOutputTokens']) if (data.get(key)) next[key] = Number(data.get(key))
      if (data.get('reasoning')) next.reasoning = data.get('reasoning') === 'true'
      if (next.reasoning !== false && data.get('reasoningEffort')) next.reasoningEffort = data.get('reasoningEffort')
      const models = [...(s.models || [])]
      if (override) models[models.indexOf(override)] = next
      else if (!id || Object.keys(next).length > 1) models.push(next)
      const preferred = data.has('default') ? next.id : id === s.defaultModel ? '' : s.defaultModel
      await saveModels(s, models, preferred)
    }, 'editor model-editor-dialog'
  )
  const { reasoning, reasoningEffort } = form.elements
  reasoning.onchange = () => {
    reasoningEffort.closest('.field').hidden = reasoningEffort.disabled = reasoning.value === 'false'
  }
  reasoning.onchange()
}

export function applySupplier(s) {
  const clients = S.providers.filter((p) => s.clients[p.id])
  const profiles = S.profiles.filter((p) => s.clients[p.value.provider])
  const form = modalForm(
    '应用「' + s.name + '」',
    '<p class="hint">选择要切换的客户端或代理配置。只影响新会话，已开始的调用继续使用原设置。</p>' +
    `<fieldset class="apply-targets"><legend>设为客户端默认供应商</legend>
      ${clients.map((p) => check('clients', p.name + '　' + routeLabel(s.clients[p.id]) + (p.defaultSupplierId === s.id ? '（已使用）' : ''), false,
        `value="${p.id}" ${p.defaultSupplierId === s.id ? 'disabled' : ''}`)).join('')}</fieldset>` +
    (profiles.length ? `<fieldset class="apply-targets"><legend>固定到代理配置</legend>
      ${profiles.map((p) => check('profiles', p.name + '　' + byID(clients, p.value.provider).name +
        (p.value.supplierId === s.id ? '（已使用）' : ''), false, `value="${esc(p.id)}"`)).join('')}</fieldset>` +
      select('choice', '所选代理配置的主模型', option('keep', '保留原模型', 'keep') +
        option('auto', '跟随启动方案或供应商默认模型') +
        (s.catalog?.length ? option('pick', '统一指定模型') : '')) +
      select('model', '指定模型', modelOptions(s)) : '<small>还没有兼容的代理配置，可以先设置客户端默认供应商。</small>'),
    '应用',
    async (data) => {
      const targets = { clients: data.getAll('clients'), profiles: data.getAll('profiles') }
      if (!targets.clients.length && !targets.profiles.length) throw new Error('请至少选择一个客户端或代理配置。')
      if (targets.profiles.length && data.get('choice') !== 'keep') targets.model = data.get('model') || ''
      await post('suppliers/' + s.id + '/apply', targets)
      $('#modal').close()
      changed()
      toast('已应用到 ' + targets.clients.length + ' 个客户端、' + targets.profiles.length + ' 份代理配置')
    }, 'editor apply-editor'
  )
  form.onchange = () => {
    const { choice, model } = form.elements
    if (!choice) return
    choice.closest('.field').hidden = choice.disabled = !form.querySelector('[name=profiles]:checked')
    model.closest('.field').hidden = model.disabled = choice.disabled || choice.value !== 'pick'
  }
  form.onchange()
}
