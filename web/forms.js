import { projectSetup } from './project-setup.js'
import { icon } from './icons.js'
import {
  state,
  $,
  esc,
  option,
  showModal,
  modalForm,
  button,
  uid,
  moduleEnabled,
  toast,
  request,
  post,
  patch,
  stages,
  byID,
  input,
  area,
  select,
  changed,
  navigateOrRefresh,
  selectProject,
  actionLink,
} from './ui.js'
import { profileOptions, parameterForm, summary, includesType } from './fields.js'
import { documentChoices } from './document-options.js'

function commandEditor(host, commands) {
  const presets = {
    Go: ['test\n./...', 'build\n./...', 'fmt\n./...', 'vet\n./...'],
    npm: ['test', 'run\nbuild', 'run\nformat', 'run\nlint'],
  }
  const purposes = ['测试', '构建', '格式化', '静态检查']
  host.innerHTML =
    '<div class="row spread"><b>项目命令</b>' +
    button('add-command', '添加命令', 'plus', 'text-btn') +
    '</div>' +
    '<small>蓝图可按名称选用。程序在后端运行，参数每行一项，原样传入。</small><div class="command-list stack"></div>'
  const list = host.querySelector('.command-list')
  function append(cmd) {
    const row = document.createElement('details')
    row.className = 'addon'
    row.open = !cmd
    row.dataset.id = cmd?.id || uid()
    row.innerHTML = `<summary>${icon('terminal', 16)}<span>${esc(cmd?.name || '新命令')}</span>${icon('down', 14)}</summary>
      <div class="stack command-fields">
        ${select('tool', '工具', ['自定义', ...Object.keys(presets)].map(name => option(name, name)).join(''))}
        ${select('purpose', '预设用途', purposes.map((name, i) => option(i, name)).join(''))}
        ${input('cmdName', '命令名称', cmd?.name, 'required placeholder="如，单元测试"')}
        <div class="two-col">${input('program', '可执行程序', cmd?.program, 'required placeholder="如，go" spellcheck="false"')}${input('directory', '工作目录', cmd?.directory, 'placeholder="项目根目录" spellcheck="false"')}</div>
        ${area('args', '参数', (cmd?.args || []).join('\n'), 'rows="3" placeholder="每行填写一个参数" spellcheck="false"')}
        <div class="two-col">${input('timeout', '超时秒数', cmd?.timeout || '', 'type="number" min="0" step="1" placeholder="跟随全局时限"')}
        <div class="row">${button('remove-command', '移除命令', 'trash', 'text-btn danger-text')}</div></div>
      </div>`
    const get = (name) => row.querySelector('[name=' + name + ']')
    const title = get('cmdName')
    title.oninput = () => {
      row.querySelector('summary span').textContent = title.value.trim() || '新命令'
    }
    const tool = get('tool')
    const purpose = get('purpose')
    purpose.closest('.field').hidden = true
    tool.onchange = purpose.onchange = () => {
      const args = presets[tool.value]
      purpose.closest('.field').hidden = !args
      if (!args) return
      title.value = tool.value + ' ' + purposes[purpose.value]
      title.oninput()
      get('program').value = tool.value === 'Go' ? 'go' : 'npm'
      get('args').value = args[purpose.value]
    }
    row.querySelector('[data-do=remove-command]').onclick = () => row.remove()
    row.read = () => ({
      id: row.dataset.id,
      name: title.value.trim(),
      program: get('program').value.trim(),
      args: get('args').value ? get('args').value.split('\n') : [],
      directory: get('directory').value.trim(),
      timeout: Number(get('timeout').value),
    })
    list.append(row)
    if (!cmd) title.focus()
  }
  commands.forEach(append)
  host.querySelector('[data-do=add-command]').onclick = () => append()
  return () => [...list.children].map((row) => row.read())
}

export function projectEditor(project) {
  const editing = !!project
  const limit = project?.concurrency || 0
  const mode = limit > 1 ? 'custom' : String(limit)
  const agents = moduleEnabled('agent')
  const picker = agents ? select(
    'defaultProfileId',
    '默认代理',
    option('', editing ? '暂不设置' : '自动选择可用代理', project?.defaultProfileId) +
      profileOptions(project?.defaultProfileId)
  ) + select('limit', '项目代理并发上限',
    option('0', '跟随全局', mode) + option('1', '逐个执行', mode) + option('custom', '自定义', mode), '',
    '所有项目共用 ' + state.data.concurrency + ' 个运行名额。') +
    input('concurrency', '最多同时运行', limit > 1 ? limit : 2, 'type="number" min="1" step="1" required') : ''
  const hint = agents
    ? '代理将直接在项目目录工作。' + (editing ? '' : '新项目会启用默认开发蓝图，可在蓝图页停用。')
    : editing ? '' : 'Agent 模块已停用。默认开发蓝图会保留，启用模块后可在项目设置中选择默认代理。'
  const form = modalForm(
    editing ? '项目设置' : '新建项目',
    (editing ? '' : '<div class="project-modes" role="group" aria-label="创建方式"></div>') +
      '<section class="project-setup stack"></section><fieldset class="project-options stack">' +
      area('description', '项目说明', project?.description, 'rows="2" placeholder="可选，简要说明项目的用途和范围"') +
      picker +
      '<section class="project-commands stack"></section>' +
      (hint ? '<p class="hint">' + hint + '</p>' : '') + '</fieldset>',
    editing ? '保存设置' : '创建项目',
    async (data) => {
      const body = { description: data.get('description'), commands: commands() }
      if (agents && moduleEnabled('agent')) {
        body.concurrency = Number(data.get('concurrency') || data.get('limit'))
        if (editing || data.get('defaultProfileId')) body.defaultProfileId = data.get('defaultProfileId') || null
      }
      const saved = await save(body)
      if (!saved) return false
      if (editing) changed()
      else {
        selectProject(saved.id)
        navigateOrRefresh('board')
      }
      toast(editing ? '项目设置已保存' : '已打开项目「' + saved.name + '」')
    },
    editing ? 'editor project-editor' : 'editor project-editor project-creator'
  )
  const { limit: choice, concurrency } = form.elements
  if (choice) {
    choice.onchange = () => {
      concurrency.closest('.field').hidden = concurrency.disabled = choice.value !== 'custom'
    }
    choice.onchange()
  }
  const save = projectSetup(form, project)
  const host = form.querySelector('.project-commands')
  if (editing) form.querySelector('.form-error').before(host)
  const commands = commandEditor(host, project?.commands || [])
}

export function taskEditor(task, status = 'todo') {
  const project = state.project
  const projectId = task?.projectId || project.id
  const selected = task?.status || status
  const auto = state.blueprints.some((b) => b.enabled && !b.problem)
  const form = modalForm(
    task ? '编辑任务' : '在「' + project.name + '」新建任务',
    input('title', '任务标题', task?.title, 'required autofocus placeholder="如，订单列表支持导出 CSV"') +
      area('content', '任务内容', task?.content, 'rows="6" placeholder="写下需求、限制和验收方式"') +
      select('status', '任务状态', stages.map((col) => option(col.id, col.title, selected)).join('')) +
      (!task
        ? `<small>${auto ? '创建后将按已启用且可用的蓝图处理。' : '暂无蓝图接收事件，任务将保留在所选列。'}</small>`
        : ''),
    task ? '保存修改' : '创建任务',
    async (data) => {
      const body = Object.fromEntries(data)
      if (task) {
        for (const [key, value] of initial) {
          if (body[key] === value) delete body[key]
        }
        if (!Object.keys(body).length) return
        await patch('tasks/' + task.id, body)
      } else {
        const created = await post('projects/' + projectId + '/tasks', body)
        if (state.project?.id === projectId) {
          if (state.style === 'e') state.focusTaskId = created.task.id
          state.search = ''
          state.archived = false
        }
      }
      changed(projectId)
      toast(task ? '任务已更新' : '已在「' + project.name + '」创建任务')
    },
    'editor task-editor'
  )
  const initial = task && new FormData(form)
  form.onkeydown = (e) => {
    if (e.key === 'Enter' && !e.isComposing && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      form.requestSubmit(form.querySelector('[type=submit]'))
    }
  }
}

export async function triggerOperation(op, taskId, documentId) {
  const run = async (args) => {
    const d = await post('operations/' + op.id + '/trigger', {
      args,
      ...(taskId ? { taskId: Number(taskId) } : {}),
      ...(documentId ? { documentId } : {}),
    })
    if (!d.runIds.length) {
      changed(state.project.id)
      toast('未关联有效蓝图')
      return
    }
    if ($('#modal').open) $('#modal').close()
    if ($('#task').open) $('#task').close()
    location.hash = d.callId ? 'calls/' + d.callId : 'event/' + d.eventId
  }
  if (!op.listenerCount) {
    showModal(
      esc(op.name),
      `<div class="modal-body"><p>未关联有效蓝图。添加同名事件入口并启用蓝图后即可执行。</p></div><footer>${actionLink('blueprints', '去编辑', 'network', 'btn primary')}</footer>`
    )
    return
  }
  if (!op.params.length) return run({})
  const choices = op.params.some(f => includesType(f.type, 'document')) ? await documentChoices(state.project.id) : null
  const fields = parameterForm(op.params, { choices })
  const form = modalForm(op.name, '<div class="arguments"></div>', '执行', () => run(fields.read()))
  form.querySelector('.arguments').append(fields)
}

export async function answerRequest(id) {
  const q = await request('requests/' + id)
  if (q.state !== 'pending') {
    toast('该请求已经结束')
    return
  }
  const r = await request('runs/' + q.runId + '?summary=true')
  const rev = await request('blueprints/' + r.run.blueprintId + '?version=' + r.run.version)
  const ctx = `<small>${esc(byID(state.projects, q.projectId)?.name)} / ${esc(rev.blueprint.name)} v${r.run.version}${q.taskIds.length ? ' / 任务 #' + q.taskIds.join('、#') : ''}</small>`
  if (q.kind === 'buttons' || q.kind === 'breakpoint') {
    const paused = q.kind === 'breakpoint'
    const view = paused
      ? `<div class="stack"><b>观察值</b><pre class="path">${esc(q.value == null ? '未提供' : typeof q.value === 'string' ? q.value : JSON.stringify(q.value, null, 2))}</pre>${actionLink('run/' + q.runId + '/' + q.stepId, '检查执行数据', 'activity', 'text-btn')}</div>`
      : `<div class="answer-actions">${q.buttons.map((b, i) => `<button type="submit" class="btn${i === 0 ? ' primary' : ''}" data-option="${i}">${esc(b.name)}</button>`).join('')}</div>`
    let selected
    const form = modalForm(
      paused ? '执行已暂停' : q.buttons[0]?.id === 'confirm' ? '请求确认' : '选择下一步',
      ctx + `<p class="answer-prompt">${esc(q.prompt)}</p>` + view,
      '继续执行',
      async () => {
        if (!paused && selected === undefined) return false
        await post(
          'requests/' + id + '/answer',
          paused ? { action: 'submit' } : { action: 'submit', indices: [selected] }
        )
        changed(q.projectId)
        toast('已提交，流程继续执行')
      },
      'editor',
      '稍后处理'
    )
    if (paused) {
      form.querySelector('a').onclick = () => $('#modal').close()
      return
    }
    form.querySelector('footer [type=submit]').remove()
    for (const btn of form.querySelectorAll('[data-option]'))
      btn.onclick = () => {
        selected = Number(btn.dataset.option)
      }
    addCancel(form, q)
    return
  }
  const isInput = q.kind === 'input'
  const tasks =
    isInput && state.project?.id !== q.projectId
      ? (await request('projects/' + q.projectId + '/board?includeArchived=true')).cards.map((c) => c.task)
      : undefined
  const documents = isInput && q.fields.some(f => includesType(f.type, 'document', rev.catalog))
    ? await documentChoices(q.projectId) : null
  const fields = isInput ? parameterForm(q.fields, { catalog: rev.catalog, tasks, choices: documents }) : null
  const choices = isInput
    ? ''
    : `<fieldset class="options"><legend>${q.multiple ? `请选择 ${q.min} 至 ${q.max} 项` : '请选择一项'}</legend>
 ${q.items.map((v, i) => `<div class="pick"><div class="row"><input id="pick-${i}" type="${q.multiple ? 'checkbox' : 'radio'}" name="indices" value="${i}" ${q.multiple ? '' : 'required'}><label for="pick-${i}">${esc(summary(q.itemType, v, rev.catalog))}</label></div>${v?.content ? `<p>${esc(v.content)}</p>` : ''}${v && typeof v === 'object' ? `<details><summary>查看完整内容</summary><pre class="path">${esc(JSON.stringify(v, null, 2))}</pre></details>` : ''}</div>`).join('')}</fieldset>`
  const form = modalForm(
    isInput ? '回答请求' : '选择条目',
    ctx + `<p>${esc(q.prompt)}</p><div class="arguments">${choices}</div>`,
    '提交',
    async (data) => {
      const body = isInput ? { values: fields.read() } : { indices: data.getAll('indices').map(Number) }
      await post('requests/' + id + '/answer', { action: 'submit', ...body })
      changed(q.projectId)
      toast('已提交，流程继续执行')
    },
    'editor',
    '稍后处理'
  )
  if (fields) form.querySelector('.arguments').append(fields)
  if (q.multiple) {
    const legend = form.querySelector('legend')
    const tip = legend.textContent
    form.onchange = () => {
      const count = form.querySelectorAll('input:checked').length
      legend.textContent = tip + '，已选 ' + count + ' 项'
      form.querySelector('[type=submit]').disabled = count < q.min || count > q.max
    }
    form.onchange()
  }
  addCancel(form, q)
}

function addCancel(form, { id, projectId }) {
  form
    .querySelector('footer')
    .insertAdjacentHTML(
      'afterbegin',
      '<button type="button" class="text-btn danger-text decide-cancel">取消请求</button><span class="space"></span>'
    )
  form.querySelector('.decide-cancel').onclick = async () => {
    try {
      await post('requests/' + id + '/answer', { action: 'cancel' })
      $('#modal').close()
      changed(projectId)
      toast('已取消请求')
    } catch (err) {
      form.querySelector('.form-error').textContent = err.message
    }
  }
}
