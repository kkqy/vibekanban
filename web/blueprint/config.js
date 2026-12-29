import {
  state as S,
  $,
  esc,
  uid,
  modalForm,
  byID,
  option,
  input,
  area,
  select,
  check,
  button,
  post,
  patch,
  taskEvents,
  documentEvents,
  targetNames,
  toast,
  actionLink,
  changed,
} from '../ui.js'
import {
  valueEditor, ruleEditor, fieldsEditor, typeChoices, typeName, extensionChoices, hasSession,
  summary, agentSelection, modelSuggestions, builtinShapes,
} from '../fields.js'
import { properties, source, pair, setRule, mergeInputs, realIDs, same, portAt } from './document.js'
import { jsonPanel } from '../detail.js'
import {
  routeEditor,
  predicateEditor,
  arrayPropertyEditor,
  mathNames,
  options,
  operators,
} from './options.js'

const place = (form, sel, node) => form.querySelector(sel).replaceChildren(node)
const list = (items, current) => items.map((x) => option(x.id, x.name, current)).join('')
const typed = (arr, current) => arr.map((t) => option(t, typeName(t), current)).join('')

function promptEditor(c, args, text = false) {
  const el = document.createElement('div')
  el.className = 'stack'
  const choices = new Map()
  function symbols(fields) {
    const out = []
    for (const f of fields) {
      if (!f.name) continue
      for (const sub of [{ name: '', path: [] }, ...properties(f.type)]) {
        const caption = [f.name, sub.name].filter(Boolean).join('.')
        const value = { input: f.id, ...(sub.path.length ? { path: sub.path } : {}) }
        choices.set(caption, value)
        out.push(caption)
      }
    }
    return out
  }
  symbols(c.args || [])
  const template = (c.template || [])
    .map((p) => {
      if ('text' in p) return p.text
      const key = [...choices].find(
        ([, o]) => o.input === p.input && JSON.stringify(o.path || []) === JSON.stringify(p.path || [])
      )?.[0]
      return '⟦' + (key || p.input) + '⟧'
    })
    .join('')
  el.innerHTML =
    area(
      'template',
      text ? '文本模板' : '提示词模板',
      template,
      'rows="6" placeholder="输入文本，在下方插入参数或字段"',
      text
        ? '从下方选择具名输入或字段，运行时会自动替换成实际内容。'
        : '只会发送显式插入的内容。提示词引脚传入完整文本时优先使用连线。'
    ) + select('symbol', '插入输入或字段', '')
  const box = el.querySelector('textarea')
  const pick = el.querySelector('select')
  function refresh() {
    try {
      const names = symbols(args.read())
      pick.innerHTML =
        option('', names.length ? '选择输入或属性' : '先在上方添加具名输入') +
        names.map((k) => option(k, k)).join('')
    } catch {
      pick.innerHTML = option('', '请先填好具名输入')
    }
  }
  args.addEventListener('input', refresh)
  args.addEventListener('click', (e) => {
    if (e.target.closest('button')) queueMicrotask(refresh)
  })
  refresh()
  pick.onchange = () => {
    if (!pick.value) return
    box.setRangeText('⟦' + pick.value + '⟧', box.selectionStart, box.selectionEnd, 'end')
    box.focus()
    pick.value = ''
    pick.dispatchEvent(new Event('input', { bubbles: true }))
  }
  el.read = () => {
    const fields = args.read()
    const parts = []
    let start = 0
    for (const m of box.value.matchAll(/⟦([^⟧]+)⟧/g)) {
      if (m.index > start) parts.push({ text: box.value.slice(start, m.index) })
      const part = choices.get(m[1])
      if (!part || !byID(fields, part.input)) throw Error('模板引用的输入已移除，请重新插入「' + m[1] + '」')
      parts.push(part)
      start = m.index + m[0].length
    }
    if (start < box.value.length) parts.push({ text: box.value.slice(start) })
    return parts
  }
  return el
}

function bindings(schema) {
  if (schema?.type === 'array') return bindings(schema.items).map((t) => t + '[]')
  if (schema?.type === 'object')
    return S.catalog.types
      .filter((t) => t.kind === 'struct' && !hasSession('struct:' + t.id) && t.fields.every((f) => f.id in (schema.properties || {})))
      .map((t) => 'struct:' + t.id)
  if (schema?.enum)
    return S.catalog.types
      .filter((t) => t.kind === 'enum' && t.members.every((m) => schema.enum.includes(m.value)))
      .map((t) => 'enum:' + t.id)
  return []
}

function toolEditor(c) {
  const el = document.createElement('div')
  el.className = 'stack'
  const services = S.data.extensions.filter((x) => x.kind === 'mcp')
  el.innerHTML =
    select('service', 'MCP 服务', option('', '选择已导入的服务') + list(services, c.serverId)) +
    (services.length
      ? button('load-tools', '读取工具列表', 'refresh', 'btn compact')
      : actionLink('extensions', '导入 MCP 服务', 'plug')) +
    select('tool', '工具', c.tool ? option(c.tool, c.tool) : '') +
    '<div class="tool-signature"></div><p class="warning"></p>'
  const service = el.querySelector('[name=service]'),
    pick = el.querySelector('[name=tool]'),
    msg = el.querySelector('.warning')
  let inputTypes = [],
    outputType
  let tools = c.tool ? [{ name: c.tool, inputSchema: c.inputSchema, outputSchema: c.outputSchema }] : []
  function detail() {
    const t = tools.find((t) => t.name === pick.value)
    inputTypes = []
    outputType = null
    el.querySelector('.tool-signature').innerHTML = t
      ? `<p class="hint">${esc(t.description)}</p>${jsonPanel('参数签名', t.inputSchema)}${t.outputSchema ? jsonPanel('返回签名', t.outputSchema) : ''}<small>可将匹配的参数或返回值绑定到已有项目类型。其余复杂对象以 JSON 文本传递。</small>`
      : ''
    if (!t) return
    const active = service.value === c.serverId && pick.value === c.tool
    const bind = (schema, name, current) => {
      const choices = bindings(schema)
      if (!choices.length) return
      const host = el.querySelector('.tool-signature')
      host.insertAdjacentHTML(
        'beforeend',
        select('schema-' + uid(), name, option('', '按签名自动映射') + typed(choices, active ? current : ''))
      )
      return host.lastElementChild.querySelector('select')
    }
    for (const [key, prop] of Object.entries(t.inputSchema?.properties || {})) {
      const select = bind(prop, '参数 ' + key, c.inputTypes?.[key])
      if (select) inputTypes.push([key, select])
    }
    outputType = bind(t.outputSchema, '工具返回值', c.outputType)
  }
  service.onchange = () => {
    pick.innerHTML = ''
    tools = []
    detail()
  }
  const fetch = el.querySelector('button')
  if (fetch)
    fetch.onclick = async () => {
      fetch.disabled = true
      msg.textContent = ''
      try {
        if (!service.value) throw Error('请选择 MCP 服务')
        tools = await post('extensions/' + encodeURIComponent(service.value) + '/tools', {
          projectId: S.project.id,
        })
        pick.innerHTML = tools.map((t) => option(t.name, t.name, c.tool)).join('')
        if (!tools.length) msg.textContent = '此服务没有提供工具'
        detail()
      } catch (err) {
        msg.textContent = err.message
      } finally {
        fetch.disabled = false
      }
    }
  pick.onchange = detail
  detail()
  el.read = () => {
    const tool = tools.find((t) => t.name === pick.value)
    if (!service.value || !tool) throw Error('请选择服务并读取工具列表')
    return {
      serverId: service.value,
      tool: tool.name,
      inputSchema: tool.inputSchema,
      outputSchema: tool.outputSchema,
      inputTypes: Object.fromEntries(inputTypes.filter(([, s]) => s.value).map(([k, s]) => [k, s.value])),
      outputType: outputType?.value || undefined,
    }
  }
  return el
}

function nodeConfig(n) {
  const c = n.config || {}
  const el = document.createElement('div')
  el.className = 'stack'
  const dynamic = (html) => {
    el.innerHTML = html
    const fields = [...el.querySelectorAll('select')]
    el.read = () => Object.fromEntries(fields.map((s) => [s.name, s.value]))
  }
  const shapeTypes = [
    ...builtinShapes,
    ...[...S.builtins, ...S.catalog.types]
      .filter((t) => t.kind === 'struct' && !builtinShapes.includes(t.id))
      .map((t) => 'struct:' + t.id),
  ]
  switch (n.kind) {
    case 'event.document':
      dynamic(
        select('event', '事件', options(documentEvents, c.event)) +
          select('source', '来源', options({ '': '不限', user: '用户操作', blueprint: '蓝图操作' }, c.source)) +
          '<small>若流程会回写同一文档，可将来源选为用户操作。</small>'
      )
      break
    case 'event.task': {
      const status = { '': '不限', todo: '未完成', doing: '进行中', done: '已完成' }
      dynamic(
        select('event', '事件', options(taskEvents, c.event)) +
          select(
            'source',
            '来源',
            options({ '': '不限', user: '用户操作', blueprint: '蓝图操作' }, c.source)
          ) +
          '<div class="two-col">' +
          select('beforeStatus', '变更前状态', options(status, c.beforeStatus)) +
          select('status', '变更后状态', options(status, c.status)) +
          '</div>' +
          '<small>只在符合所有条件时触发。删除任务时按删除前的状态判断。</small>'
      )
      const event = el.querySelector('[name=event]')
      const before = el.querySelector('[name=beforeStatus]')
      const after = el.querySelector('[name=status]')
      event.onchange = () => {
        const added = event.value === 'task.added',
          removed = event.value === 'task.deleted'
        before.closest('.field').hidden = added
        after.closest('.field').hidden = removed
        if (added) before.value = ''
        if (removed) {
          before.value = before.value || after.value
          after.value = ''
        }
        for (const field of [before, after]) field.dispatchEvent(new Event('input', { bubbles: true }))
      }
      event.onchange()
      break
    }
    case 'event.operation':
    case 'operation.emit':
      dynamic(
        select(
          'operationId',
          '操作',
          S.catalog.operations
            .map((o) => option(o.id, targetNames[o.target] + ' ' + o.name, c.operationId))
            .join(''),
          'required'
        )
      )
      break
    case 'project.command': {
      const commands = S.project.commands || []
      dynamic(
        select(
          'commandId',
          '项目命令',
          option('', '请选择命令') + list(commands, c.commandId),
          'required',
          '在项目设置中维护命令。返回非零退出码时走「未通过」，程序无法启动或超时走「执行失败」。'
        ) +
          '<pre class="path"></pre>' +
          (commands.length ? '' : button('project-edit', '前往项目设置添加命令', 'settings', 'btn'))
      )
      const chosen = el.querySelector('select')
      chosen.onchange = () => {
        const cmd = byID(commands, chosen.value)
        const view = el.querySelector('pre')
        view.hidden = !cmd
        if (cmd)
          view.textContent =
            [cmd.program, ...(cmd.args || [])].join(' ') + '\n工作目录 ' + (cmd.directory || '项目根目录')
      }
      chosen.onchange()
      break
    }
    case 'text.format': {
      const args = fieldsEditor(c.args, '具名输入')
      const template = promptEditor(c, args, true)
      el.append(args, template)
      el.read = () => ({ args: args.read(), template: template.read() })
      break
    }
    case 'agent.profile':
      dynamic(select('profileId', '代理配置', list(S.profiles, c.profileId), 'required'))
      break
    case 'constant': {
      el.innerHTML = select('dataType', '常量类型', typeChoices(c.type, true, false)) + '<div class="slot"></div>'
      const sel = el.querySelector('select')
      let editor
      sel.onchange = () => {
        editor = valueEditor(sel.value, sel.value === c.type ? c.value : undefined, '常量值', {
          multiline: sel.value === 'text',
        })
        place(el, '.slot', editor)
      }
      sel.onchange()
      el.read = () => ({ type: sel.value, value: editor.read() })
      break
    }
    case 'agent.call':
    case 'session.continue': {
      const args = fieldsEditor(c.args, '具名输入')
      const prompt = promptEditor(c, args)
      const outputs = fieldsEditor(c.outputs, '具名输出', false, false)
      el.append(args, prompt, outputs)
      el.insertAdjacentHTML(
        'beforeend',
        '<p class="hint">代理会自行判断并执行，遇到阻碍时从失败出口返回原因。无需在提示词里指定回复格式。未设置具名输出时，可直接使用「原始回复」。</p>'
      )
      el.read = () => ({ args: args.read(), template: prompt.read(), outputs: outputs.read() })
      break
    }
    case 'mcp.call': {
      const tool = toolEditor(c)
      el.append(tool)
      el.read = tool.read
      break
    }
    case 'ui.input': {
      const fields = fieldsEditor(c.fields, '回答字段', true, false)
      el.append(fields)
      el.read = () => ({ fields: fields.read() })
      break
    }
    case 'ui.choose': {
      el.innerHTML =
        select('itemType', '候选项类型', typeChoices(c.itemType, false)) +
        check('multiple', '允许多选', c.multiple) +
        '<div class="two-col">' +
        input('min', '最少选择', c.min ?? 1, 'type="number" min="0" required') +
        input('max', '最多选择', c.max ?? '', 'type="number" min="0" placeholder="全部"') +
        '</div>'
      const type = el.querySelector('select'),
        multi = el.querySelector('[name=multiple]'),
        min = el.querySelector('[name=min]'),
        max = el.querySelector('[name=max]')
      multi.onchange = () => {
        el.querySelector('.two-col').hidden = min.disabled = max.disabled = !multi.checked
      }
      multi.onchange()
      el.read = () => ({
        itemType: type.value,
        multiple: multi.checked,
        ...(multi.checked
          ? { min: min.valueAsNumber, ...(max.value ? { max: max.valueAsNumber } : {}) }
          : {}),
      })
      break
    }
    case 'branch':
    case 'array.find':
    case 'array.filter':
      predicateEditor(el, n.kind, c)
      break
    case 'array.sort':
    case 'array.remove':
    case 'array.contains':
    case 'array.unique':
    case 'array.diff':
    case 'array.intersect':
    case 'array.project':
      arrayPropertyEditor(el, n.kind, c)
      break
    case 'field': {
      el.innerHTML = select('object', '对象类型', typed(shapeTypes, c.of)) + select('path', '属性', '')
      const [type, pick] = el.querySelectorAll('select')
      type.onchange = () => {
        pick.innerHTML = properties(type.value)
          .map((f) =>
            option(JSON.stringify(f.path), f.name + ' ' + typeName(f.type), JSON.stringify(c.path))
          )
          .join('')
      }
      type.onchange()
      el.read = () => ({ of: type.value, path: JSON.parse(pick.value) })
      break
    }
    case 'struct.make':
      dynamic(
        select(
          'type',
          '结构体',
          typed(
            shapeTypes.filter((t) => t !== 'task' && t !== 'document'),
            c.type
          )
        )
      )
      break
    case 'compare': {
      dynamic(select('type', '比较值类型', typeChoices(c.type)) + select('op', '比较方式', ''))
      const [type, op] = el.querySelectorAll('select')
      type.onchange = () => {
        op.innerHTML = operators(type.value, op.value || c.op)
      }
      type.onchange()
      break
    }
    case 'empty':
      dynamic(select('type', '检查类型', typeChoices(c.type)))
      for (const opt of [...el.querySelector('select').options])
        if (opt.value !== 'text' && !opt.value.endsWith('[]')) opt.remove()
      break
    case 'equals':
    case 'provided':
    case 'select':
    case 'debug.log':
    case 'debug.break':
      dynamic(select('type', n.kind === 'select' ? '输出类型' : '数据类型', typeChoices(c.type)))
      break
    case 'convert':
      dynamic(
        select('of', '输入类型', typeChoices(c.of, true, false)) +
          select('type', '目标类型', typeChoices(c.type, true, false)) +
          '<small>结构体和数组转为文本时生成 JSON。将 JSON 文本转入结构体时使用字段标识。</small>'
      )
      break
    case 'math':
    case 'between':
    case 'random':
      dynamic(
        select('type', '数值类型', typed(['int', 'decimal'], c.type)) +
          (n.kind === 'math' ? select('op', '运算', options(mathNames, c.op)) : '')
      )
      break
    case 'foreach':
    case 'array.at':
    case 'array.append':
    case 'array.slice':
    case 'array.count':
      dynamic(select('itemType', '元素类型', typeChoices(c.itemType, false)))
      break
    case 'fork':
    case 'switch':
    case 'pick':
    case 'ui.buttons':
      routeEditor(el, n.kind, c)
      break
    case 'array.make':
    case 'array.merge':
    case 'coalesce':
    case 'text.concat':
    case 'join': {
      el.innerHTML =
        (n.kind.startsWith('array.')
          ? select('itemType', '元素类型', typeChoices(c.itemType, false))
          : n.kind === 'coalesce'
            ? select('type', '数据类型', typeChoices(c.type))
            : '') +
        input(
          'count',
          n.kind === 'join' ? '汇合输入数' : '输入数量',
          c.count,
          'type="number" min="1" required'
        )
      const type = el.querySelector('select')
      el.read = () => ({
        count: el.querySelector('input').valueAsNumber,
        ...(type ? { [type.name]: type.value } : {}),
      })
      break
    }
    case 'file.search':
      dynamic(select('by', '搜索范围', options({ name: '文件名', content: '文件内容' }, c.by)))
      break
    case 'ui.diff':
      dynamic(select('mode', '对比方式', options({ pair: '修改前和修改后', patch: 'Git 差异文本' }, c.mode)))
      break
    case 'ui.show':
      dynamic(select('format', '展示格式', options({ markdown: 'Markdown', plain: '纯文本' }, c.format)))
      break
    case 'gate':
      el.innerHTML = check('open', '初始状态为打开', c.open)
      el.read = () => ({ open: el.querySelector('input').checked })
      break
    case 'end':
      el.innerHTML = select(
        'endState',
        '分支结果',
        options({ success: '成功', failed: '失败' }, c.failed ? 'failed' : 'success')
      )
      el.read = () => ({ failed: el.querySelector('select').value === 'failed' })
      break
    default:
      el.read = () => c
  }
  return el
}

export function configureNode(s, id) {
  const node = byID(s.g.nodes, id)
  if (!node) return
  const form = modalForm(
    '配置 ' + s.layout[id].name,
    (node.kind === 'event.operation'
      ? ''
      : input('label', '显示名称', node.label, 'placeholder="留空使用默认名称"')) +
      '<div class="node-config"></div>',
    '应用到画布',
    async (data) => {
      const updated = {
        ...node,
        inputs: { ...node.inputs },
        label: data.get('label') || '',
        config: config.read(),
      }
      if (prompt) updated.inputs.prompt = prompt.read()
      await s.replaceNode(updated)
    },
    'editor'
  )
  const config = nodeConfig(node)
  let prompt
  if (['ui.input', 'ui.choose', 'ui.confirm', 'ui.buttons', 'debug.break'].includes(node.kind)) {
    prompt = ruleEditor('text', portAt(s.layout[id], 'in:prompt').rule, '提示语', { multiline: true })
    config.prepend(prompt)
  }
  place(form, '.node-config', config)
}

// 能从图和当前值确定的代理可用于提示能力和候选模型。其他连线由执行时提供。
export function callAgent(s, id) {
  const wire = source(s.g, [id, 'agent'])
  const origin = wire && byID(s.g.nodes, wire[0])
  let v = wire ? null : portAt(s.layout[id], 'in:agent')?.rule?.default
  if (origin?.kind === 'constant') v = origin.config.value
  if (origin?.kind === 'agent.default') v = { resolve: 'projectAgent' }
  if (origin?.kind === 'agent.profile') v = { resolve: 'profile', profileId: origin.config.profileId }
  if (origin?.kind === 'variable.get')
    v = s.live.find((r) => r.variableId === origin.config.variableId)?.value
  if (v?.resolve)
    v = byID(S.profiles, v.resolve === 'profile' ? v.profileId : S.project.defaultProfileId)?.value
  return v
}

export function ruleForm(s, id, port, mode) {
  const node = byID(s.g.nodes, id)
  const path = node?.config?.path
  const target = node?.kind === 'variable.set' && port.id === 'value' ? path?.at(-1) : port.id
  const ext = ['mcpIds', 'skillIds'].includes(target) && port.type === 'text[]' ? target.slice(0, -3) : ''
  const inherit = ext && node?.kind === 'agent.call'
  const form = modalForm(
    '设置输入「' + port.name + '」（' + typeName(port.type) + '）',
    '<div class="slot"></div>' +
      (inherit ? '<small>指定空列表会清空本次调用的选择。代理配置保持不变。</small>' : ''),
    '应用到画布',
    () => s.change((g) => setRule(g, pair(id, port), rule.read()), [id])
  )
  // 点击节点上的加号直接填值。从检查面板打开时仍展示原有规则。
  const rule = ruleEditor(port.type, mode === 'default' ? {} : port.rule, '未收到连线值时', {
    extension: ext,
    reference: node?.kind.startsWith('document.') ? port.id : undefined,
    multiline: port.type === 'text' && !['model', 'name', 'title', 'path'].includes(port.id),
  })
  if (inherit) {
    const options = rule.querySelector('select').options
    options[0].textContent = '继承代理配置'
    options[1].textContent = '单独指定列表'
  }
  if (node?.kind === 'agent.call' && port.id === 'model') {
    const agent = callAgent(s, id)
    const options = rule.querySelector('select').options
    options[0].textContent = '继承代理主模型'
    options[1].textContent = '单独指定主模型'
    if (agent?.provider) {
      const editor = rule.querySelector('.value-control')
      const list = uid()
      editor.querySelector('input').setAttribute('list', list)
      editor.insertAdjacentHTML('beforeend', `<datalist id="${list}"></datalist><small class="model-info" hidden></small>`)
      modelSuggestions()(editor, agentSelection(agent))
    }
  }
  place(form, '.slot', rule)
  rule.querySelector('.value-control > .field > :is(input,textarea):enabled')?.focus()
}

export function variableForm(s, id) {
  const v = byID(s.g.variables, id)
  const form = modalForm(
    v ? '编辑变量' : '新建变量',
    input('name', '变量名称', v?.name, 'required autofocus') +
      select('varType', '变量类型', typeChoices(v?.type || 'text'), v ? 'disabled' : '') +
      select(
        'scope',
        '作用范围',
        options(
          { blueprint: '整张蓝图共享', run: '本次执行共享', branch: '当前分支独立' },
          v?.scope || 'blueprint'
        )
      ) +
      '<div class="slot"></div><small>蓝图共享值可以实时修改。每次执行都会重新初始化局部变量，分支在并发时复制当前值，汇合后新分支使用初始值。</small>',
    '应用到画布',
    (data) => {
      const entry = {
        id: id || uid(),
        name: data.get('name').trim(),
        type: sel.value,
        scope: data.get('scope'),
        initial: hasSession(sel.value) ? (sel.value.endsWith('[]') ? [] : null) : editor.read(),
      }
      return s.change((g) => {
        if (v) Object.assign(v, entry)
        else g.variables.push(entry)
      })
    }
  )
  const sel = form.elements.varType
  let editor
  sel.onchange = () => {
    if (hasSession(sel.value)) {
      const hint = document.createElement('small')
      hint.textContent = '初始值为空。请在运行时连接会话输出给变量赋值。共享同一会话的调用会依次执行。'
      place(form, '.slot', hint)
      return
    }
    editor = valueEditor(sel.value, v?.initial, '初始值', { multiline: true })
    place(form, '.slot', editor)
  }
  sel.onchange()
  if (v) {
    const used = s.g.nodes.some((n) => n.config?.variableId === id)
    form
      .querySelector('footer')
      .insertAdjacentHTML(
        'afterbegin',
        button(
          'var-delete',
          '删除变量',
          'trash',
          'text-btn danger-text',
          used ? 'disabled title="请先移除引用此变量的节点"' : ''
        ) + '<span class="space"></span>'
      )
    form.querySelector('[data-do=var-delete]').onclick = async () => {
      await s.change((g) => {
        g.variables = g.variables.filter((x) => x.id !== id)
      })
      $('#modal').close()
    }
  }
}
export function liveForm(s, id) {
  const v = byID(s.g.variables, id)
  const current = s.live.find((l) => l.variableId === id)
  if (!v || !current) return
  const base = 'blueprints/' + s.bid + '/variables/' + encodeURIComponent(id)
  async function reset() {
    await post(base + '/reset', {})
    changed(S.project.id)
  }
  if (hasSession(v.type, s.catalog)) {
    return modalForm(
      '当前值 ' + v.name,
      `<p>${esc(summary(v.type, current.value, s.catalog))}</p><small>清空共享变量后，其他引用仍可继续使用原会话。</small>`,
      '恢复初始值',
      reset
    )
  }
  const props = [{ path: [], name: '整个变量', type: v.type }, ...properties(v.type, true, s.catalog)]
  const form = modalForm(
    '当前值 ' + v.name,
    '<p class="notice running">保存后立即影响所有执行下一次对该变量的读取。</p>' +
      (props.length > 1
        ? select(
            'property',
            '写入范围',
            props.map((f, i) => option(i, f.name + ' ' + typeName(f.type, s.catalog))).join('')
          )
        : '') +
      '<div class="slot"></div>' +
      jsonPanel('当前完整值', current.value) +
      (v.type === 'task' ? actionLink('task/' + current.value.id, '查看看板上的任务', 'file') : '') +
      (v.type === 'document' ? actionLink('documents/' + current.value.id, '打开项目文档', 'file') : ''),
    '立即写入',
    async () => {
      const { path } = props[Number(sel?.value || 0)]
      await patch(base, { path, value: editor.read() })
      changed(S.project.id)
      toast('已更新实时变量')
    }
  )
  const sel = form.elements.property
  let editor
  function update() {
    const { type, path } = props[Number(sel?.value || 0)]
    const val = path.reduce((x, key) => x[key], current.value)
    const leaf = path.at(-1)
    editor =
      ['mcpIds', 'skillIds'].includes(leaf) && type === 'text[]'
        ? extensionChoices(leaf.slice(0, -3), val)
        : valueEditor(type, val, '新值', { catalog: s.catalog, multiline: true })
    place(form, '.slot', editor)
  }
  if (sel) sel.onchange = update
  update()
  form
    .querySelector('footer')
    .insertAdjacentHTML(
      'afterbegin',
      button('reset-var', '恢复初始值', 'refresh', 'text-btn') + '<span class="space"></span>'
    )
  form.querySelector('[data-do=reset-var]').onclick = async () => {
    try {
      await reset()
      $('#modal').close()
      toast('已恢复生效版初始值')
    } catch (err) {
      form.querySelector('.form-error').textContent = err.message
    }
  }
}

export function groupForm(s, fold) {
  const ids = realIDs(s.g, s.ids)
  const id = uid()
  const kind = fold ? '组合' : '分组'
  modalForm('新建' + kind, input('name', kind + '名称', '', 'required autofocus'), '创建' + kind, (data) =>
    s.change(
      (g) => {
        const group = { id, name: data.get('name').trim(), members: ids }
        if (fold) g.composites.push({ ...group, ports: [] })
        else g.groups.push(group)
      },
      [id],
      false
    )
  )
}

export function boundaryForm(s, id) {
  const c = byID(s.g.composites, id)
  const form = modalForm(
    '组合的外部引脚',
    input('group', '组合名称', c.name, 'required') +
      '<p class="hint">隐藏只改变外观。可勾选同类型的数据输入，合并为一个共用引脚。</p>' +
      c.ports
        .map((p, i) => {
          const label =
            (p.direction === 'in' ? '输入' : '输出') +
            ' ' +
            (p.type ? typeName(p.type) : '执行') +
            ' ' +
            p.targets.map((t) => s.layout[t[0]].name).join('、')
          return `<section class="definition">${input('pin-' + i, label, p.name, 'required')}
 <div class="row spread">${check('hide-' + i, '隐藏', p.hidden)}
 ${p.direction === 'in' && p.kind === 'data' ? check('merge-' + i, '合并输入') : ''}</div></section>`
        })
        .join('') +
      '<div class="combine stack"></div>',
    '应用到画布',
    (data) =>
      s.change(
        (g) => {
          const selected = checked()
          if (selected.length === 1) throw Error('请再勾选一个同类型的输入')
          const updated = structuredClone(c)
          updated.name = data.get('group')
          updated.ports.forEach((p, i) => {
            p.name = data.get('pin-' + i)
            p.hidden = data.has('hide-' + i)
          })
          if (selected.length > 1) {
            if (!rule) throw Error('仅能合并同类型的数据输入')
            mergeInputs(
              g,
              updated,
              selected.map((p) => p.id),
              data.get('common'),
              rule.read(),
              JSON.parse(data.get('origin'))
            )
          }
          Object.assign(c, updated)
        },
        [id]
      ),
    'editor'
  )
  const checked = () => c.ports.filter((p, i) => form.elements['merge-' + i]?.checked)
  const panel = form.querySelector('.combine')
  let rule
  form.onchange = (e) => {
    if (!e.target.name.startsWith('merge-')) return
    const pins = checked()
    panel.replaceChildren()
    rule = null
    if (pins.length < 2) return
    if (!pins.every((p) => p.type === pins[0].type)) {
      panel.textContent = '请选择类型相同的输入'
      return
    }
    const origins = pins.flatMap((p) => p.targets.map((t) => source(s.g, t))).filter(Boolean)
    const choices = origins
      .filter((v, i) => origins.findIndex((t) => same(t, v)) === i)
      .map((t) =>
        option(JSON.stringify(t), s.layout[t[0]].name + ' ' + portAt(s.layout[t[0]], 'out:' + t[1]).name)
      )
      .join('')
    panel.innerHTML =
      input('common', '合并后的名称', pins[0].name, 'required') +
      select('origin', '共用来源', choices + option('null', '不连接外部来源'))
    rule = ruleEditor(pins[0].type, pins[0].rule, '统一输入规则')
    panel.append(rule)
  }
}
