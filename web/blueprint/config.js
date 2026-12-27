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
  toast,
  actionLink,
  changed,
} from '../ui.js'
import { valueEditor, ruleEditor, fieldsEditor, typeChoices, typeName, extensionChoices } from '../fields.js'
import { properties, source, pair, setRule, mergeInputs, realIDs, same, portAt } from './document.js'
import { jsonPanel } from '../detail.js'

const place = (form, sel, node) => form.querySelector(sel).replaceChildren(node)
const list = (items, current) => items.map((x) => option(x.id, x.name, current)).join('')
const primitives = ['text', 'int', 'decimal', 'bool']
const typed = (arr, current) => arr.map((t) => option(t, typeName(t), current)).join('')

function promptEditor(c, args) {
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
      '提示词模板',
      template,
      'rows="6" placeholder="写下本次工作要求，在下方插入参数或字段"',
      '只会发送显式插入的内容。提示词引脚传入完整文本时优先使用连线。'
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
  }
  el.read = () => {
    const fields = args.read()
    const parts = []
    let start = 0
    for (const m of box.value.matchAll(/⟦([^⟧]+)⟧/g)) {
      if (m.index > start) parts.push({ text: box.value.slice(start, m.index) })
      const part = choices.get(m[1])
      if (!part || !byID(fields, part.input))
        throw Error('提示词引用的输入已移除，请重新插入「' + m[1] + '」')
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
      .filter((t) => t.kind === 'struct' && t.fields.every((f) => f.id in (schema.properties || {})))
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
      const select = bind(prop, '参数 · ' + key, c.inputTypes?.[key])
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
    el.read = () => Object.fromEntries([...el.querySelectorAll('select')].map((s) => [s.name, s.value]))
  }
  const shapeTypes = [
    'task',
    'agent',
    ...S.catalog.types.filter((t) => t.kind === 'struct').map((t) => 'struct:' + t.id),
  ]
  switch (n.kind) {
    case 'event.task':
      dynamic(
        select(
          'event',
          '事件',
          Object.entries(taskEvents)
            .map(([k, v]) => option(k, v, c.event))
            .join('')
        )
      )
      break
    case 'event.operation':
    case 'operation.emit':
      dynamic(
        select(
          'operationId',
          '操作',
          list(
            S.catalog.operations.filter((o) => n.kind === 'event.operation' || o.target === 'project'),
            c.operationId
          ),
          'required'
        )
      )
      break
    case 'agent.profile':
      dynamic(select('profileId', '代理配置', list(S.profiles, c.profileId), 'required'))
      break
    case 'constant': {
      el.innerHTML = select('dataType', '常量类型', typeChoices(c.type)) + '<div class="slot"></div>'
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
    case 'agent.call': {
      const args = fieldsEditor(c.args, '具名输入')
      const prompt = promptEditor(c, args)
      const outputs = fieldsEditor(c.outputs, '具名输出', false)
      el.append(args, prompt, outputs)
      el.insertAdjacentHTML(
        'beforeend',
        '<p class="hint">原始回复会单独保留。声明具名输出时，代理需要按字段标识返回 JSON 对象。</p>'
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
      const fields = fieldsEditor(c.fields, '回答字段')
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
    case 'field':
    case 'array.filter': {
      const field = n.kind === 'field'
      const current = field ? c.of : c.itemType
      el.innerHTML =
        select(
          'object',
          field ? '对象类型' : '元素类型',
          field ? typed(shapeTypes, current) : typeChoices(current, false)
        ) + select('path', field ? '属性' : '比较字段', '')
      const [type, pick] = el.querySelectorAll('select')
      type.onchange = () => {
        const items = properties(type.value)
        pick.innerHTML =
          (field ? '' : option('[]', '整个元素', JSON.stringify(c.path))) +
          items
            .map((f) =>
              option(JSON.stringify(f.path), f.name + ' · ' + typeName(f.type), JSON.stringify(c.path))
            )
            .join('')
      }
      type.onchange()
      el.read = () => ({ [field ? 'of' : 'itemType']: type.value, path: JSON.parse(pick.value) })
      break
    }
    case 'struct.make':
      dynamic(
        select(
          'type',
          '结构体',
          typed(
            shapeTypes.filter((t) => t !== 'task'),
            c.type
          )
        )
      )
      break
    case 'equals':
      dynamic(select('type', '比较值类型', typeChoices(c.type)))
      break
    case 'convert':
      dynamic(
        select('of', '输入类型', typeChoices(c.of)) + select('type', '目标类型', typed(primitives, c.type))
      )
      break
    case 'math':
      dynamic(
        select('type', '数值类型', typed(['int', 'decimal'], c.type)) +
          select(
            'op',
            '运算',
            ['加', '减', '乘', '除'].map((v, i) => option(['add', 'sub', 'mul', 'div'][i], v, c.op)).join('')
          )
      )
      break
    case 'foreach':
    case 'array.at':
    case 'array.count':
      dynamic(select('itemType', '元素类型', typeChoices(c.itemType, false)))
      break
    case 'fork':
    case 'join': {
      const fork = n.kind === 'fork'
      el.innerHTML = input(
        'count',
        fork ? '并发分支数' : '汇合输入数',
        fork ? c.outputs.length : c.count,
        `type="number" min="${fork ? 2 : 1}" required`
      )
      el.read = () => {
        const count = el.querySelector('input').valueAsNumber
        return fork ? { outputs: Array.from({ length: count }, (_, i) => c.outputs[i] || uid()) } : { count }
      }
      break
    }
    default:
      el.read = () => c
  }
  return el
}

export function configureNode(s, id) {
  const node = byID(s.g.nodes, id)
  if (!node) return
  const form = modalForm(
    '配置 · ' + s.layout[id].name,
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
      if (['ui.input', 'ui.choose'].includes(node.kind)) {
        updated.inputs.prompt = prompt.read()
      }
      await s.replaceNode(updated)
    },
    'editor'
  )
  const config = nodeConfig(node)
  let prompt
  if (['ui.input', 'ui.choose'].includes(node.kind)) {
    prompt = ruleEditor('text', portAt(s.layout[id], 'in:prompt').rule, '提示语', { multiline: true })
    config.prepend(prompt)
  }
  place(form, '.node-config', config)
}

export function ruleForm(s, id, port) {
  const node = byID(s.g.nodes, id)
  const path = node?.config?.path
  const target = node?.kind === 'variable.set' && port.id === 'value' ? path?.at(-1) : port.id
  const ext = ['mcpIds', 'skillIds'].includes(target) && port.type === 'text[]' ? target.slice(0, -3) : ''
  const inherit = ext && node?.kind === 'agent.call'
  const form = modalForm(
    '输入 · ' + port.name + ' · ' + typeName(port.type),
    '<div class="slot"></div>' +
      (inherit ? '<small>指定空列表会清空本次调用的选择。代理配置保持不变。</small>' : ''),
    '应用到画布',
    () => s.change((g) => setRule(g, pair(id, port), rule.read()), [id])
  )
  const rule = ruleEditor(port.type, port.rule, '未收到连线值时', {
    extension: ext,
    multiline: port.type === 'text' && !['model', 'sessionId', 'title', 'path'].includes(port.id),
  })
  if (inherit) {
    const options = rule.querySelector('select').options
    options[0].textContent = '继承代理配置'
    options[1].textContent = '单独指定列表'
  }
  if (node?.kind === 'agent.call' && port.id === 'model') {
    const agent = portAt(s.layout[id], 'in:agent').rule.default
    const provider =
      agent?.provider || byID(S.profiles, agent?.profileId || S.project.defaultProfileId)?.value?.provider
    const suggested = !source(s.g, [id, 'agent']) && byID(S.providers, provider)?.models
    if (suggested?.length) {
      rule.querySelector('input').setAttribute('list', 'suggested')
      rule.insertAdjacentHTML(
        'beforeend',
        `<datalist id="suggested">${suggested.map((m) => option(m, m)).join('')}</datalist>`
      )
    }
  }
  place(form, '.slot', rule)
}

export function variableForm(s, id) {
  const v = byID(s.g.variables, id)
  const form = modalForm(
    v ? '编辑变量' : '新建变量',
    input('name', '变量名称', v?.name, 'required autofocus') +
      select('varType', '变量类型', typeChoices(v?.type || 'text'), v ? 'disabled' : '') +
      '<div class="slot"></div><small>初始值在蓝图生效时用于新变量。修改当前值请使用实时变量面板。</small>',
    '应用到画布',
    (data) => {
      const entry = {
        id: id || uid(),
        name: data.get('name').trim(),
        type: sel.value,
        initial: editor.read(),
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
  const props = [{ path: [], name: '整个变量', type: v.type }, ...properties(v.type, true, s.catalog)]
  const form = modalForm(
    '当前值 · ' + v.name,
    '<p class="notice running">保存后立即影响所有执行下一次对该变量的读取。</p>' +
      (props.length > 1
        ? select(
            'property',
            '写入范围',
            props.map((f, i) => option(i, f.name + ' · ' + typeName(f.type, s.catalog))).join('')
          )
        : '') +
      '<div class="slot"></div>' +
      jsonPanel('当前完整值', current.value) +
      (v.type === 'task' ? actionLink('task/' + current.value.id, '查看看板上的任务', 'file') : ''),
    '立即写入',
    async () => {
      const { path } = props[Number(sel?.value || 0)]
      await patch(base, { path, value: editor.read() })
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
      await post(base + '/reset', {})
      $('#modal').close()
      toast('已恢复生效版初始值')
      changed()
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
            ' · ' +
            (p.type ? typeName(p.type) : '执行') +
            ' · ' +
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
        option(JSON.stringify(t), s.layout[t[0]].name + ' · ' + portAt(s.layout[t[0]], 'out:' + t[1]).name)
      )
      .join('')
    panel.innerHTML =
      input('common', '合并后的名称', pins[0].name, 'required') +
      select('origin', '共用来源', choices + option('null', '不连接外部来源'))
    rule = ruleEditor(pins[0].type, pins[0].rule, '统一输入规则')
    panel.append(rule)
  }
}
