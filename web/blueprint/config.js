import {
  state as S, $, esc, jsonPanel, uid, modalForm, byID, option, input, select, check, button,
  post, patch, documentRoute, moduleEnabled, toast, actionLink, changed,
} from '../ui.js'
import {
  valueEditor, ruleEditor, typeChoices, typeName, extensionChoices, hasSession, wiredOnly,
  summary, agentSelection, modelSuggestions,
} from '../fields.js'
import { properties, source, pair, setRule, mergeInputs, realIDs, same, portAt } from './document.js'
import { changeEventDefinition, options } from './options.js'
import { nodeConfig } from './node-config.js'
import { inputFallback } from './cards.js'

const place = (form, sel, node) => form.querySelector(sel).replaceChildren(node)

export function configureNode(s, id) {
  const node = byID(s.g.nodes, id)
  if (!node) return
  const form = modalForm(
    '配置 ' + (changeEventDefinition(node.kind)?.name || s.layout[id].name),
    (node.kind.startsWith('event.operation.')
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
  if (['ui.input', 'ui.choose.single', 'ui.choose.multiple', 'ui.confirm', 'ui.buttons', 'debug.break'].includes(node.kind)) {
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
  if (origin?.kind === 'variable.get' || origin?.kind === 'variable.getField') {
    v = s.live.find((r) => r.variableId === origin.config.variableId)?.value
    if (origin.kind === 'variable.getField') v = origin.config.path.reduce((value, key) => value?.[key], v)
  }
  if (v?.resolve)
    v = byID(S.profiles, v.resolve === 'profile' ? v.profileId : S.project.defaultProfileId)?.value
  return v
}

export function ruleForm(s, id, port, mode) {
  const node = s.view.nodes.get(id)
  const target = node.kind === 'variable.setField' && port.id === 'value' ? node.config.path.at(-1) : port.id
  const ext = ['mcpIds', 'skillIds'].includes(target) && port.type === 'text[]' ? target.slice(0, -3) : ''
  const inherit = ext && node.kind === 'agent.call'
  const form = modalForm(
    '设置输入「' + port.name + '」（' + typeName(port.type) + '）',
    '<div class="slot"></div>' +
      (inherit ? '<small>指定空列表会清空本次调用的选择。代理配置保持不变。</small>' : ''),
    '应用到画布',
    () => s.change((g) => setRule(g, pair(id, port), rule.read()), [id])
  )
  // 点击节点上的加号直接填值。从检查面板打开时仍展示原有规则。
  const rule = ruleEditor(port.type, mode === 'default' ? {} : port.rule, '未收到值时', {
    noDefaultLabel: inputFallback(node, port, s.layout) ||
      (port.required ? '不设置默认值（运行时需要值）' : '不设置默认值（可省略）'),
    extension: ext,
    reference: node.kind.startsWith('document.') ? port.id : undefined,
    multiline: port.type === 'text' && !['model', 'name', 'title', 'path'].includes(port.id),
  })
  if (inherit) {
    const options = rule.querySelector('select').options
    options[0].textContent = '继承代理配置'
    options[1].textContent = '单独指定列表'
  }
  if (node.kind === 'call.progress' && port.id === 'percent') {
    const percent = rule.querySelector('input[type=number]')
    percent.min = 0
    percent.max = 100
  }
  if (node.kind === 'agent.call' && port.id === 'model') {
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
        initial: wiredOnly(sel.value) ? (sel.value.endsWith('[]') ? [] : null) : editor.read(),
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
    if (wiredOnly(sel.value)) {
      const hint = document.createElement('small')
      hint.textContent = hasSession(sel.value)
        ? '初始值为空。请在运行时连接会话输出给变量赋值。共享同一会话的调用会依次执行。'
        : '初始值为空。请在运行时连接「发布文件」的产物输出给变量赋值。'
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
  if (wiredOnly(v.type, s.catalog)) {
    return modalForm(
      '当前值 ' + v.name,
      `<p>${esc(summary(v.type, current.value, s.catalog))}</p><small>清空共享变量后，其他引用仍可继续使用原${hasSession(v.type, s.catalog) ? '会话' : '产物'}。</small>`,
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
      (v.type === 'document' && moduleEnabled('document') ? actionLink(documentRoute(S.project.id, current.value.id), '打开项目文档', 'file') : ''),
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
    rule = ruleEditor(pins[0].type, pins[0].rule, '统一输入规则', {
      noDefaultLabel: pins.some((p) => p.required) ? '不设置默认值（运行时需要值）' : '不设置默认值',
    })
    panel.append(rule)
  }
}
