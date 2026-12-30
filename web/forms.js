import { sectionEditor } from './manage-forms.js'
import { projectSetup } from './project-setup.js'
import { icon } from './icons.js'
import {
  state,
  $,
  $$,
  esc,
  option,
  showModal,
  modalForm,
  button,
  uid,
  api,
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
import { agentFields, agentSelection, launchOptions, modelSuggestions, profileOptions, parameterForm, summary, includesType } from './fields.js'
import { documentChoices } from './document-options.js'
import { modelFields, readModelFields } from './model-options.js'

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
  const picker = select(
    'defaultProfileId',
    '默认代理',
    option('', editing ? '暂不设置' : '自动选择可用代理', project?.defaultProfileId) +
      profileOptions(project?.defaultProfileId)
  )
  const form = modalForm(
    editing ? '项目设置' : '新建项目',
    (editing ? '' : '<div class="project-modes" role="group" aria-label="创建方式"></div>') +
      '<section class="project-setup stack"></section><fieldset class="project-options stack">' +
      area('description', '项目说明', project?.description, 'rows="2" placeholder="可选，简要说明项目的用途和范围"') +
      picker +
      select('limit', '项目代理并发上限',
        option('0', '跟随全局', mode) + option('1', '逐个执行', mode) + option('custom', '自定义', mode), '',
        '所有项目共用 ' + state.data.concurrency + ' 个运行名额。') +
      input('concurrency', '最多同时运行', limit > 1 ? limit : 2, 'type="number" min="1" step="1" required') +
      '<section class="project-commands stack"></section>' +
      '<p class="hint">代理将直接在项目目录工作。' + (editing ? '' : '新项目会启用默认开发蓝图，可在蓝图页停用。') + '</p></fieldset>',
    editing ? '保存设置' : '创建项目',
    async (data) => {
      const body = { description: data.get('description'), commands: commands(), concurrency: Number(data.get('concurrency') || data.get('limit')) }
      if (editing || data.get('defaultProfileId'))
        body.defaultProfileId = data.get('defaultProfileId') || null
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
  choice.onchange = () => {
    concurrency.closest('.field').hidden = concurrency.disabled = choice.value !== 'custom'
  }
  choice.onchange()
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

export function profileEditor(profile) {
  const form = modalForm(
    profile?.id ? '编辑代理配置' : '新建代理配置',
    input('name', '配置名称', profile?.name, 'required autofocus placeholder="日常审查"') +
      '<div class="profile-control"></div><p class="hint extension-note">以上选择只影响看板附加的扩展。客户端还可能加载自己的配置。</p>',
    '保存配置',
    async (data) => {
      const body = { name: data.get('name'), value: fields.read() }
      if (profile?.id) await request('profiles/' + profile.id, 'PUT', body)
      else await post('profiles', body)
      changed()
      toast('代理配置已保存')
    },
    'editor management-editor profile-editor'
  )
  const fields = agentFields(profile?.value, true)
  form.querySelector('.profile-control').append(fields)
  fields.prepend(form.elements.name.closest('.field'))
  fields.append(form.querySelector('.extension-note'))
  sectionEditor(form, [
    ['名称与客户端', 'robot', '.field:has([name=name], [name=provider]), .ability, p:not(.extension-note)'],
    ['接入与启动', 'network', '.profile-links, .profile-note'],
    ['模型与指令', 'cube', '.model-editor, .field:has([name=instructions])'],
    ['附加扩展', 'plug', '.field:has(.choices), .extension-note'],
  ], fields)
}

export async function saveLaunches(provider, launches) {
  const saved = await request('providers/' + provider.id + '/launches', 'PUT', launches)
  changed()
  const active = byID(saved.items, saved.activeId)
  toast(provider.name + ' 已应用' + (active ? '「' + active.name + '」' : '客户端默认方案'))
}

export function launchEditor(provider) {
  const launches = structuredClone(provider.launches)
  const [configLabel, configHelp] = {
    codex: ['原生配置名称', '填写 Codex 的 --profile 配置名，例如 work。'],
    claude: ['设置文件路径', '填写 Claude Code 设置文件的绝对路径，例如 /config/claude/settings.json。'],
    gemini: ['用户目录', '填写包含 .gemini 的目录绝对路径。可同时使用供应商和 MCP 服务。'],
    opencode: ['配置文件路径', '填写 OpenCode 配置文件的绝对路径，例如 /config/opencode.json。'],
  }[provider.id]
  const form = modalForm(
    provider.name + ' 启动方案',
    '<p class="hint">保存后将更新该客户端的默认方案。固定其他方案的代理和正在执行的调用不受影响。</p>' +
      '<div class="launch-toolbar row">' +
      select('activeId', '启用方案', '') +
      button('launch-new', '新增方案', 'plus', 'btn compact') +
      '</div><div class="launch-fields stack"></div>',
    '保存并应用',
    () => saveLaunches(provider, launches), 'editor launch-editor'
  )
  const picker = form.elements.activeId
  const holder = form.querySelector('.launch-fields')
  const suggest = modelSuggestions()
  function show(id) {
    launches.activeId = id
    picker.innerHTML = launchOptions(launches)
    const item = byID(launches.items, id)
    if (!item) {
      holder.innerHTML =
        '<p class="hint">自动查找 ' + esc(provider.id) + ' 程序。已保存的其他启动方案和所选供应商会保留。</p>'
      return
    }
    holder.innerHTML =
      input('name', '方案名称', item.name, 'required') +
      input(
        'executable',
        '程序路径',
        item.executable,
        'placeholder="留空自动查找 ' + provider.id + '"',
        '使用看板运行环境中的绝对路径。Docker 部署时请填写容器内路径。'
      ) +
      input('config', configLabel, item.config, 'placeholder="留空跟随客户端"', configHelp) +
      '<small>调用和代理未指定的模型设置使用本方案。留空跟随所用供应商或客户端。</small>' +
      `<div class="model-editor stack">${modelFields(provider.id, item, '默认模型')}</div>` +
      '<div class="row spread">' +
      button('launch-copy', '复制方案', 'copy', 'text-btn') +
      button('launch-remove', '删除方案', 'trash', 'btn compact red') +
      '</div>'
    suggest(holder.querySelector('.model-editor'), agentSelection({ provider: provider.id, launchId: 'native' }))
    holder.querySelector('[data-do=launch-copy]').onclick = () => add(item)
    holder.querySelector('[data-do=launch-remove]').onclick = () => {
      launches.items = launches.items.filter((v) => v.id !== id)
      show('')
    }
  }
  function add(source) {
    const base = source ? source.name + ' 副本' : '方案'
    let n = 1
    while (launches.items.some((item) => item.name === base + ' ' + n)) n++
    const item = { ...structuredClone(source), name: base + ' ' + n, id: uid() }
    launches.items.push(item)
    show(item.id)
    form.elements.name.select()
  }
  holder.oninput = ({ target }) => {
    const item = byID(launches.items, launches.activeId)
    if (target.closest('.model-editor')) {
      const { model, modelOptions } = readModelFields(holder)
      item.model = model
      item.modelOptions = modelOptions
      return
    }
    item[target.name] = target.value
    if (target.name === 'name') picker.selectedOptions[0].textContent = target.value || '未命名方案'
  }
  picker.onchange = () => show(picker.value)
  form.querySelector('[data-do=launch-new]').onclick = () => add()
  if (launches.items.length) show(launches.activeId)
  else add()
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

export function importForm(mode = 'scan') {
  const modes = [
    ['scan', '扫描本机'],
    ['files', '选择文件'],
    ['text', '粘贴配置'],
  ]
  showModal(
    '导入扩展',
    `<form id="import-form">
    <div class="modal-body form-body">
      <div class="tabs">${modes.map(([id, label]) => `<button type="button" data-do="source" data-source="${id}" aria-pressed="${mode === id}">${label}</button>`).join('')}</div>
      ${
        mode === 'scan'
          ? `<div class="guide"><p>查找看板所在机器上 Codex、Claude Code、Gemini CLI、OpenCode 和 Cursor 的 MCP 配置与技能。</p>
        <pre>${esc(state.data.importDir)}</pre><p>扫描只读取配置，预览后可选择要导入的项目。</p></div>`
          : mode === 'files'
            ? `<label>配置或技能文件<input id="files" type="file" required multiple accept=".json,.jsonc,.toml,.md"></label>
        <p class="hint">可同时选择多个 JSON、JSONC、TOML 或 SKILL.md 文件。含脚本的技能建议使用本机扫描。</p>`
            : `<label>配置内容<textarea id="paste" required rows="8" spellcheck="false" placeholder='{"mcpServers":{"docs":{"type":"http","url":"https://example.com/mcp"}}}'></textarea></label>
        <p class="hint">可粘贴 MCP 配置或以 --- 开头的 SKILL.md 全文。</p>`
      }
      <div id="preview"></div><p class="form-error" role="alert"></p>
    </div>
    <footer>${button('close', '取消')}<button class="btn primary" id="import-next">${mode === 'scan' ? '扫描并预览' : '预览配置'}</button></footer>
  </form>`
  )
  const form = $('#import-form')
  const preview = $('#preview')
  const next = $('#import-next')
  const error = form.querySelector('.form-error')
  let request
  let items
  const selected = () => $$('#preview input:checked').map((el) => items[el.value])
  form.oninput = (e) => {
    if (e.target.closest('#preview')) {
      const index = e.target.value
      if (e.target.checked) {
        for (const input of $$('#preview input:checked')) {
          if (input !== e.target && items[index].target === items[input.value].target) input.checked = false
        }
      }
      next.textContent = '导入所选 (' + selected().length + ')'
      next.disabled = !selected().length
    } else {
      items = null
      preview.innerHTML = error.textContent = ''
      next.textContent = '预览配置'
      next.disabled = false
    }
  }
  form.onsubmit = async (e) => {
    e.preventDefault()
    error.textContent = ''
    next.disabled = true
    try {
      if (items?.length) {
        request.selected = selected().map((item) => item.source + '\n' + item.id)
        const response = await api('import', 'POST', request)
        $('#modal').close()
        const kinds = new Set(selected().map((item) => item.kind))
        if (state.page === 'extensions' && kinds.size === 1)
          navigateOrRefresh(kinds.has('skill') ? 'extensions/skills' : 'extensions')
        else changed()
        toast(`已导入 ${response.imported} 个扩展`)
        return
      }
      request = { scan: mode === 'scan', files: [] }
      if (mode === 'files') {
        for (const file of $('#files').files)
          request.files.push({ name: file.name, content: await file.text() })
      } else if (mode === 'text') {
        request.files.push({ name: '粘贴配置', content: $('#paste').value })
      }
      const res = await api('import', 'POST', request)
      items = res.items || []
      const issues = (res.problems || []).map((p) => `<p class="warning">${esc(p)}</p>`).join('')
      if (!items.length) {
        preview.innerHTML = issues || '<p class="notice">没有发现可导入的扩展，请换一个来源试试。</p>'
        return
      }
      const used = new Set()
      preview.innerHTML = `<h3>选择要导入的扩展</h3><div class="preview-list">${items
        .map((item, i) => {
          const replace =
            state.data.extensions.find((ext) => ext.name === item.name && ext.kind === item.kind) ||
            byID(state.data.extensions, item.id)
          item.target = replace?.id || item.id
          const duplicate = used.has(item.target)
          used.add(item.target)
          return `<label class="preview-item"><input type="checkbox" value="${i}" ${!duplicate && !replace ? 'checked' : ''}>
          ${icon(item.kind === 'skill' ? 'skill' : 'plug', 18)}
          <span><strong>${esc(item.name)}</strong> <small>${replace ? '覆盖已有配置' : item.kind === 'mcp' ? 'MCP' : '技能'}</small>
          <span class="source">${esc(item.source)}</span></span></label>`
        })
        .join(
          ''
        )}</div>${issues}<p class="hint">同名扩展只能选择一个来源。MCP 可能启动本机命令，请只导入可信配置。</p>`
      next.textContent = '导入所选 (' + selected().length + ')'
      preview.scrollIntoView({ block: 'nearest' })
    } catch (err) {
      error.textContent = err.message
    } finally {
      next.disabled = !!items?.length && !selected().length
    }
  }
}
