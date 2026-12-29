import { icon } from './icons.js'
import {
  state as S,
  esc,
  button,
  iconButton,
  empty,
  modalForm,
  showModal,
  byID,
  versionLabel,
  actionLink,
  input,
  check,
  option,
  select,
  uid,
  blankGraph,
  projectPath,
  request,
  post,
  patch,
  toast,
  changed,
  confirmAction,
} from './ui.js'
import { projectPicker } from './board.js'
import { fieldsEditor, typeName, valueEditor } from './fields.js'

const tabs = {
  blueprints: ['蓝图', '新建蓝图', 'blueprint-new'],
  operations: ['操作', '新建操作', 'op-new'],
  types: ['类型', '新建类型', 'type-new'],
}
export function catalogPage() {
  const [, label, key] = tabs[S.page]
  const content = S.page === 'blueprints' ? blueprints() : S.page === 'operations' ? operations() : types()
  return `<div class="page-title"><h1>蓝图</h1><div class="actions wrap">${S.page === 'blueprints' ? button('verification-new', '开发验收模板', 'check') : ''}${button(key, label, 'plus', 'btn primary')}</div></div>
 <div class="toolbar">${projectPicker()}<div class="tabs">${Object.entries(tabs)
   .map(([k, [text]]) => `<a href="#${k}" ${k === S.page ? 'aria-current="page"' : ''}>${text}</a>`)
   .join('')}</div></div>
 ${content}`
}

function blueprints() {
  const list = S.blueprints
  if (!list.length) return empty('network', '还没有蓝图', '用事件、动作和数据连线安排工作。')
  return `<div class="stack">${list
    .map((h) => {
      const attr = `data-id="${h.id}"`
      return `<article class="panel catalog-row">
 <span class="ext-icon ${h.enabled ? 'skill' : ''}">${icon('network', 22)}</span>
 <div class="stack"><div class="row wrap"><a href="#blueprint/${h.id}"><h2>${esc(h.name)}</h2></a>
 <span class="badge ${h.enabled ? 'done' : ''}">${h.enabled ? '已启用' : '已停用'}</span></div>
 <p class="${h.savedVersion !== h.activeVersion ? 'notice' : 'hint'}">${versionLabel(h)}</p></div>
 <div class="actions wrap">
 ${actionLink('history?blueprintId=' + h.id, h.activeRuns ? h.activeRuns + ' 次执行中' : '执行记录', 'history', 'text-btn')}
 ${button('toggle', h.enabled ? '停用' : '启用', h.enabled ? 'pause' : 'play', 'btn compact', attr)}
 ${actionLink('blueprint/' + h.id, '编辑', 'edit', 'btn compact')}
 ${iconButton('rename', '修改蓝图名称', 'settings', attr)}
 </div></article>`
    })
    .join('')}</div>`
}
function operations() {
  return `<p class="subtitle">每个操作都能作为蓝图中的同名事件入口。定义和修改操作不会触发执行。</p>
 <div class="stack">${
   S.catalog.operations
     .map((o) => {
       const attr = `data-id="${o.id}"`
       return `<article class="panel catalog-row"><span class="ext-icon mcp">${icon(o.target === 'task' ? 'file' : 'folder', 20)}</span>
  <div class="stack"><div class="row wrap"><h2>${esc(o.name)}</h2><span class="badge">${o.target === 'task' ? '任务' : '项目'}</span>${o.builtinKey ? '<small>内置</small>' : ''}${o.pinned ? '<small>已固定</small>' : ''}</div>
  <p class="hint">${o.params.length + ' 个参数'} · ${o.listenerCount ? o.listenerCount + ' 个有效入口' : '未关联有效蓝图 ' + actionLink('blueprints', '去编辑', '', 'text-btn')}</p></div>
  <div class="actions wrap">${o.listenerCount ? actionLink('history?events=1&operationId=' + o.id, '触发记录', 'history', 'text-btn') : ''}
  ${o.target === 'project' ? button('trigger', '执行', 'bolt', 'btn compact', `data-op="${o.id}"`) : ''}
  ${button('op-edit', '编辑', 'edit', 'btn compact', attr)}
  ${iconButton('op-copy', '复制到项目', 'copy', attr)}${o.builtinKey ? iconButton('op-reset', '恢复内置定义', 'refresh', attr) : ''}</div></article>`
     })
     .join('') || empty('bolt', '还没有操作')
 } </div>`
}

function types() {
  const items = (list, builtin) =>
    `<div class="agent-grid">${list
      .map((t) => {
        const members =
          t.kind === 'enum'
            ? t.members.map((m) => m.name + ' = ' + m.value)
            : t.fields.map((f) => f.name + ' · ' + typeName(f.type))
        return `<article class="panel stack"><div class="row"><h3>${esc(t.name)}</h3><span class="badge">${t.kind === 'enum' ? '枚举' : '结构体'}</span>
 <span class="space"></span>${builtin ? '' : iconButton('type-edit', '编辑类型', 'edit', `data-id="${t.id}"`)}</div><p class="hint">${esc(members.join('，'))}</p></article>`
      })
      .join('')}</div>`
  return `<p class="subtitle">自定义类型可以在操作参数、变量、请求表单和代理输出中重复使用。</p>${items(S.catalog.types)}
 <div class="section-title"><h2>内置复合类型与枚举</h2></div>${items(S.builtins, true)}`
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

function operationForm(op) {
  const form = modalForm(
    op ? '编辑操作' : '新建操作',
    input('name', '操作名称', op?.name, 'required autofocus placeholder="如，总结项目功能"') +
      select(
        'target',
        '使用位置',
        option('project', '项目操作', op?.target) + option('task', '任务操作', op?.target),
        op ? 'disabled' : ''
      ) +
      check('pinned', '固定到项目工具栏或任务卡片', op?.pinned) +
      '<div id="params"></div>' +
      '<small>修改参数名称会保留原有连线。变更参数类型后，请在相关蓝图中重新连接并保存。</small>',
    '保存操作',
    async (data) => {
      const body = {
        name: data.get('name'),
        target: op?.target || data.get('target'),
        pinned: data.has('pinned'),
        params: fields.read(),
      }
      if (op) await request('operations/' + op.id, 'PUT', body)
      else await post(projectPath('operations'), body)
      changed(S.project.id)
      toast('操作已保存，可在蓝图中添加同名事件')
    },
    'editor'
  )
  const fields = fieldsEditor(op?.params)
  form.querySelector('#params').append(fields)
}

async function copyOperation(op) {
  const tasks = op.params.filter((p) => p.type === 'task' && p.rule.default != null)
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
      })
      localStorage.setItem('vk-project', projectId)
      changed(projectId === S.project.id ? projectId : undefined)
      toast('已复制到 ' + byID(S.projects, projectId).name)
    }
  )
  const dest = form.elements.projectId
  if (!tasks.length) return
  dest.onchange = async () => {
    try {
      const id = dest.value
      const { cards } = await request('projects/' + id + '/board')
      if (id === dest.value)
        form.querySelector('.defaults').innerHTML = tasks
          .map((f) =>
            select(
              f.id,
              '重新选择「' + f.name + '」',
              option('', '请选择') + cards.map((c) => option(c.task.id, c.task.title)).join(''),
              'required'
            )
          )
          .join('')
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
  const form = modalForm(
    t ? '编辑类型' : '新建类型',
    input('name', '类型名称', t?.name, 'required autofocus') +
      select(
        'kind',
        '类型种类',
        option('struct', '结构体', t?.kind) + option('enum', '枚举', t?.kind),
        t ? 'disabled' : ''
      ) +
      '<div class="type-fields"></div>' +
      (t
        ? '<small>更换字段类型、增减字段或修改枚举值会创建新类型，原类型和连线保留。建议同时改名以便区分。</small>'
        : ''),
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
    },
    'editor'
  )
  const sel = form.elements.kind
  let fields
  sel.onchange = () => {
    fields = sel.value === 'struct' ? fieldsEditor(t?.fields, '结构体字段', false) : enumForm(t)
    form.querySelector('.type-fields').replaceChildren(fields)
  }
  sel.onchange()
}

function verificationForm() {
  const project = S.project
  if (!project.commands.length) {
    showModal('开发验收模板', `<div class="modal-body">添加一条项目测试命令后，就能让蓝图先运行测试，再交给独立会话审查。</div>
      <footer>${button('close', '取消')}${button('project-edit', '打开项目设置', 'settings', 'btn primary')}</footer>`)
    return
  }
  modalForm(
    '开发验收模板 · ' + project.name,
    '<p class="hint">用户添加未完成任务后，开发代理实现需求。项目测试和独立审查都通过，卡片才进入已完成。</p>' +
      input('name', '蓝图名称', '开发与自动验收', 'required') +
      select('commandId', '测试命令', project.commands.map((c) => option(c.id, c.name)).join('')) +
      select('reviewerId', '审查代理', option('', '跟随项目') + S.profiles.map((p) => option(p.id, p.name)).join(''), '', '每次审查都开启新会话。') +
      input('repairs', '最多修复次数', 2, 'type="number" min="0" step="1" required', '测试或审查未通过时，在开发会话中修复并重新验收。填 0 则直接退回未完成。') +
      '<p class="notice">创建后默认停用。启用前请先停用「默认开发」，以免同一需求开发两次。</p>',
    '创建并查看',
    async (data) => {
      const h = await post('projects/' + project.id + '/verification-blueprint', {
        ...Object.fromEntries(data), repairs: Number(data.get('repairs')),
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
