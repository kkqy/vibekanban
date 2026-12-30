import { state as S, moduleEnabled, esc, jsonPanel, uid, byID, option, area, select, button, post, actionLink } from '../ui.js'
import { fieldsEditor, wiredOnly } from '../fields.js'
import { properties } from './document.js'
import { list, typed } from './options.js'

export function commandEditor(el, c) {
  const commands = S.project.commands || []
  el.innerHTML =
    select(
      'commandId',
      '项目命令',
      option('', '请选择命令') + list(commands, c.commandId),
      'required',
      '在项目设置中维护命令。返回非零退出码时走「未通过」，程序无法启动或超时走「执行失败」。'
    ) +
    '<pre class="path"></pre>' +
    (commands.length ? '' : button('project-edit', '前往项目设置添加命令', 'settings', 'btn'))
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
  el.read = () => ({ commandId: chosen.value })
}

// 文本格式化与代理提示词共用具名输入，只有代理调用需要声明输出。
export function templateEditor(el, kind, c) {
  const text = kind === 'text.format'
  const args = fieldsEditor(c.args, '具名输入')
  const prompt = promptEditor(c, args, text)
  el.append(args, prompt)
  let outputs
  if (!text) {
    outputs = fieldsEditor(c.outputs, '具名输出', { rules: false, allowWired: false })
    el.append(outputs)
    el.insertAdjacentHTML(
      'beforeend',
      '<p class="hint">代理受阻时从失败出口返回原因。无需在提示词里指定回复格式。未设置具名输出时读取「回复正文」，设置后可单独使用各个输出或读取完整的「结果 JSON」。</p>'
    )
  }
  el.read = () => ({
    args: args.read(),
    template: prompt.read(),
    ...(outputs ? { outputs: outputs.read() } : {}),
  })
}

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
        ? '运行时只读取已插入模板的具名输入或字段。'
        : '先用「提示词」连线传入的文本，未收到值时用引脚默认值。两者都没提供时才读取模板中引用的输入。'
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
      .filter((t) => t.kind === 'struct' && !wiredOnly('struct:' + t.id) && t.fields.every((f) => f.id in (schema.properties || {})))
      .map((t) => 'struct:' + t.id)
  if (schema?.enum)
    return S.catalog.types
      .filter((t) => t.kind === 'enum' && t.members.every((m) => schema.enum.includes(m.value)))
      .map((t) => 'enum:' + t.id)
  return []
}

export function toolEditor(el, c) {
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
        if (!moduleEnabled('agent')) throw Error('Agent 模块已停用')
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
}
