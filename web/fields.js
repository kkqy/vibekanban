import {
  state as S,
  moduleEnabled,
  byID,
  option,
  input,
  area,
  select,
  check,
  esc,
  button,
  iconButton,
  providerName,
  request,
  toast,
  uid,
} from './ui.js'
import { effortLabel, modelFields, modelOptions, readModelFields, routeLabel } from './model-options.js'
import { documentOptions, folderOptions } from './modules/document-options.js'

const baseTypes = { text: '文本', bool: '逻辑', int: '整数', decimal: '小数', task: '任务', document: '文档', agent: '代理', session: '会话', artifact: '产物' }
export const builtinShapes = ['task', 'document', 'agent', 'artifact']
export function definition(type, catalog = S.catalog) {
  return [...S.builtins, ...catalog.types].find(
    (d) => d.kind + ':' + d.id === type || (builtinShapes.includes(type) && d.id === type)
  )
}
export function typeName(t, catalog = S.catalog) {
  if (!t) return ''
  if (t.endsWith('[]')) return typeName(t.slice(0, -2), catalog) + '数组'
  return baseTypes[t] || definition(t, catalog)?.name || t
}
export function includesType(type, target, catalog = S.catalog) {
  const base = type?.replace(/(\[\])+$/, '')
  return base === target || (base?.startsWith('struct:') &&
    definition(base, catalog)?.fields.some((f) => includesType(f.type, target, catalog)))
}
export const hasSession = (type, catalog) => includesType(type, 'session', catalog)
export const wiredOnly = (type, catalog) => hasSession(type, catalog) || includesType(type, 'artifact', catalog)
// 接口只接受可公开的业务数据，产物仅可由蓝图返回。
function publicType(type, output = false) {
  const base = type.replace(/(\[\])+$/, '')
  if (base === 'artifact') return output
  if (['text', 'int', 'decimal', 'bool', 'struct:boardStats'].includes(base) || base.startsWith('enum:')) return true
  const def = definition(base)
  return def && !S.builtins.includes(def) && def.fields.every(f => publicType(f.type, output))
}
export function typeChoices(current, list = true, allowWired = true, usage) {
  const names = { ...baseTypes }
  for (const item of [...S.builtins, ...S.catalog.types]) {
    if (builtinShapes.includes(item.id)) continue
    names[item.kind + ':' + item.id] = item.name
  }
  const types = Object.entries(names).filter(([v]) => {
    if (usage === 'params') return !includesType(v, 'artifact')
    if (usage === 'outputs') return publicType(v, true)
    return allowWired || !wiredOnly(v)
  })
  const options = types.map(([v, l]) => option(v, l, current)).join('')
  return (
    options +
    (list
      ? `<optgroup label="数组">${types
          .map(([v, l]) => option(v + '[]', l + '数组', current))
          .join('')}</optgroup>`
      : '')
  )
}
export function summary(type, value, catalog = S.catalog) {
  if (value == null) return '未提供'
  if (value?.resolve === 'projectAgent') return '跟随项目'
  if (value?.resolve === 'profile')
    return '固定配置 ' + (byID(S.profiles, value.profileId)?.name || '已移除')
  if (Array.isArray(value)) return value.length + ' 项'
  if (type === 'bool') return value ? '真' : '假'
  if (type === 'task') return value.title || '任务 #' + value.taskId
  if (type === 'document') return value.title + ' · v' + value.version
  if (type === 'agent') return [providerName(value.provider), value.model].filter(Boolean).join(' ')
  if (type === 'session') return '会话 ' + value.id.slice(0, 8)
  if (type === 'artifact') return value.name
  if (type?.startsWith('enum:'))
    return definition(type, catalog)?.members.find((m) => m.value === value)?.name ?? String(value)
  if (typeof value === 'object') return value.title || Object.values(value).map(String).join('，')
  return value === '' ? '空文本' : String(value)
}

function box(cls = 'stack') {
  const el = document.createElement('div')
  el.className = cls
  return el
}

export function extensionChoices(kind, ids = []) {
  const wrap = box('choices')
  const choices = S.data.extensions.filter((e) => e.kind === kind)
  for (const ext of choices) {
    const id = uid()
    wrap.insertAdjacentHTML(
      'beforeend',
      `<label class="choice row" for="${id}" title="${esc(ext.source)}"><input name="${kind}" id="${id}" type="checkbox" value="${esc(ext.id)}" ${ids.includes(ext.id) ? 'checked' : ''}><span>${esc(ext.name)}<small>${esc(ext.source)}</small></span></label>`
    )
  }
  for (const id of ids.filter((id) => !byID(choices, id))) {
    wrap.insertAdjacentHTML(
      'beforeend',
      `<label class="choice row"><input type="checkbox" name="${kind}" checked value="${esc(id)}">${esc(id)}（已移除）</label>`
    )
  }
  if (!wrap.childElementCount) wrap.innerHTML = '<small>暂无可选项，可在代理中心创建或导入。</small>'
  wrap.read = () => [...wrap.querySelectorAll('input:checked')].map((x) => x.value)
  return wrap
}

export const launchOptions = ({ items, activeId }) =>
  option('', '客户端默认方案', activeId) + items.map((item) => option(item.id, item.name, activeId)).join('')

export function profileOptions(selected, fixed = false) {
  return S.profiles
    .filter((p) => p.value.provider !== 'api' || p.id === selected)
    .map((p) =>
      option(
        p.id,
        (fixed ? '固定配置 ' : '') + p.name + (p.value.provider === 'api' ? '（需更换代理）' : ''),
        selected
      )
    )
    .join('')
}

export function providerCapabilities(provider) {
  if (!provider) return '<small>代理由运行时的输入决定，实际接入可在步骤详情中查看。</small>'
  const supported = (flag) => (flag ? '支持' : '不支持')
  return `<details class="provider-capabilities"><summary>${esc(provider.name)} 的接入能力</summary>
 <dl><dt>模型选择</dt><dd>${provider.customModel ? '可填写模型名' : '仅默认模型'}</dd>
 <dt>上下文</dt><dd>客户端自行管理与压缩</dd>
 <dt>会话续接</dt><dd>${provider.sessions ? '支持显式续接' : '此接入暂不支持续接'}</dd>
 <dt>MCP 工具</dt><dd>${supported(provider.tools)}${provider.id === 'codex' ? '，不支持旧版 SSE' : ''}</dd>
 <dt>技能</dt><dd>${supported(provider.skills)}</dd>
 <dt>结构化输出</dt><dd>${provider.structured === 'validated' ? '蓝图按字段和类型校验' : '不支持'}</dd>
 <dt>用量</dt><dd>${provider.usage ? '以接口报告为准' : '未提供'}</dd></dl></details>`
}

export function agentSelection(value) {
  const client = byID(S.providers, value.provider)
  const supplier = byID(S.suppliers, value.supplierId || client?.defaultSupplierId)
  const launch = byID(client?.launches.items, value.launchId || client?.launches.activeId)
  const endpoint = supplier?.clients[value.provider]
  const model = value.model || launch?.model || endpoint?.models?.[0]
  const needsModel = !model && !!endpoint && (value.provider === 'opencode' || !!endpoint.clientProtocol)
  const options = value.provider === 'gemini' && !endpoint
    ? {}
    : modelOptions(value.provider, value.modelOptions, launch?.modelOptions, endpoint?.modelOptions)
  return { client, supplier, endpoint, launch, model, modelOptions: options, needsModel }
}

// 编辑时按当前主模型、启动方案、客户端和供应商排序，补充参数时保留位置。
export function agentModels({ model, launch, endpoint, supplier }) {
  const models = new Map()
  if (model) models.set(model, undefined)
  if (launch?.model) models.set(launch.model, undefined)
  for (const id of endpoint?.models || []) models.set(id, undefined)
  for (const m of supplier?.catalog || []) models.set(m.id, m)
  return models
}

// 每个编辑器只保留当前供应商目录。加载期间切换启动方案时，按最新选择更新提示。
export function modelSuggestions() {
  let catalogSupplier, current
  return function show(host, selection) {
    current = { host, selection }
    const { supplier, endpoint, model, modelOptions, client, needsModel } = selection
    if (catalogSupplier?.id !== supplier?.id) {
      catalogSupplier = supplier
      if (supplier && !supplier.catalog) {
        request('suppliers/' + supplier.id).then((detail) => {
          if (catalogSupplier !== supplier) return
          catalogSupplier = detail
          show(current.host, current.selection)
        }, (err) => {
          if (catalogSupplier === supplier) toast(err.message, true)
        })
      }
    }
    const catalog = agentModels({ ...selection, supplier: catalogSupplier })
    host.querySelector('datalist').innerHTML = Array.from(catalog, ([id, m]) => option(id, m?.name || id)).join('')
    const field = host.querySelector('input')
    field.placeholder = model ? '留空使用 ' + model : needsModel ? '使用前需指定模型' : '留空使用客户端默认模型'
    const info = host.querySelector('.model-info')
    for (const control of host.querySelectorAll('input[data-model-option]')) {
      const inherited = modelOptions[control.name]
      control.placeholder = control.name === 'investigatorModel' && inherited === 'inherit'
        ? '跟随主模型'
        : inherited ? '跟随 ' + inherited : '自动'
    }
    const effort = host.querySelector('[name=reasoningEffort]')
    field.oninput = () => {
      const m = catalog.get(field.value.trim() || model)
      const details = []
      if (endpoint?.clientProtocol) details.push(routeLabel(endpoint))
      if (m?.contextWindow) details.push('上下文 ' + m.contextWindow.toLocaleString('zh-CN'))
      if (m?.maxOutputTokens) details.push('最大输出 ' + m.maxOutputTokens.toLocaleString('zh-CN'))
      const inherited = modelOptions.reasoningEffort || m?.reasoningEffort
      if (effort) {
        const source = selection.launch?.modelOptions?.reasoningEffort ? '启动方案'
          : modelOptions.reasoningEffort ? '供应商' : m?.reasoningEffort ? '模型目录' : '客户端'
        effort.options[0].textContent = '跟随' + source + (inherited ? ' ' + effortLabel(inherited) : '')
      } else if (client?.id === 'codex' && inherited) details.push('推理强度 ' + effortLabel(inherited))
      if (m?.reasoning) details.push('支持推理')
      if (client?.id === 'gemini' && !supplier) details.push('当前调查模型由 Gemini CLI 原生设置管理')
      if (client?.id === 'opencode') details.push(supplier ? '直接填写供应商模型 ID' : '原生模型使用 provider/model 格式')
      info.hidden = !details.length
      info.textContent = details.join('，')
    }
    field.oninput()
  }
}

export const supplierOptions = (client, selected) =>
  S.suppliers
    .filter((s) => s.clients[client])
    .map((s) => option(s.id, s.name + (s.clients[client].clientProtocol ? '（按次转接）' : '') +
      (s.missingKey ? '（缺少密钥）' : ''), selected))
    .join('')

export function agentFields(initial = {}, managed = false) {
  const el = box()
  const provider = initial.provider || S.providers.find((p) => p.available)?.id || 'codex'
  const retired = provider === 'api'
  el.innerHTML =
    (retired ? '<p class="hint">原 API 代理已停用。请选择外部代理，并检查原模型名称是否适用。</p>' : '') +
    select(
      'provider',
      '外部代理',
      (retired ? option('', '请选择外部代理', '', true) : '') +
        S.providers.map((p) => option(p.id, p.name + (p.available ? '' : '（未配置）'), provider)).join(''),
      'required'
    ) +
    (managed ? '<div class="profile-links two-col"></div><small class="profile-note" hidden></small>' : '') +
    '<div class="model-editor stack"></div>' +
    area(
      'instructions',
      '常用指令',
      initial.instructions,
      'rows="3" placeholder="如，先检查影响范围，再说明修改结果"'
    ) +
    '<div class="ability"></div>'
  const sel = el.querySelector('select')
  const choices = {}
  for (const [key, name] of [
    ['mcp', 'MCP 服务'],
    ['skill', '技能'],
  ]) {
    const group = box('field')
    group.innerHTML = `<b>${name}</b>`
    if (managed)
      group.innerHTML +=
        check(
          key + 'Only',
          '仅使用下方勾选的' + (key === 'mcp' ? ' MCP 服务' : '技能'),
          initial[key + 'Only']
        ) + '<small></small>'
    choices[key] = extensionChoices(key, initial[key + 'Ids'])
    group.append(choices[key])
    el.append(group)
  }
  // 配置中保存引用。复制配置为普通代理值时也保留已选的接入和扩展范围。
  function links() {
    const settings = {}
    for (const key of ['supplierId', 'launchId']) {
      const id = managed ? el.querySelector(`[name=${key}]`)?.value : sel.value === provider && initial[key]
      if (id) settings[key] = id
    }
    for (const key of ['mcpOnly', 'skillOnly']) {
      if (managed ? el.querySelector(`[name=${key}]`).checked : initial[key]) settings[key] = true
    }
    return settings
  }
  const models = el.querySelector('.model-editor')
  const suggest = modelSuggestions()
  function preview() {
    const settings = links()
    const selection = agentSelection({ provider: sel.value, ...settings })
    const { supplier } = selection
    const investigator = models.querySelector('[name=investigatorModel]')
    if (investigator) investigator.closest('.field').hidden = settings.supplierId === 'native'
    suggest(models, selection)
    if (!managed) return
    const note = el.querySelector('.profile-note')
    note.hidden = !supplier?.missingKey
    note.textContent = supplier?.missingKey
      ? '运行环境缺少 ' + supplier.keyEnv + '，配置后才能使用此供应商。'
      : ''
    for (const [kind, node] of Object.entries(choices)) {
      const hint = node.parentElement.querySelector('small')
      const auto = S.data.extensions.filter((e) => e.kind === kind && e.clients?.includes(sel.value))
      hint.hidden = !!settings[kind + 'Only'] || !auto.length
      hint.textContent = '客户端已启用 ' + auto.map((e) => e.name).join('、') + '，无需重复勾选。'
    }
  }
  // 同一表单来回切换客户端时，模型和接入选择各自保留，只提交当前客户端的值。
  const drafts = new Map([[provider, initial]])
  let previous
  function clientChanged() {
    if (previous) drafts.set(previous, { ...readModelFields(models), ...links() })
    previous = sel.value
    const saved = drafts.get(sel.value) || (retired ? { model: initial.model } : {})
    const a = byID(S.providers, sel.value)
    models.innerHTML = modelFields(sel.value, saved)
    if (managed) {
      const defaults = agentSelection({ provider: sel.value })
      const supplier =
        option('', '跟随默认配置 ' + (defaults.supplier?.name || '原生配置'), saved.supplierId) +
        option('native', '固定使用原生配置', saved.supplierId) +
        supplierOptions(sel.value, saved.supplierId)
      const launch =
        option('', '跟随默认配置 ' + (defaults.launch?.name || '自动查找'), saved.launchId) +
        option('native', '固定自动查找', saved.launchId) +
        (a?.launches.items || []).map((it) => option(it.id, it.name, saved.launchId)).join('')
      el.querySelector('.profile-links').innerHTML =
        select('supplierId', '供应商', supplier) + select('launchId', '启动方案', launch)
      for (const entry of choices.mcp.querySelectorAll('input')) {
        const ext = byID(S.data.extensions, entry.value)
        if (!ext) continue
        const incompatible = sel.value === 'codex' && ext.transport === 'sse'
        entry.parentElement.title = entry.parentElement.querySelector('small').textContent = incompatible
          ? 'Codex 不支持 SSE'
          : ext.source
        entry.onchange = () => {
          entry.disabled = incompatible && !entry.checked
          entry.setCustomValidity(incompatible && entry.checked ? 'Codex 不支持 SSE，请取消勾选此服务。' : '')
        }
        entry.onchange()
      }
    }
    el.querySelector('.ability').innerHTML = a ? providerCapabilities(a) : ''
    preview()
  }
  sel.onchange = clientChanged
  if (managed)
    el.onchange = (e) => {
      if (['supplierId', 'launchId', 'mcpOnly', 'skillOnly'].includes(e.target.name)) preview()
    }
  clientChanged()
  el.read = () => ({
    provider: sel.value,
    ...links(),
    ...readModelFields(models),
    instructions: el.querySelector('textarea').value,
    mcpIds: choices.mcp.read(),
    skillIds: choices.skill.read(),
  })
  return el
}

// 表单、节点默认值、常量和变量共享同一套按类型读写的控件。
export function valueEditor(type, initial, label, opts = {}) {
  const el = box('value-control')
  const catalog = opts.catalog || S.catalog,
    def = definition(type, catalog)
  const name = 'value-' + uid()
  const selector = () => el.querySelector('input,select,textarea')
  if (type === 'agent') {
    const start =
      initial?.resolve === 'projectAgent'
        ? 'project'
        : initial?.resolve === 'profile'
          ? initial.profileId
          : initial?.provider
            ? 'custom'
            : opts.dynamic
              ? 'project'
              : S.profiles.find((p) => p.value.provider !== 'api')?.id || 'custom'
    el.innerHTML = select(
      name,
      label,
      (opts.dynamic ? option('project', '跟随项目', start) : '') +
        profileOptions(start, opts.dynamic) +
        option('custom', '自定义代理', start)
    )
    const sel = selector(),
      holder = box('subfields')
    el.append(holder)
    let details
    function update() {
      const profile = byID(S.profiles, sel.value)
      holder.replaceChildren()
      holder.hidden = sel.value !== 'custom' && !profile
      if (sel.value === 'custom') {
        details = agentFields(initial?.provider ? initial : profile?.value)
        holder.append(details)
      } else if (profile) {
        holder.innerHTML = `<small>${esc(summary('agent', profile.value))}</small>${button('duplicate', '复制为自定义值', 'copy', 'text-btn')}`
        holder.querySelector('button').onclick = () => {
          initial = structuredClone(profile.value)
          sel.value = 'custom'
          sel.dispatchEvent(new Event('change', { bubbles: true }))
        }
      }
    }
    sel.onchange = update
    update()
    el.read = () =>
      sel.value === 'custom'
        ? details.read()
        : sel.value === 'project'
          ? { resolve: 'projectAgent' }
          : opts.dynamic
            ? { resolve: 'profile', profileId: sel.value }
            : structuredClone(byID(S.profiles, sel.value).value)
  } else if (type === 'document' || opts.reference === 'beforeId') {
    const choices = opts.choices || S
    const id = type === 'document' ? initial?.id : initial
    const missing = id && !byID(choices.documents, id)
    const placeholder = choices.documents.length ? '请选择文档'
      : moduleEnabled('document') ? '暂无文档，请先在项目文档中新建' : '暂无文档，请先启用文档模块'
    el.innerHTML = select(name, label,
      option('', placeholder, id) + documentOptions(id, choices),
      'required', missing ? '原文档不可用，请重新选择。' : '')
    el.read = () => {
      const doc = byID(choices.documents, selector().value)
      if (!doc) throw new Error('请选择目标文档')
      return type === 'document' ? doc : doc.id
    }
  } else if (opts.reference === 'folderId') {
    el.innerHTML = select(name, label, folderOptions(initial))
    el.read = () => {
      const id = selector().value
      if (id && !byID(S.documentFolders, id)) throw new Error('请选择目标目录')
      return id
    }
  } else if (type === 'task') {
    const tasks = (opts.tasks || S.cards.map((c) => c.task)).slice()
    if (initial?.id && !byID(tasks, initial.id)) tasks.push(initial)
    const target = initial?.id ?? initial?.taskId
    el.innerHTML = select(
      name,
      label,
      option('', '请选择任务', target) +
        tasks.map((t) => option(t.id, '#' + t.id + ' ' + t.title, target)).join(''),
      'required'
    )
    el.read = () => {
      const id = Number(selector().value)
      if (!id) throw new Error('请选择目标任务')
      return opts.dynamic ? { resolve: 'task', taskId: id } : initial?.id === id ? initial : byID(tasks, id)
    }
  } else if (type.endsWith('[]')) {
    const group = box('array-items'),
      sub = type.slice(0, -2)
    el.innerHTML = `<div class="row spread"><b>${esc(label)}</b>${button('add-item', '添加一项', 'plus', 'text-btn')}</div>`
    el.append(group)
    const add = (value) => {
      const row = box('array-row')
      const editor = valueEditor(sub, value, typeName(sub, catalog), { ...opts, dynamic: false })
      row.innerHTML = iconButton('remove-item', '移除这一项', 'close')
      row.querySelector('button').onclick = () => row.remove()
      row.prepend(editor)
      row.read = () => editor.read()
      group.append(row)
    }
    el.querySelector('button').onclick = () => add()
    for (const v of initial || []) add(v)
    el.read = () => [...group.children].map((r) => r.read())
  } else if (def?.kind === 'struct') {
    el.innerHTML = `<b>${esc(label)}</b>`
    const body = box('subfields')
    const fields = def.fields.map((f) => [
      f.id,
      valueEditor(f.type, initial?.[f.id], f.name, { ...opts, dynamic: false }),
    ])
    body.append(...fields.map(([, edit]) => edit))
    el.append(body)
    el.read = () => Object.fromEntries(fields.map(([id, edit]) => [id, edit.read()]))
  } else if (def?.kind === 'enum') {
    el.innerHTML = select(
      name,
      label,
      def.members.map((m, i) => option(i, m.name, initial === m.value ? i : -1)).join('')
    )
    el.read = () => def.members[Number(selector().value)].value
  } else if (type === 'bool') {
    el.innerHTML = check(name, label, !!initial)
    el.read = () => selector().checked
  } else if (type === 'int' || type === 'decimal') {
    el.innerHTML = input(
      name,
      label,
      initial ?? 0,
      `type="number" required step="${type === 'int' ? 1 : 'any'}"`
    )
    el.read = () => selector().valueAsNumber
  } else {
    el.innerHTML = opts.multiline
      ? area(name, label, initial || '', 'rows="3"')
      : input(name, label, initial ?? '')
    el.read = () => selector().value
  }
  return el
}

export function ruleEditor(type, rule = { optional: true }, label = '输入规则', opts = {}) {
  const el = box('rule-editor')
  if (wiredOnly(type)) {
    el.innerHTML = '<small>此值由蓝图连线提供。</small>'
    el.read = () => ({ optional: true })
    return el
  }
  el.innerHTML = select(
    'rule',
    label,
    option('optional', opts.noDefaultLabel || '不设置默认值', rule.optional ? 'optional' : 'default') +
      option('default', '设置默认值', rule.optional ? 'optional' : 'default')
  )
  const sel = el.querySelector('select')
  const editor = opts.extension
    ? extensionChoices(opts.extension, rule.default)
    : valueEditor(type, rule.default, '默认值', { ...opts, dynamic: true })
  el.append(editor)
  const update = () => {
    editor.hidden = sel.value === 'optional'
    editor.querySelectorAll('input,select,textarea').forEach((control) => (control.disabled = editor.hidden))
  }
  sel.onchange = update
  update()
  el.read = () => (sel.value === 'optional' ? { optional: true } : { default: editor.read() })
  return el
}

export function parameterForm(fields, opts = {}) {
  const body = box(),
    rows = []
  for (const f of fields) {
    const row = box('param')
    if (wiredOnly(f.type, opts.catalog)) {
      row.innerHTML = `<small>「${esc(f.name)}」由蓝图触发时传入，手动操作时省略。</small>`
      body.append(row)
      continue
    }
    const control = valueEditor(f.type, f.rule.default, f.name + (f.required && f.rule.optional ? '（必填）' : ''), {
      ...opts,
      dynamic: f.type === 'task' || (f.type === 'agent' && f.rule.default?.resolve != null),
      multiline: f.type === 'text',
    })
    let toggle
    if (f.rule.optional && !f.required) {
      row.innerHTML = check('provided', '提供「' + f.name + '」')
      toggle = row.querySelector('input')
      toggle.onchange = () => {
        control.hidden = !toggle.checked
        control.querySelectorAll('input,select,textarea').forEach((el) => (el.disabled = !toggle.checked))
      }
      toggle.onchange()
    }
    row.append(control)
    if (f.description) row.insertAdjacentHTML('beforeend', `<small>${esc(f.description)}</small>`)
    rows.push({ field: f, control, toggle })
    body.append(row)
  }
  body.read = () =>
    Object.fromEntries(
      rows.filter((r) => !r.toggle || r.toggle.checked).map((r) => [r.field.id, r.control.read()])
    )
  return body
}

export function fieldsEditor(fields = [], title = '参数', { rules = true, allowWired = true, usage } = {}) {
  const el = box()
  el.innerHTML = `<div class="row spread"><h3>${esc(title)}</h3>${button('append-field', '添加', 'plus', 'btn compact')}</div>`
  const list = box()
  el.append(list)
  function add(f = {}) {
    const row = box('definition')
    const label = f.id || 'field_' + uid().replace('-', '_')
    const header = box('array-row')
    header.innerHTML =
      input('name', '名称', f.name, 'required') +
      select('type', '类型', typeChoices(f.type || 'text', true, allowWired, usage)) +
      iconButton('remove-field', '移除字段', 'close')
    header.querySelector('button').onclick = () => row.remove()
    const type = header.querySelector('select')
    const meta = box(usage ? 'two-col' : 'stack')
    meta.innerHTML = (usage ? input('key', '接口字段名', f.key, `spellcheck="false" placeholder="${esc(f.id || '留空使用字段标识')}"`) : '') +
      input('description', '含义', f.description)
    const customID = !rules && usage !== 'outputs'
    if (customID)
      meta.insertAdjacentHTML(
        'afterbegin',
        input('fieldId', '字段标识', f.id || '', 'placeholder="留空使用名称" ' + (f.id ? 'readonly' : ''))
      )
    if (usage === 'params')
      meta.insertAdjacentHTML('beforeend', check('required', '无默认值时必填', f.required) +
        '<small>外部应用无法传入此类型，必填时需设置默认值。</small>')
    const required = meta.querySelector('[name=required]')
    const rule = box()
    type.onchange = () => {
      if (required) {
        const internal = !publicType(type.value)
        const wired = wiredOnly(type.value)
        required.closest('.check-line').hidden = wired
        meta.querySelector('small').hidden = !internal || wired
        meta.querySelector('[name=key]').closest('.field').hidden = internal
      }
      rule.replaceChildren(ruleEditor(type.value, type.value === f.type ? f.rule : undefined))
    }
    if (rules) type.onchange()
    row.append(header, meta)
    if (rules) row.append(rule)
    row.read = () => {
      const name = header.querySelector('input').value.trim()
      const id = customID ? meta.querySelector('[name=fieldId]').value.trim() || name : label
      const key = meta.querySelector('[name=key]')?.value.trim()
      return {
        id,
        name,
        type: type.value,
        description: meta.querySelector('[name=description]').value,
        ...(key ? { key } : {}),
        ...(required?.checked && !wiredOnly(type.value) ? { required: true } : {}),
        ...(rules ? { rule: rule.firstElementChild.read() } : {}),
      }
    }
    list.append(row)
  }
  ;(fields || []).forEach(add)
  el.querySelector('button').onclick = () => add()
  el.read = () => [...list.children].map((r) => r.read())
  return el
}
