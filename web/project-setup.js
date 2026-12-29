import { icon } from './icons.js'
import { api, byID, button, check, esc, input, patch, post, request, state } from './ui.js'

const modes = [
  ['blank', '新建空白项目', 'folder', '创建项目', '创建空目录，可同时初始化 Git。'],
  ['existing', '打开已有目录', 'file', '打开项目', '关联服务端已有目录，保留原文件。'],
  ['clone', '克隆 Git 仓库', 'git', '克隆并创建', '从仓库获取代码，可指定分支。'],
]

function browseDirectory(start, chooseParent, select) {
  const dialog = document.createElement('dialog')
  dialog.className = 'directory-picker'
  dialog.setAttribute('aria-label', '浏览服务端目录')
  dialog.innerHTML = `<form>
    <div class="modal-head"><h2>${chooseParent ? '选择上级目录' : '选择项目目录'}</h2>
      ${button('home', '默认位置', 'folder', 'text-btn')}</div>
    <div class="modal-body stack">
      <div class="row">
        ${button('parent', '', 'up', 'btn', 'title="上级目录" aria-label="上级目录"')}
        <input name="address" aria-label="服务端路径" spellcheck="false" autocomplete="off" required>
        <button class="btn">前往</button>
      </div>
      <div class="directory-list" aria-label="子目录"></div>
      <small>浏览的是看板所在机器或容器中的目录。</small>
    </div>
    <footer>${button('dismiss', '取消')}${button('choose', '选择此目录', 'check', 'btn primary')}</footer>
  </form>`
  document.body.append(dialog)
  const form = dialog.querySelector('form')
  const address = form.elements.address
  const list = dialog.querySelector('.directory-list')
  const up = dialog.querySelector('[data-do=parent]')
  const choose = dialog.querySelector('[data-do=choose]')
  async function load(path) {
    choose.disabled = up.disabled = true
    list.textContent = '正在读取目录…'
    address.value = path
    try {
      const result = await request('project-directories?path=' + encodeURIComponent(path))
      address.value = result.path
      address.scrollLeft = address.scrollWidth
      up.disabled = result.parent === result.path
      up.onclick = () => load(result.parent)
      choose.disabled = false
      choose.onclick = () => {
        dialog.close()
        select(result.path)
      }
      list.innerHTML = result.directories.map((dir, i) =>
        `<button type="button" data-index="${i}">${icon('folder')}<span>${esc(dir.slice(result.path.length).replace(/^[/\\]/, ''))}</span>${icon('right', 15)}</button>`
      ).join('') || '<p>此处没有子目录</p>'
      list.scrollTop = 0
      list.onclick = (event) => {
        const item = event.target.closest('button')
        if (item) load(result.directories[item.dataset.index])
      }
    } catch (err) {
      list.textContent = err.message
    }
  }
  form.onsubmit = (event) => {
    event.preventDefault()
    load(address.value.trim())
  }
  address.oninput = () => { choose.disabled = true }
  dialog.querySelector('[data-do=home]').onclick = () => load('')
  dialog.querySelector('[data-do=dismiss]').onclick = () => dialog.close()
  dialog.onclose = () => dialog.remove()
  dialog.showModal()
  load(start)
}

export function projectSetup(form, project) {
  const host = form.querySelector('.project-setup')
  const submit = form.querySelector('[type=submit]')
  const tabs = form.querySelector('.project-modes')
  if (tabs) tabs.innerHTML = modes.map(([mode, label, glyph, , hint], i) =>
    `<button type="button" class="project-mode" data-mode="${mode}">
      <span>${state.style === 'c' ? '0' + (i + 1) : icon(glyph, 21)}</span>
      <b>${label}</b><small>${hint}</small>
    </button>`
  ).join('')
  host.innerHTML = (project ? '' : `<div class="clone-fields" hidden>
      ${input('repository', 'Git 仓库地址', '', 'required placeholder="https://github.com/team/orders.git" autocomplete="off" spellcheck="false"')}
      ${input('branch', '分支', '', 'placeholder="默认分支" spellcheck="false"')}
    </div>`) +
    input('name', '项目名称', project?.name, 'required placeholder="如，订单服务" autocomplete="off"') +
    `<div class="field project-location">
      <div class="row spread">
        <label for="project-path">项目目录</label>
        ${button('reset-path', '恢复自动', '', 'text-btn', 'hidden')}
      </div>
      <div class="row">
        <input id="project-path" name="path" value="${esc(project?.path)}" required spellcheck="false" autocomplete="off" aria-describedby="path-note">
        ${button('browse', '浏览', 'folder', 'btn')}
      </div>
      <small id="path-note"></small>
      <div class="project-suggestion" role="status"></div>
    </div>` + (project ? '' : check('initGit', '初始化 Git 仓库'))

  const { name, path, repository, branch, initGit } = form.elements
  const note = host.querySelector('#path-note')
  const browse = host.querySelector('[data-do=browse]')
  const reset = host.querySelector('[data-do=reset-path]')
  const feedback = host.querySelector('.project-suggestion')
  const pathLabel = host.querySelector('[for=project-path]')
  const error = form.querySelector('.form-error')
  const options = form.querySelector('.project-options')
  const drafts = {}
  let mode, parent, manualName, manualPath, timer, pending
  name.focus()
  if (project) {
    note.textContent = '使用服务端路径。相对路径从 ' + state.data.projectsDir + ' 开始。'
    browse.onclick = () => browseDirectory(path.value, false, dir => { path.value = dir })
    return (body) => patch('projects/' + project.id, { ...body, name: name.value, path: path.value })
  }

  function showPlan(plan) {
    if (!manualName) name.value = plan.name
    if (!manualPath) path.value = plan.path
    path.title = path.value
    if (document.activeElement !== path) path.scrollLeft = path.scrollWidth
    if (!manualPath) note.textContent = '可直接修改目标目录，或点击「浏览」选择上级目录。'
    feedback.classList.toggle('conflict', !!plan.conflict)
    feedback.textContent = ''
    if (plan.existingId) {
      const current = byID(state.projects, plan.existingId)
      options.hidden = options.disabled = name.disabled = true
      if (!manualName) name.value = current?.name || plan.name
      feedback.textContent = '此目录已关联「' + (current?.name || plan.name) + '」，可直接打开。'
      submit.textContent = '切换到项目'
    } else if (plan.conflict) {
      const rename = manualName && name.value.trim() !== plan.name
      feedback.innerHTML = `<span>${esc(plan.conflict)}。</span>
        ${rename ? '<span><b>建议项目名</b>' + esc(plan.name) + '</span>' : ''}
        ${manualPath && mode !== 'existing' ? '<span><b>建议目录</b>' + esc(plan.path) + '</span>' : ''}
        ${button('apply-path', '使用建议', 'check', 'text-btn')}`
      feedback.querySelector('button').onclick = () => {
        if (manualName) name.value = plan.name
        if (manualPath) path.value = plan.path
        schedule()
      }
    } else if (plan.adjusted) {
      feedback.textContent = '原名称或目录已被占用，已自动添加编号。'
    }
  }

  function inspect() {
    clearTimeout(timer)
    if (pending) return pending
    const draft = {
      mode, parent,
      name: manualName ? name.value : '',
      path: manualPath ? path.value : '',
      repository: mode === 'clone' ? repository.value : '',
    }
    const result = post('projects/preview', draft).then(
      (plan) => {
        if (pending !== result) return
        showPlan(plan)
        return plan
      },
      (err) => {
        if (pending !== result) return
        pending = null
        feedback.classList.add('conflict')
        feedback.textContent = err.message
      }
    )
    pending = result
    return result
  }

  function schedule() {
    clearTimeout(timer)
    pending = null
    options.hidden = options.disabled = name.disabled = false
    error.textContent = feedback.textContent = ''
    submit.textContent = modes.find(([id]) => mode === id)[3]
    if (!manualName) name.value = ''
    if (!manualPath) path.value = ''
    path.title = path.value
    reset.hidden = mode === 'existing' || (!parent && !manualPath)
    note.textContent = manualPath
      ? '使用服务端路径。相对路径从 ' + state.data.projectsDir + ' 开始。'
      : '默认位置为 ' + (parent || state.data.projectsDir)
    const source = mode === 'clone' ? repository : mode === 'existing' ? path : name
    timer = source.value.trim() ? setTimeout(inspect, 220) : null
  }

  function switchMode(next) {
    if (mode === next) return
    if (mode) drafts[mode] = { parent, name: manualName ? name.value : '', path: manualPath ? path.value : '' }
    mode = next
    parent = drafts[mode]?.parent || ''
    name.value = drafts[mode]?.name || ''
    path.value = drafts[mode]?.path || ''
    name.required = mode === 'blank'
    path.required = mode === 'existing'
    manualName = name.required || !!name.value
    manualPath = path.required || !!path.value
    name.placeholder = mode === 'blank' ? '如，订单服务' : mode === 'existing' ? '自动使用目录名' : '自动使用仓库名'
    path.placeholder = mode === 'existing' ? '选择或填写已有目录' : '根据项目名称自动生成'
    pathLabel.textContent = mode === 'existing' ? '项目目录' : '目标目录'
    browse.title = mode === 'existing' ? '选择项目目录' : '选择上级目录'
    repository.disabled = branch.disabled = host.querySelector('.clone-fields').hidden = mode !== 'clone'
    initGit.disabled = initGit.closest('.check-line').hidden = mode !== 'blank'
    for (const tab of tabs.children)
      tab.setAttribute('aria-pressed', tab.dataset.mode === mode)
    schedule()
    ;(mode === 'clone' ? repository : mode === 'existing' ? path : name).focus()
  }
  for (const tab of tabs.children) tab.onclick = () => switchMode(tab.dataset.mode)
  name.oninput = () => {
    manualName = mode === 'blank' || !!name.value.trim()
    schedule()
  }
  path.oninput = () => {
    manualPath = mode === 'existing' || !!path.value.trim()
    schedule()
  }
  repository.oninput = schedule
  reset.onclick = () => {
    parent = ''
    manualPath = false
    schedule()
  }
  browse.onclick = () => browseDirectory(mode === 'existing' ? path.value : parent, mode !== 'existing', (dir) => {
    if (mode === 'existing') path.value = dir
    else {
      parent = dir
      manualPath = false
    }
    schedule()
  })
  switchMode('blank')

  return async (body) => {
    const dialog = form.closest('dialog')
    const plan = await inspect()
    if (!dialog.open || !form.isConnected) return null
    if (plan?.existingId) return byID(state.projects, plan.existingId) || { id: plan.existingId, name: plan.name }
    if (!plan || plan.conflict) {
      feedback.scrollIntoView({ block: 'nearest' })
      return null
    }
    Object.assign(body, { mode, name: plan.name, path: plan.path })
    if (mode === 'blank') body.initGit = initGit.checked
    if (mode === 'clone') {
      body.repository = repository.value.trim()
      body.branch = branch.value.trim()
      submit.textContent = '正在克隆…'
    }
    const abort = new AbortController()
    const stop = () => abort.abort()
    dialog.addEventListener('close', stop)
    form.querySelector('.modal-body').inert = true
    try {
      return await api('v1/projects', 'POST', body, abort.signal)
    } catch (err) {
      if (err.status !== 409) throw err
      pending = null
      const next = await inspect()
      if (next && !next.conflict)
        feedback.textContent = '刚才的名称或目录已被占用，请确认新的名称和目录后再提交。'
      feedback.scrollIntoView({ block: 'nearest' })
      return null
    } finally {
      dialog.removeEventListener('close', stop)
      form.querySelector('.modal-body').inert = false
      if (mode === 'clone') submit.textContent = '克隆并创建'
    }
  }
}
