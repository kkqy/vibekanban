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
  api,
  toast,
  request,
  post,
  patch,
  projectPath,
  stages,
  byID,
  input,
  area,
  select,
  changed,
  actionLink,
} from './ui.js'
import { agentFields, parameterForm, summary } from './fields.js'

export function projectEditor(project) {
  const editing = !!project
  const picker = select(
    'defaultProfileId',
    '默认代理',
    option('', editing ? '暂不设置' : '自动选择可用代理', project?.defaultProfileId) +
      state.profiles.map((p) => option(p.id, p.name, project?.defaultProfileId)).join('')
  )
  const form = modalForm(
    editing ? '项目设置' : '新建项目',
    input('name', '项目名称', project?.name, 'required autofocus placeholder="如，订单服务"') +
      (editing
        ? ''
        : select(
            'mode',
            '工作目录',
            option('existing', '使用已有目录', 'existing') + option('managed', '在数据目录中新建独立文件夹')
          )) +
      input(
        'path',
        editing ? '项目目录' : '目录路径',
        project?.path,
        'required placeholder="如，/home/user/orders" spellcheck="false"',
        '填写后端可访问的目录。相对路径从 ' + state.data.projectsDir + ' 开始。'
      ) +
      area(
        'description',
        '项目说明',
        project?.description,
        'rows="3" placeholder="简要说明项目的用途和范围"'
      ) +
      picker +
      '<p class="hint">代理将直接在项目目录工作。新项目会启用默认开发蓝图，可在蓝图页停用。</p>',
    editing ? '保存设置' : '创建项目',
    async (data) => {
      const body = { name: data.get('name'), description: data.get('description') }
      if (data.get('mode') === 'managed') body.managed = true
      else body.path = data.get('path')
      if (editing || data.get('defaultProfileId'))
        body.defaultProfileId = data.get('defaultProfileId') || null
      const saved = editing ? await patch('projects/' + project.id, body) : await post('projects', body)
      localStorage.setItem('vk-project', saved.id)
      if (!editing) {
        state.search = ''
        state.archived = false
        location.hash = 'board'
      }
      toast(editing ? '项目设置已保存' : '项目已创建')
    }
  )
  if (!editing) {
    const mode = form.elements.mode,
      path = form.elements.path
    mode.onchange = () => {
      path.disabled = path.closest('.field').hidden = mode.value === 'managed'
    }
  }
}

export function taskEditor(task, status = 'todo') {
  const selected = task?.status || status
  const auto = state.blueprints.some((b) => b.enabled)
  const form = modalForm(
    task ? '编辑任务' : '新建任务',
    input('title', '任务标题', task?.title, 'required autofocus placeholder="如，订单列表支持导出 CSV"') +
      area('content', '任务内容', task?.content, 'rows="6" placeholder="写下需求、限制和验收方式"') +
      select('status', '任务状态', stages.map((col) => option(col.id, col.title, selected)).join('')) +
      (!task
        ? `<small>${auto ? '创建后将按已启用的蓝图处理。' : '已停用所有蓝图，任务将保留在所选列。'}</small>`
        : ''),
    task ? '保存修改' : '创建任务',
    async (data) => {
      const body = Object.fromEntries(data)
      if (task) await patch('tasks/' + task.id, body)
      else {
        await post(projectPath('tasks'), body)
        state.search = ''
        state.archived = false
      }
      toast(task ? '任务已更新' : '任务已创建')
    },
    'editor'
  )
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
      '<div class="profile-control"></div><p class="hint">未选择的扩展不会由看板附加。命令行代理还可能加载自己的配置。</p>',
    '保存配置',
    async (data) => {
      const body = { name: data.get('name'), value: fields.read() }
      if (profile?.id) await request('profiles/' + profile.id, 'PUT', body)
      else await post('profiles', body)
      toast('代理配置已保存')
    }
  )
  const fields = agentFields(profile?.value)
  form.querySelector('.profile-control').append(fields)
}

export async function triggerOperation(op, taskId) {
  const run = async (args) => {
    const d = await post('operations/' + op.id + '/trigger', {
      args,
      ...(taskId ? { taskId: Number(taskId) } : {}),
    })
    if (!d.runIds.length) {
      toast('未关联有效蓝图')
      return
    }
    if ($('#modal').open) $('#modal').close()
    if ($('#task').open) $('#task').close()
    location.hash = 'event/' + d.eventId
    changed()
  }
  if (!op.listenerCount) {
    showModal(
      esc(op.name),
      `<div class="modal-body"><p>未关联有效蓝图。添加同名事件入口并启用蓝图后即可执行。</p></div><footer>${actionLink('blueprints', '去编辑', 'network', 'btn primary')}</footer>`
    )
    return
  }
  if (!op.params.length) return run({})
  const form = modalForm(op.name, '<div class="arguments"></div>', '执行', () => run(fields.read()))
  const fields = parameterForm(op.params)
  form.querySelector('.arguments').append(fields)
}

export async function answerRequest(id) {
  const q = await request('requests/' + id)
  if (q.state !== 'pending') {
    toast('该请求已经结束')
    return
  }
  const r = await request('runs/' + q.runId)
  const rev = await request('blueprints/' + r.run.blueprintId + '?version=' + r.run.version)
  const isInput = q.kind === 'input'
  const tasks =
    isInput && state.project?.id !== q.projectId
      ? (await request('projects/' + q.projectId + '/board?includeArchived=true')).cards.map((c) => c.task)
      : undefined
  const fields = isInput ? parameterForm(q.fields, { catalog: rev.catalog, tasks }) : null
  const choices = isInput
    ? ''
    : `<fieldset class="options"><legend>${q.multiple ? `请选择 ${q.min} 至 ${q.max} 项` : '请选择一项'}</legend>
 ${q.items.map((v, i) => `<div class="pick"><div class="row"><input id="pick-${i}" type="${q.multiple ? 'checkbox' : 'radio'}" name="indices" value="${i}" ${q.multiple ? '' : 'required'}><label for="pick-${i}">${esc(summary(q.itemType, v, rev.catalog))}</label></div>${v?.content ? `<p>${esc(v.content)}</p>` : ''}${v && typeof v === 'object' ? `<details><summary>查看完整内容</summary><pre class="path">${esc(JSON.stringify(v, null, 2))}</pre></details>` : ''}</div>`).join('')}</fieldset>`
  const form = modalForm(
    isInput ? '回答请求' : '选择条目',
    `<small>${esc(byID(state.projects, q.projectId)?.name)} · ${esc(rev.blueprint.name)} · v${r.run.version}${q.taskIds.length ? ' · 任务 #' + q.taskIds.join('、#') : ''}</small><p>${esc(q.prompt)}</p><div class="arguments">${choices}</div>`,
    '提交',
    async (data) => {
      const body = isInput ? { values: fields.read() } : { indices: data.getAll('indices').map(Number) }
      await post('requests/' + id + '/answer', { action: 'submit', ...body })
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
      legend.textContent = tip + ' · 已选 ' + count + ' 项'
      form.querySelector('[type=submit]').disabled = count < q.min || count > q.max
    }
    form.onchange()
  }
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
      changed()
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
          if (input !== e.target && items[index].id === items[input.value].id) input.checked = false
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
        window.dispatchEvent(new Event('vk-change'))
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
          const duplicate = used.has(item.id)
          used.add(item.id)
          const replace = state.data.extensions.some((ext) => ext.id === item.id)
          return `<label class="preview-item"><input type="checkbox" value="${i}" ${!duplicate && !replace ? 'checked' : ''}>
          ${icon(item.kind === 'skill' ? 'skill' : 'plug', 18)}
          <span><strong>${esc(item.name)}</strong> <small>${replace ? '覆盖已有配置' : item.kind === 'mcp' ? 'MCP' : 'Skill'}</small>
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
