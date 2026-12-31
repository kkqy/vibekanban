import { icon } from './icons.js'
import {
  state as S,
  moduleEnabled,
  esc,
  button,
  iconButton,
  empty,
  modalForm,
  showModal,
  byID,
  versionLabel,
  blueprintStatus,
  blueprintToggle,
  actionLink,
  input,
  check,
  option,
  select,
  uid,
  blankGraph,
  projectPath,
  selectProject,
  request,
  post,
  patch,
  toast,
  changed,
  confirmAction,
  targetNames,
} from './ui.js'
import { definition, fieldsEditor, typeName, valueEditor } from './fields.js'
import { documentChoices, documentNames, documentOptions } from './modules/document-options.js'

const tabs = {
  blueprints: ['蓝图', '新建蓝图', 'blueprint-new'],
  operations: ['操作', '新建操作', 'op-new'],
  types: ['类型', '新建类型', 'type-new'],
}
// 同一项目收到实时更新时，保留正在查看的条目与搜索词。
let directory = {}
export function catalogPage() {
  const [name, label, key] = tabs[S.page]
  const blue = S.page === 'blueprints'
  const ops = S.page === 'operations'
  const verification = blue && moduleEnabled('command') && moduleEnabled('agent')
  const split = S.style === 'b' || S.style === 'e'
  if (directory.page !== S.page || directory.project !== S.project.id)
    directory = { page: S.page, project: S.project.id, query: '' }

  function item(t, i, builtin = false) {
    const attr = `data-id="${esc(t.id)}"`
    const edit = blue ? 'blueprint/' + t.id : ops ? 'op-edit' : 'type-edit'
    const fields = ops ? t.params : t.kind === 'enum' ? t.members : t.fields
    const values = fields?.map((f) => [f.name, f.type ? typeName(f.type) : f.value])
    if (ops) for (const f of t.outputs || []) values.push(['返回 ' + f.name, typeName(f.type)])
    const info = blue ? versionLabel(t)
      : ops ? t.params.length + ' 个输入，' + (t.outputs?.length || 0) + ' 个输出，' + (t.listenerCount ? t.listenerCount + ' 个有效入口' : '未关联有效蓝图')
      : values.map(([k, v]) => k + (t.kind === 'enum' ? ' = ' : ' ') + v).join('，')
    const glyph = blue ? 'network' : ops ? ({ task: 'board', document: 'file', project: 'folder' })[t.target] : t.kind === 'enum' ? 'list' : 'cube'
    const tag = blue ? blueprintStatus(t)
      : ops ? targetNames[t.target]
      : t.kind === 'enum' ? '枚举' : '结构体'
    const source = t.moduleId ? '「' + t.moduleName + '」模块' : '内置'
    const marks = `<span class="badge ${blue && t.enabled && !t.problem ? 'done' : ''}">${tag}</span>
      ${blue && t.problem ? '<span class="notice">' + esc(t.problem) + '</span>' : ''}
      ${ops && t.target === 'document' && !moduleEnabled('document') ? '<span class="notice">文档模块已停用</span>' : ''}
      ${t.openKey ? '<span class="badge done">已开放</span><small>' + esc(t.openKey) + '</small>' : ''}
      ${builtin ? '<small>' + esc(source) + ' · 只读</small>' : t.builtinKey ? '<small>内置</small>' : ''}${t.pinned ? '<small>已固定</small>' : ''}`
    const action = (k, text, image) => button(k, text, image, 'btn compact', attr)
    let actions = ''
    if (blue)
      actions = actionLink(edit, '编辑', 'edit', 'btn compact') +
        blueprintToggle(t) +
        (t.problem ? actionLink('settings/modules', '模块管理', 'blocks', 'text-btn') : '') +
        action('rename', '改名', 'settings') +
        actionLink('history?blueprintId=' + t.id, t.activeRuns ? t.activeRuns + ' 次执行中' : '执行记录', 'history', 'text-btn')
    else if (ops)
      actions = (t.target === 'project' ? button('trigger', '执行', 'bolt', 'btn compact', `data-op="${esc(t.id)}"`) : '') +
        action(edit, '编辑', 'edit') +
        (t.target === 'project' ? action('op-access', '开放设置', 'globe') : '') +
        (t.openKey ? action('op-docs', '接口文档', 'book') : '') +
        action('op-copy', '复制到项目', 'copy') +
        (t.builtinKey ? action('op-reset', '恢复内置定义', 'refresh') : '') +
        (t.listenerCount ? actionLink('history?events=1&operationId=' + t.id, '触发记录', 'history', 'text-btn')
          : actionLink('blueprints', '关联蓝图', 'network', 'text-btn'))
    else if (!builtin) actions = action(edit, '编辑类型', 'edit')
    const path = blue ? ['生效版 v' + t.activeVersion, ...(t.savedVersion !== t.activeVersion ? ['待生效 v' + t.savedVersion] : []), t.activeRuns ? t.activeRuns + ' 次执行中' : '空闲']
      : ops ? [tag + '操作', t.name, t.listenerCount ? '蓝图入口' : '等待接入']
      : [tag, t.name, builtin ? source : '项目类型']
    const trail = `<span class="catalog-trail">${path.map((v) => '<span>' + esc(v) + '</span>').join(icon('right', 14))}</span>`
    const intro = `<span class="catalog-symbol">${S.style === 'c' ? String(i + 1).padStart(2, '0') : icon(glyph, 19)}</span>
      <span class="catalog-text"><span class="row wrap"><b>${esc(t.name)}</b>${marks}</span>
      <span class="${blue && t.activeVersion !== t.savedVersion ? 'notice' : 'hint'}">${esc(info)}</span></span>`
    const head = split ? `<button type="button" class="catalog-label" data-pick>${intro}${icon('right', 16)}</button>`
      : blue ? `<a class="catalog-label" href="#${esc(edit)}">${intro}</a>`
      : builtin ? `<div class="catalog-label">${intro}</div>` : button(edit, intro, '', 'catalog-label', attr)
    const controls = actions ? `<div class="actions wrap">${actions}</div>` : ''
    return `<article class="panel catalog-entry" data-entry="${esc(t.id)}">
      ${head}${S.style === 'd' ? trail : ''}
      ${split ? `<template><div class="row wrap"><h2>${esc(t.name)}</h2>${marks}</div>${trail}
        ${blue || ops ? '<p>' + esc(info) + '</p>' : ''}
        ${values?.length ? `<dl>${values.map(([k, v]) => '<dt>' + esc(k) + '</dt><dd>' + esc(v) + '</dd>').join('')}</dl>` : ''}
        ${controls}</template>` : controls}</article>`
  }
  const list = blue ? S.blueprints : ops ? S.catalog.operations : [...S.catalog.types, ...S.builtins]
  const hint = blue ? '停用后不再接收新事件，已开始的执行会继续。'
    : ops ? '每个操作都能作为蓝图中的同名事件入口。定义和修改操作不会触发执行。'
    : '自定义类型可以在操作参数、变量、请求表单和代理输出中重复使用。'
  return `<div class="page-title"><h1>${name}目录</h1><div class="actions wrap">${verification ? button('verification-new', '开发验收模板', 'check') : ''}${button(key, label, 'plus', 'btn primary')}</div></div>
    <div class="toolbar catalog-tools spread wrap"><div class="tabs">${Object.entries(tabs)
      .map(([k, [text]]) => `<a href="#${k}" ${k === S.page ? 'aria-current="page"' : ''}>${text}</a>`).join('')}</div>
      <label class="search">${icon('search', 16)}<input id="catalog-filter" type="search" placeholder="搜索${name}" aria-label="搜索${name}" value="${esc(directory.query)}"></label>
    </div>
    <div class="catalog-directory">
      <div class="catalog-list">${list.map((t, i) => item(t, i, !blue && !ops && i >= S.catalog.types.length)).join('')}</div>
      ${split ? '<section class="panel stack catalog-detail" aria-live="polite"></section>' : ''}
      <div class="catalog-empty" hidden>${list.length ? empty('search', '没有匹配项', '请换一个关键词。') : empty(blue ? 'network' : 'bolt', '还没有' + name, blue ? '用事件、动作和数据连线安排工作。' : '')}</div>
    </div><p class="hint catalog-hint">${hint}</p>`
}

export function bindCatalog() {
  const search = document.querySelector('#catalog-filter')
  const root = document.querySelector('.catalog-directory')
  const rows = [...root.querySelectorAll('[data-entry]')]
  const detail = root.querySelector('.catalog-detail')
  function pick(row) {
    directory.selected = row.dataset.entry
    for (const entry of rows) entry.querySelector('[data-pick]').setAttribute('aria-pressed', entry === row)
    detail.replaceChildren(row.querySelector('template').content.cloneNode(true))
  }
  if (detail) {
    for (const row of rows) row.querySelector('[data-pick]').onclick = () => pick(row)
  }
  search.oninput = () => {
    directory.query = search.value
    const term = directory.query.trim().toLowerCase()
    for (const row of rows) row.hidden = !row.querySelector('.catalog-text').textContent.toLowerCase().includes(term)
    const visible = rows.filter((row) => !row.hidden)
    root.querySelector('.catalog-empty').hidden = !!visible.length
    root.querySelector('.catalog-list').hidden = !visible.length
    if (detail) {
      detail.hidden = !visible.length
      if (visible.length) pick(visible.find((row) => row.dataset.entry === directory.selected) || visible[0])
    }
  }
  search.oninput()
}

function blueprintForm(h) {
  modalForm(
    h ? '重命名蓝图' : '新建蓝图',
    input('name', '蓝图名称', h?.name, 'autofocus required placeholder="如，需求评审"') +
      (h ? '' : '<small>新蓝图默认停用，完成连线并保存后即可启用。</small>'),
    h ? '保存' : '创建并编辑',
    async (data) => {
      const name = data.get('name')
      if (h) {
        await patch('blueprints/' + h.id, { name })
        changed(S.project.id)
      } else {
        const created = await post(projectPath('blueprints'), { name, graph: blankGraph(), enabled: false })
        location.hash = 'blueprint/' + created.id
      }
    }
  )
}

// 切换步骤只改变可见性，动态字段仍由原表单读写和校验。
function catalogForm(title, sections, label, submit) {
  const stepped = ['b', 'd', 'e'].includes(S.style)
  const controls = sections.map(([text], i) => `<button type="button"><span>0${i + 1}</span>${text}</button>`).join('')
  const content = sections.map(([text, body], i) => `<section class="catalog-section stack">
    <h3>${stepped ? '' : '<span>0' + (i + 1) + '</span>'}${text}</h3>${body}</section>`).join('')
  const form = modalForm(title, (stepped ? '<div class="catalog-steps">' + controls + '</div>' : '') + content, label, submit, 'editor catalog-form')
  if (!stepped) return form
  const steps = [...form.querySelectorAll('.catalog-steps button')]
  const panels = [...form.querySelectorAll('.catalog-section')]
  const save = form.querySelector('[type=submit]')
  let active = 0
  function selectStep(index) {
    active = index
    steps.forEach((step, i) => {
      step.setAttribute('aria-pressed', i === active)
      panels[i].hidden = i !== active
    })
    if (S.style === 'e') {
      save.textContent = active === steps.length - 1 ? label : '下一步'
      form.querySelector('.catalog-back').hidden = !active
    }
    form.querySelector('.form-body').scrollTop = 0
  }
  if (S.style === 'e') {
    save.insertAdjacentHTML('beforebegin', '<button class="btn catalog-back" type="button">上一步</button>')
    form.querySelector('.catalog-back').onclick = () => selectStep(active - 1)
    save.onclick = (e) => {
      if (active === steps.length - 1) return
      e.preventDefault()
      const invalid = panels[active].querySelector(':invalid')
      if (invalid) invalid.reportValidity()
      else selectStep(active + 1)
    }
  }
  steps.forEach((step, i) => { step.onclick = () => selectStep(i) })
  form.addEventListener('invalid', (event) => {
    if (event.target === form.querySelector(':invalid'))
      selectStep(panels.indexOf(event.target.closest('.catalog-section')))
  }, true)
  selectStep(0)
  return form
}

function operationForm(op) {
  const form = catalogForm(
    op ? '编辑操作' : '新建操作',
    [['基本信息', input('name', '操作名称', op?.name, 'required autofocus placeholder="如，总结项目功能"') +
      select(
        'target',
        '使用位置',
        Object.entries(targetNames).filter(([key]) => key !== 'document' || op || moduleEnabled('document'))
          .map(([key, name]) => option(key, name + '操作', op?.target)).join(''),
        op ? 'disabled' : ''
      ) +
      check('pinned', '固定到对应的工具栏或任务卡片', op?.pinned)],
     ['操作参数', '<div id="params"></div>' +
      '<small>请保持接口字段名稳定。改名保留连线，改类型需重连。修改参数后请保存相关蓝图，新版本生效后接口才会更新。</small>'],
     ['输出参数', '<div id="outputs"></div>' +
      '<small>在蓝图中连接「返回操作结果」并为每个输出提供值。文件请使用产物类型。</small>']],
    '保存操作',
    async (data) => {
      const body = {
        name: data.get('name'),
        target: op?.target || data.get('target'),
        pinned: data.has('pinned'),
        params: fields.read(),
        outputs: outputs.read(),
      }
      if (op) await request('operations/' + op.id, 'PUT', body)
      else await post(projectPath('operations'), body)
      changed(S.project.id)
      toast('操作已保存，可在蓝图中添加同名事件')
    }
  )
  const fields = fieldsEditor(op?.params, '输入', { usage: 'params' })
  const outputs = fieldsEditor(op?.outputs, '输出', { rules: false, usage: 'outputs' })
  form.querySelector('#params').append(fields)
  form.querySelector('#outputs').append(outputs)
}

async function copyOperation(op) {
  const tasks = op.params.filter((p) => p.type === 'task' && p.rule.default != null)
  const names = documentNames()
  const documents = new Map()
  function collect(type, value) {
    if (value == null) return
    if (type === 'document') documents.set(value.id, names.get(value.id) || value.title + ' · ' + value.id.slice(0, 6))
    else if (type.endsWith('[]')) value.forEach(v => collect(type.slice(0, -2), v))
    else if (type.startsWith('struct:'))
      for (const f of definition(type).fields) collect(f.type, value[f.id])
  }
  for (const param of op.params) collect(param.type, param.rule.default)
  const other = S.projects.find((p) => p.id !== S.project.id) || S.project
  const form = modalForm(
    '复制「' + op.name + '」',
    select('projectId', '目标项目', S.projects.map((p) => option(p.id, p.name, other.id)).join('')) +
      '<div class="stack defaults"></div><small>将复制操作和关联类型。需要在目标项目的蓝图中接入新事件。</small>',
    '复制',
    async (data) => {
      const projectId = data.get('projectId')
      await post('operations/' + op.id + '/copy', {
        projectId,
        taskDefaults: Object.fromEntries(tasks.map((p) => [p.id, Number(data.get(p.id))])),
        documentDefaults: Object.fromEntries([...documents.keys()].map(id => [id, data.get('doc-' + id)])),
      })
      selectProject(projectId)
      changed(projectId === S.project.id ? projectId : undefined)
      toast('已复制到 ' + byID(S.projects, projectId).name)
    }
  )
  const dest = form.elements.projectId
  if (!tasks.length && !documents.size) return
  dest.onchange = async () => {
    try {
      const id = dest.value
      const [board, choices] = await Promise.all([
        tasks.length ? request('projects/' + id + '/board') : null,
        documents.size ? documentChoices(id) : null,
      ])
      if (id === dest.value)
        form.querySelector('.defaults').innerHTML = tasks
          .map((f) =>
            select(
              f.id,
              '重新选择「' + f.name + '」',
              option('', '请选择') + board.cards.map((c) => option(c.task.id, c.task.title)).join(''),
              'required'
            )
          )
          .join('') + [...documents].map(([doc, title]) =>
            select('doc-' + doc, '替换文档「' + title + '」',
              option('', '请选择目标文档') + documentOptions(doc, choices), 'required',
              choices.documents.length ? '' : '请先在目标项目中新建文档。')
          ).join('')
    } catch (err) {
      toast(err.message, true)
    }
  }
  await dest.onchange()
}

function enumForm(t) {
  const el = document.createElement('div')
  el.className = 'stack'
  el.innerHTML =
    select(
      'base',
      '成员值类型',
      ['text', 'int', 'decimal', 'bool'].map((v) => option(v, typeName(v), t?.base)).join('')
    ) +
    `<div class="row spread"><h3>成员</h3>${button('member', '添加', 'plus', 'btn compact')}</div><div class="stack"></div>`
  const base = el.querySelector('select'),
    list = el.lastElementChild
  function add(m = {}) {
    const row = document.createElement('div')
    row.className = 'array-row'
    row.innerHTML =
      input('name', '名称', m.name, 'required') + iconButton('remove-member', '移除成员', 'close')
    row.lastElementChild.onclick = () => row.remove()
    row.update = () => {
      row.querySelector('.value-control')?.remove()
      const editor = valueEditor(base.value, base.value === t?.base ? m.value : undefined, '成员值')
      row.insertBefore(editor, row.lastElementChild)
      row.read = () => ({ id: m.id || uid(), name: row.querySelector('input').value, value: editor.read() })
    }
    row.update()
    list.append(row)
  }
  base.onchange = () => [...list.children].forEach((r) => r.update())
  el.querySelector('button').onclick = () => add()
  ;(t?.members || [{}]).forEach(add)
  el.read = () => ({ base: base.value, members: [...list.children].map((r) => r.read()) })
  return el
}

function typeForm(t) {
  const form = catalogForm(
    t ? '编辑类型' : '新建类型',
    [['基本信息', input('name', '类型名称', t?.name, 'required autofocus') +
      select(
        'kind',
        '类型种类',
        option('struct', '结构体', t?.kind) + option('enum', '枚举', t?.kind),
        t ? 'disabled' : ''
      )],
     ['类型定义', '<div class="type-fields"></div>' +
      (t
        ? '<small>更换字段类型、增减字段或修改枚举值会创建新类型，原类型和连线保留。建议同时改名以便区分。</small>'
        : '')]],
    '保存类型',
    async (data) => {
      const kind = sel.value
      const value = {
        name: data.get('name'),
        kind,
        ...(kind === 'struct' ? { fields: fields.read() } : fields.read()),
      }
      const result = t
        ? await request('types/' + t.id, 'PUT', value)
        : await post(projectPath('types'), value)
      changed(S.project.id)
      toast(t && result.id !== t.id ? '已建立新类型，原类型已保留' : '类型已保存')
    }
  )
  const sel = form.elements.kind
  let fields
  sel.onchange = () => {
    fields = sel.value === 'struct' ? fieldsEditor(t?.fields, '结构体字段', { rules: false, usage: 'struct' }) : enumForm(t)
    form.querySelector('.type-fields').replaceChildren(fields)
  }
  sel.onchange()
}

async function verificationForm() {
  const project = S.project
  if (!project.commands.length) {
    showModal('开发验收模板', `<div class="modal-body">添加一条项目测试命令后，就能让蓝图先运行测试，再交给独立会话审查。</div>
      <footer>${button('close', '取消')}${button('project-edit', '打开项目设置', 'settings', 'btn primary')}</footer>`)
    return
  }
  // Git 仅提供蓝图节点，模块导航里没有页面可用于判断是否可用。
  const git = byID(await request('modules'), 'git')
  const workspace = git?.enabled && !git.problem
    ? check('workspace', '使用独立 Git 工作区，人工验收后合并') +
      '<small>请使用 Git 仓库根目录并配置提交身份。验收前会在任务分支提交修改和未忽略的新文件，接受后合并到本地原分支。</small>'
    : '<small>要在独立工作区验收，请先在模块管理中启用并配置 Git。</small>'
  catalogForm(
    '开发验收模板',
    [['基本信息', '<p class="hint">用户添加未完成任务后，开发代理实现需求。项目测试和独立审查都通过，卡片才进入已完成。</p>' +
      input('name', '蓝图名称', '开发与自动验收', 'required') +
      workspace],
     ['测试与独立审查', select('commandId', '测试命令', project.commands.map((c) => option(c.id, c.name)).join('')) +
      select('reviewerId', '审查代理', option('', '跟随项目') + S.profiles.map((p) => option(p.id, p.name)).join(''), '', '每次审查都开启新会话。')],
     ['未通过时', input('repairs', '最多修复次数', 2, 'type="number" min="0" step="1" required', '测试或审查未通过时，在开发会话中修复并重新验收。填 0 则直接退回未完成。') +
      '<p class="notice">创建后默认停用。启用前请先停用「默认开发」，以免同一需求开发两次。</p>']],
    '创建并查看',
    async (data) => {
      const h = await post('projects/' + project.id + '/verification-blueprint', {
        ...Object.fromEntries(data), workspace: data.has('workspace'), repairs: Number(data.get('repairs')),
      })
      location.hash = 'blueprint/' + h.id
    }
  )
}

export const catalogActions = {
  'verification-new': verificationForm,
  'blueprint-new': () => blueprintForm(),
  rename: ({ id }) => blueprintForm(byID(S.blueprints, id)),
  toggle: async ({ id }) => {
    const enabled = !byID(S.blueprints, id).enabled
    await patch('blueprints/' + id, { enabled })
    toast(enabled ? '蓝图已启用' : '已停止接收新事件，已有执行继续运行')
    changed(S.project.id)
  },
  'op-new': () => operationForm(),
  'op-edit': ({ id }) => operationForm(byID(S.catalog.operations, id)),
  'op-copy': ({ id }) => copyOperation(byID(S.catalog.operations, id)),
  'op-reset': async ({ id }) => {
    if (
      !(await confirmAction('恢复内置操作？', '将恢复该操作的名称和参数，保留固定位置与原有蓝图。', '恢复'))
    )
      return
    await post('operations/' + id + '/reset', {})
    changed(S.project.id)
    toast('已恢复内置操作')
  },
  'type-new': () => typeForm(),
  'type-edit': ({ id }) => typeForm(byID(S.catalog.types, id)),
}
