import { icon } from './icons.js'
import {
  state,
  $,
  $$,
  esc,
  option,
  showModal,
  button,
  priorities,
  defaultAgent,
  agentMark,
  api,
  toast,
} from './ui.js'

export function editor(task) {
  const editing = !!task
  const { agents, projects, extensions } = state.data
  const active = defaultAgent()
  const value = task || {
    agent: active,
    priority: 'normal',
    project: state.project === '-' ? '' : state.project,
  }
  const team = !!value.workers?.length
  const list = agents
    .map((a) =>
      option(
        a.id,
        a.name + (a.available ? '' : '（未配置）'),
        value.agent,
        !a.available && a.id !== value.agent
      )
    )
    .join('')
  const options = (projects || []).map((p) => option(p, p, value.project)).join('')
  const workers = agents
    .filter((a) => a.available)
    .map(
      (a) => `<label class="choice">
    <input type="checkbox" name="worker" value="${a.id}" ${value.workers?.includes(a.id) || (!team && a.id === value.agent) ? 'checked' : ''}>${agentMark(a.id)}${a.name}</label>`
    )
  const extra = extensions.map(
    (ext) => `<label class="choice">
      <input type="checkbox" name="ext" value="${esc(ext.id)}" ${value.extensions?.includes(ext.id) ? 'checked' : ''}>
      ${icon(ext.kind === 'mcp' ? 'plug' : 'skill', 16)}${esc(ext.name)}</label>`
  )
  showModal(
    editing ? `编辑任务 <small>VK-${task.id}</small>` : '新建任务',
    `
    <form id="editor">
      <div class="modal-body form-body">
        <label>任务标题<input name="title" autocomplete="off" required placeholder="用一句话描述要做的事" value="${esc(value.title)}" autofocus></label>
        <label>需求说明<textarea name="description" rows="4" placeholder="补充背景、目标和验收要求（选填）">${esc(value.description)}</textarea></label>
        <div class="two-col">
          <label>项目<select name="project" ${value.workspace ? 'disabled' : ''}>${option('', '独立任务', value.project)}${options}</select></label>
          <label>优先级<select name="priority">${Object.entries(priorities)
            .map(([k, v]) => option(k, v, value.priority))
            .join('')}</select></label>
        </div>
        <div class="two-col">
          <label><span id="agent-label">${team ? '主代理' : '执行代理'}</span>
            <select name="agent">${!active || !value.agent ? option('', '暂不分配', value.agent) : ''}${list}</select></label>
          <label>模型<input name="model" value="${esc(value.model)}" placeholder="使用代理默认模型"></label>
        </div>
        ${!active ? `<p class="notice">尚未配置代理。可以先保存草稿，配置代理后再执行。</p>` : ''}
        ${
          workers.length
            ? `<div class="collab">
          <label class="check-line"><input type="checkbox" name="team" ${team ? 'checked' : ''}>多代理协作</label>
          <div id="workers" ${team ? '' : 'hidden'}><p class="hint">选择子代理。主代理会拆分任务、分配工作并整合结果，同一代理可同时执行多个子任务。</p>
          <div class="choices">${workers.join('')}</div></div></div>`
            : ''
        }
        ${
          extra.length
            ? `<details class="addon" ${value.extensions?.length ? 'open' : ''}>
          <summary>${icon('blocks', 16)} MCP 和 Skills <span class="chosen">${value.extensions?.length || 0}</span>${icon('down', 16)}</summary>
          <div class="choices">${extra.join('')}</div><p class="hint">所选扩展将供本任务的全部代理使用。</p>
          </details>`
            : ''
        }
        <label class="check-line"><input type="checkbox" name="autoComplete" ${value.autoComplete ? 'checked' : ''}>执行成功后直接完成，跳过验收</label>
        <p class="form-error" role="alert"></p>
      </div>
      <footer>
        ${!editing && active ? '<button class="btn ghost" value="draft">存为草稿</button>' : ''}
        <div class="space"></div>${button('close', '取消')}
        <button class="btn primary" value="${editing ? 'edit' : active ? 'start' : 'draft'}">
          ${icon(editing || !active ? 'check' : 'play', 15)}${editing ? '保存修改' : active ? '创建并执行' : '保存草稿'}</button>
      </footer>
    </form>`,
    'editor'
  )
  const form = $('#editor')
  form.elements.title.focus()
  form.addEventListener('change', (e) => {
    if (e.target.name === 'agent' && !form.elements.team?.checked) {
      for (const worker of $$('input[name=worker]')) worker.checked = worker.value === e.target.value
    }
    if (e.target.name === 'team') {
      $('#workers').hidden = !e.target.checked
      $('#agent-label').textContent = e.target.checked ? '主代理' : '执行代理'
    }
    if (e.target.name === 'ext') $('.chosen').textContent = $$('input[name=ext]:checked').length
  })
  form.addEventListener('keydown', (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
      e.preventDefault()
      form.requestSubmit(form.querySelector('.primary'))
    }
  })
  form.onsubmit = async (e) => {
    e.preventDefault()
    const data = new FormData(form)
    const draft = e.submitter?.value === 'draft' || (!editing && !active)
    const input = {
      title: data.get('title'),
      description: data.get('description'),
      priority: data.get('priority'),
      project: data.get('project') ?? value.project,
      agent: data.get('agent'),
      model: data.get('model'),
      extensions: data.getAll('ext'),
      workers: data.has('team') ? data.getAll('worker') : [],
      autoComplete: data.has('autoComplete'),
      draft,
    }
    const error = form.querySelector('.form-error')
    if (data.has('team') && !input.workers.length) {
      error.textContent = '请至少选择一个子代理。'
      error.scrollIntoView({ block: 'nearest' })
      return
    }
    form.querySelectorAll('button').forEach((b) => (b.disabled = true))
    try {
      await api(editing ? 'tasks/' + task.id : 'tasks', editing ? 'PUT' : 'POST', input)
      $('#modal').close()
      if (!editing) {
        state.search = state.agent = state.priority = state.status = ''
        if (state.project && (input.project || '-') !== state.project) state.project = ''
        location.hash = 'board'
      }
      window.dispatchEvent(new Event('vk-change'))
      toast(editing ? '任务已更新' : draft ? '草稿已保存' : '已加入执行队列')
    } catch (err) {
      error.textContent = err.message
      error.scrollIntoView({ block: 'nearest' })
      form.querySelectorAll('button').forEach((b) => (b.disabled = false))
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
