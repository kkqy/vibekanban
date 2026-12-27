import {
  state as S,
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
  uid,
} from './ui.js'

const baseTypes = { text: '文本', bool: '逻辑', int: '整数', decimal: '小数', task: '任务', agent: '代理' }
export function definition(type, catalog = S.catalog) {
  return [...S.builtins, ...catalog.types].find(
    (d) => d.kind + ':' + d.id === type || (['task', 'agent'].includes(type) && d.id === type)
  )
}
export function typeName(t, catalog = S.catalog) {
  if (!t) return ''
  if (t.endsWith('[]')) return typeName(t.slice(0, -2), catalog) + '数组'
  return baseTypes[t] || definition(t, catalog)?.name || t
}
export function typeChoices(current, list = true) {
  const names = { ...baseTypes }
  for (const item of [...S.builtins, ...S.catalog.types]) {
    if (item.id === 'task' || item.id === 'agent') continue
    names[item.kind + ':' + item.id] = item.name
  }
  const options = Object.entries(names)
    .map(([v, l]) => option(v, l, current))
    .join('')
  return (
    options +
    (list
      ? `<optgroup label="数组">${Object.entries(names)
          .map(([v, l]) => option(v + '[]', l + '数组', current))
          .join('')}</optgroup>`
      : '')
  )
}
export function summary(type, value, catalog = S.catalog) {
  if (value == null) return '未提供'
  if (value?.resolve === 'projectAgent') return '跟随项目'
  if (value?.resolve === 'profile')
    return '固定配置 · ' + (byID(S.profiles, value.profileId)?.name || '已移除')
  if (Array.isArray(value)) return value.length + ' 项'
  if (type === 'bool') return value ? '真' : '假'
  if (type === 'task') return value.title || '任务 #' + value.taskId
  if (type === 'agent') return [providerName(value.provider), value.model].filter(Boolean).join(' · ')
  if (type?.startsWith('enum:'))
    return definition(type, catalog)?.members.find((m) => m.value === value)?.name ?? String(value)
  if (typeof value === 'object') return value.title || Object.values(value).map(String).join(' · ')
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
      `<label class="choice row"><input type="checkbox" name="${kind}" checked value="${esc(id)}">${esc(id)} · 已移除</label>`
    )
  }
  if (!wrap.childElementCount) wrap.innerHTML = '<small>暂无可选项，可从扩展库导入。</small>'
  wrap.read = () => [...wrap.querySelectorAll('input:checked')].map((x) => x.value)
  return wrap
}

export function providerCapabilities(provider) {
  if (!provider) return '<small>代理由运行时的输入决定，实际接入可在步骤详情中查看。</small>'
  const supported = (flag) => (flag ? '支持' : '不支持')
  return `<details class="provider-capabilities"><summary>${esc(provider.name)} · 接入能力</summary>
 <dl><dt>模型选择</dt><dd>${provider.customModel ? '可填写模型名' : '仅默认模型'}</dd>
 <dt>会话续接</dt><dd>${provider.sessions ? '支持显式续接' : '此接入暂不支持续接'}</dd>
 <dt>MCP 工具</dt><dd>${supported(provider.tools)}${provider.id === 'codex' ? '，不支持旧版 SSE' : ''}</dd>
 <dt>技能</dt><dd>${supported(provider.skills)}</dd>
 <dt>结构化输出</dt><dd>${provider.structured === 'validated' ? '蓝图按字段和类型校验' : '不支持'}</dd>
 <dt>用量</dt><dd>${provider.usage ? '以接口报告为准' : '未提供'}</dd></dl></details>`
}

export function agentFields(initial = {}) {
  const el = box()
  const provider = initial.provider || S.providers.find((p) => p.available)?.id || 'codex'
  const list = uid()
  el.innerHTML =
    select(
      'provider',
      '代理类型',
      S.providers.map((p) => option(p.id, p.name + (p.available ? '' : ' · 未配置'), provider)).join('')
    ) +
    input('model', '模型', initial.model, `placeholder="留空使用代理默认模型" list="${list}"`) +
    `<datalist id="${list}"></datalist>` +
    area(
      'instructions',
      '常用指令',
      initial.instructions,
      'rows="3" placeholder="如，先检查影响范围，再说明修改结果"'
    ) +
    '<div class="ability"></div>'
  const sel = el.querySelector('select')
  sel.onchange = () => {
    const a = byID(S.providers, sel.value)
    el.querySelector('datalist').innerHTML = (a?.models || []).map((m) => option(m, m)).join('')
    el.querySelector('.ability').innerHTML = providerCapabilities(a)
  }
  sel.onchange()
  const mcp = extensionChoices('mcp', initial.mcpIds),
    skill = extensionChoices('skill', initial.skillIds)
  for (const [name, node] of [
    ['MCP 服务', mcp],
    ['技能', skill],
  ]) {
    const group = box('field')
    group.innerHTML = `<b>${name}</b>`
    group.append(node)
    el.append(group)
  }
  el.read = () => ({
    provider: sel.value,
    model: el.querySelector('input[name=model]').value.trim(),
    instructions: el.querySelector('textarea').value,
    mcpIds: mcp.read(),
    skillIds: skill.read(),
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
              : S.profiles[0]?.id || 'custom'
    el.innerHTML = select(
      name,
      label,
      (opts.dynamic ? option('project', '跟随项目', start) : '') +
        S.profiles.map((p) => option(p.id, opts.dynamic ? '固定配置 · ' + p.name : p.name, start)).join('') +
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
          update()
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
  } else if (type === 'task') {
    const tasks = (opts.tasks || S.cards.map((c) => c.task)).slice()
    if (initial?.id && !byID(tasks, initial.id)) tasks.push(initial)
    const target = initial?.id ?? initial?.taskId
    el.innerHTML = select(
      name,
      label,
      option('', '请选择任务', target) +
        tasks.map((t) => option(t.id, '#' + t.id + ' · ' + t.title, target)).join(''),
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
  el.innerHTML = select(
    'rule',
    label,
    option('optional', '允许省略', rule.optional ? 'optional' : 'default') +
      option('default', '设置默认值', rule.optional ? 'optional' : 'default')
  )
  const sel = el.querySelector('select')
  const editor = opts.extension
    ? extensionChoices(opts.extension, rule.default)
    : valueEditor(type, rule.default, '默认值', { dynamic: true, multiline: opts.multiline })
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
    const control = valueEditor(f.type, f.rule.default, f.name, {
      ...opts,
      dynamic: f.type === 'task' || (f.type === 'agent' && f.rule.default?.resolve != null),
      multiline: f.type === 'text',
    })
    let toggle
    if (f.rule.optional) {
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

export function fieldsEditor(fields = [], title = '参数', rules = true) {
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
      select('type', '类型', typeChoices(f.type || 'text')) +
      iconButton('remove-field', '移除字段', 'close')
    header.querySelector('button').onclick = () => row.remove()
    const type = header.querySelector('select')
    const meta = box()
    meta.innerHTML = input('description', '含义', f.description)
    if (!rules)
      meta.insertAdjacentHTML(
        'afterbegin',
        input('fieldId', '字段标识', f.id || '', 'placeholder="留空使用名称" ' + (f.id ? 'readonly' : ''))
      )
    const rule = box()
    type.onchange = () =>
      rule.replaceChildren(ruleEditor(type.value, type.value === f.type ? f.rule : undefined))
    if (rules) type.onchange()
    row.append(header, meta)
    if (rules) row.append(rule)
    row.read = () => {
      const name = header.querySelector('input').value.trim()
      const id = rules ? label : meta.querySelector('[name=fieldId]').value.trim() || name
      return {
        id,
        name,
        type: type.value,
        description: meta.querySelector('[name=description]').value,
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
