import { icon } from '../icons.js'
import {
  state as S, $, esc, date, toast, request, patch, projectPath, documentRoute, changed,
  confirmAction, showModal, modalForm, input, area, option, select,
} from '../ui.js'
import { comparison, markdown } from '../output.js'
import { documentOperationMenu } from '../board.js'
import { setupDivider } from '../file-preview.js'

export const star = '<svg class="docs-star" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"><path d="m12 2 3.1 6.35 7 1.05-5.1 4.94 1.2 7L12 18l-6.2 3.34 1.2-7L1.9 9.4l7-1.05Z"/></svg>'

function taskLinks(doc,path,update) {
  showModal('关联任务',`<div class="modal-body docs-links">
    <input type="search" autofocus aria-label="搜索任务" placeholder="搜索任务标题或编号">
    <div></div></div>`)
  const search = $('.docs-links input')
  const list = $('.docs-links div')
  function render() {
    const ids = new Set(doc.taskIds)
    const query = search.value.trim().toLowerCase()
    const tasks = S.cards.map(c => c.task).filter(t => ('#' + t.id + ' ' + t.title).toLowerCase().includes(query))
    list.innerHTML = tasks.sort((a,b) => ids.has(b.id) - ids.has(a.id)).map(t => {
      const linked = ids.has(t.id)
      return `<div class="row">
        <a href="#task/${t.id}"><small>#${t.id}</small>${esc(t.title)}${t.archivedAt ? '（已归档）' : ''}</a>
        <button class="btn compact" data-task="${t.id}" aria-pressed="${linked}">${linked ? '解除关联' : '关联'}</button></div>`
    }).join('') || `<p>${query ? '未找到匹配的任务' : '项目中还没有任务'}</p>`
  }
  search.oninput = render
  list.onclick = async e => {
    const button = e.target.closest('[data-task]')
    if (!button) return
    const taskId = Number(button.dataset.task)
    try {
      const action = doc.taskIds.includes(taskId) ? 'unlink' : 'link'
      doc = await patch(path,{action,taskId})
      update(doc)
      render()
      list.querySelector(`[data-task="${taskId}"]`).focus()
      changed(doc.projectId)
    } catch (err) { toast(err.message,true) }
  }
  render()
}

function difference(before,after) {
  return (before.title === after.title ? '' : comparison({title:'标题',before:before.title,after:after.title})) +
    comparison({title:'正文',before:before.content,after:after.content})
}

async function history(doc,path,dirty) {
  const versions = await request(path + '/versions')
  const latest = versions[0].version
  const initial = versions[1]?.version || latest
  const versionOptions = versions.map(v => option(String(v.version),'v' + v.version,String(latest))).join('')
  showModal('版本记录', `<div class="docs-history">
    <div class="docs-versions">${versions.map(v =>
      `<div><button data-version="${v.version}"><strong>v${v.version}${v.version === latest ? ' · 当前' : ''}</strong>
        <span>${esc(v.title)}</span>
        <small>${v.source === 'blueprint' ? '蓝图' : '用户'} · ${date(v.createdAt)}</small></button>
        ${v.runAvailable ? `<a href="#run/${esc(v.runId)}">执行记录 ${esc(v.runId)}</a>` : ''}</div>`).join('')}</div>
    <section><div class="row wrap"><b></b>${icon('arrow',16)}
      <select aria-label="对比版本">${versionOptions}</select></div><div class="docs-changes"></div></section>
    </div><footer>${dirty ? '<small>请先保存当前修改，再恢复历史版本。</small>' : ''}
    <button class="btn primary" data-restore ${dirty ? 'disabled' : ''}>恢复为新版本</button></footer>`,'docs-wide')
  const box = $('.docs-history')
  const target = box.querySelector('select')
  const body = box.querySelector('.docs-changes')
  const restore = $('#modal [data-restore]')
  let selected = initial
  async function compare() {
    for (const btn of box.querySelectorAll('[data-version]'))
      btn.setAttribute('aria-pressed',String(Number(btn.dataset.version) === selected))
    box.querySelector('section b').textContent = 'v' + selected
    restore.disabled = dirty || selected === latest
    restore.textContent = `将 v${selected} 恢复为新版本`
    const from = selected, to = Number(target.value)
    const read = v => request(path + '/versions/' + v)
    try {
      const [before,after] = await Promise.all([read(from), from === to ? null : read(to)])
      if (from !== selected || to !== Number(target.value)) return
      body.innerHTML = after ? difference(before,after) +
        `<details><summary>查看 v${from} 正文</summary>${markdown(before.content)}</details>` : markdown(before.content)
      body.scrollTop = 0
    } catch (err) { body.textContent = err.message }
  }
  box.querySelector('.docs-versions').onclick = e => {
    const btn = e.target.closest('[data-version]')
    if (!btn) return
    selected = Number(btn.dataset.version)
    compare()
  }
  target.onchange = compare
  restore.onclick = async () => {
    if (!await confirmAction('恢复为新版本？',`将 v${selected} 的标题和正文保存为新版本，保留全部历史记录。`,'恢复')) return
    try {
      const result = await patch(path,{action:'restoreVersion',version:selected,baseVersion:latest})
      $('#modal').close()
      toast('已恢复为 v' + result.version)
      changed(doc.projectId)
    } catch (err) { toast(err.message,true) }
  }
  compare()
}

// 本地只改标题时沿用最新正文，反之亦然。双方都改过的部分留给用户核对。
export function mergeDraft(base,local,latest) {
  return {
    title: local.title === base.title ? latest.title : local.title,
    content: local.content === base.content ? latest.content : local.content,
  }
}

// 直接赋值保留开头的空行。文本框会把换行统一成 LF，未改正文时沿用原文。
export function bindMergedContent(field, original) {
  field.value = original
  const initial = field.value
  return () => {
    if (field.value === initial) return original
    const lineEnd = original.match(/\r\n?|\n/)?.[0] || '\n'
    return field.value.replaceAll('\n', lineEnd)
  }
}

function merge(path,base,local,latest,done) {
  const draft = mergeDraft(base,local,latest)
  const form = modalForm('有更新的版本',`<div class="docs-merge">
    <div><p>请对照最新版本修改本地草稿，保存后会生成新版本。</p>
      ${input('title','文档标题',draft.title,'required')}${area('content','合并后的正文','','rows="15"')}</div>
    <section></section></div>`,'保存合并结果',async data => {
      const result = {title:data.get('title'),content:readContent()}
      try {
        done(await patch(path,{action:'edit',baseVersion:latest.version,...result}))
      } catch (err) {
        if (err.status === 409) {
          latest = await request(path)
          showDiff(result)
        }
        throw err
      }
    },'docs-wide')
  const readContent = bindMergedContent(form.elements.content, draft.content)
  function showDiff(value) {
    form.querySelector('section').innerHTML = `<h3>最新版本 v${latest.version} → 本地草稿</h3>${difference(latest,value)}
      <details><summary>查看最新正文</summary><pre class="path">${esc(latest.content)}</pre></details>`
  }
  showDiff(draft)
}

export function openDocument(view,doc,workspace,paths,move,draw) {
  const { id,projectId } = doc
  const path = projectPath('documents/' + id)
  if (doc.deletedAt) {
    view.innerHTML = `<div class="file-bar"><strong>${esc(doc.title)}</strong><small>已移至回收站</small>
      <button class="btn compact primary">${icon('undo',15)}恢复</button></div>
      <article class="file-markdown">${markdown(doc.content)}</article>`
    view.querySelector('button').onclick = async () => {
      try {
        await patch(path,{action:'restore'})
        changed(projectId)
      } catch (err) { toast(err.message,true) }
    }
    return { doc,sync:next => next.deletedAt === doc.deletedAt,destroy() {} }
  }

  const session = workspace.sessions.get(id) || {}
  workspace.sessions.set(id,session)
  if (!session.dirty) {
    session.base = doc
    session.title = doc.title
    session.draft = undefined
    session.dirty = false
  }
  const lineEnd = session.base.content.match(/\r\n?|\n/)?.[0] || '\n'
  view.innerHTML = `<div class="docs-top">
    <div class="row wrap docs-meta">
      <a href="#${esc(documentRoute(projectId))}" class="docs-path"></a>
      <button class="text-btn" data-links></button>
      <button class="text-btn" data-versions></button>
      <span class="docs-operations"></span>
    </div>
    <div class="row docs-title">
      <input type="text" aria-label="文档标题" value="${esc(session.title)}" placeholder="文档标题">
      <button class="icon-btn" data-star>${star}</button>
      <button class="icon-btn" data-move title="移动文档" aria-label="移动文档">${icon('folder')}</button>
      <a class="icon-btn" href="/api/v1/${path}/download" download title="导出 Markdown" aria-label="导出 Markdown">${icon('download')}</a>
      <button class="icon-btn" data-delete title="移至回收站" aria-label="移至回收站">${icon('trash')}</button>
    </div>
    <div class="row wrap docs-tools">
      <div class="file-modes" role="group" aria-label="文档视图">
        <button data-mode="edit">编辑</button><button data-mode="split">分栏</button><button data-mode="read">预览</button>
      </div><small role="status"></small>
      <button class="btn primary compact" data-save title="保存 (Ctrl / ⌘ + S)">${icon('save',15)}保存</button>
    </div>
  </div>
  <div class="file-body">
    <div class="file-source"><div class="file-editor"></div></div>
    <div class="file-divider" role="separator" aria-label="调整分栏宽度" aria-orientation="vertical"
      aria-valuemin="20" aria-valuemax="80" tabindex="0"></div>
    <article class="file-markdown" aria-label="文档预览"></article>
  </div>`
  const body = view.querySelector('.file-body')
  const host = body.querySelector('.file-editor')
  const preview = body.querySelector('article')
  const name = view.querySelector('.docs-title input')
  const save = view.querySelector('[data-save]')
  const status = view.querySelector('.docs-tools small')
  const favorite = view.querySelector('[data-star]')
  const versions = view.querySelector('[data-versions]')
  const links = view.querySelector('[data-links]')
  const ops = view.querySelector('.docs-operations')
  let editor, timer, opening, saving = false, menu
  setupDivider(body,workspace)
  function update(next) {
    doc = next
    host.dataset.editorTheme = S.editorTheme
    view.querySelector('.docs-path').textContent = paths.get(doc.folderId)
    favorite.setAttribute('aria-pressed',String(doc.favorite))
    favorite.setAttribute('aria-label',favorite.title = doc.favorite ? '取消收藏' : '收藏文档')
    versions.innerHTML = icon('history',15) + '版本记录 · v' + doc.version
    versions.title = '更新于 ' + date(doc.updatedAt)
    const count = S.cards.filter(c => doc.taskIds.includes(c.task.id)).length
    links.innerHTML = icon('board',15) + '关联任务' + (count ? ' · ' + count : '')
    const actions = documentOperationMenu(doc)
    if (menu !== actions) ops.innerHTML = menu = actions
  }
  function updateStatus() {
    const dirty = !!session.draft || session.title !== session.base.title
    if (session.dirty !== dirty) {
      session.dirty = dirty
      draw()
    }
    const stale = doc.version > session.base.version
    const state = saving ? '正在保存…' : stale ? '已有新版本' : dirty ? '未保存' : '已保存'
    const message = dirty ? state + ' · 文档操作和导出使用已保存版本' : state
    if (status.textContent !== message) status.textContent = message
    status.classList.toggle('unsaved',dirty || stale)
    save.disabled = saving || (!dirty && !stale)
    const label = stale ? '对比版本' : '保存'
    if (save.textContent !== label) save.innerHTML = stale ? label : icon('save',15) + label
  }

  async function edit() {
    const { openEditor } = await import('../file-editor.js')
    editor = await openEditor(host,{file:'document.md',prose:true,text:session.base.content,lineEnd,session,draft:session.draft,save,
      changed(value) {
        session.draft = value.eq(session.saved) ? undefined : value
        updateStatus()
        if (!preview.hidden) {
          clearTimeout(timer)
          timer = setTimeout(renderPreview,100)
        }
      },
    })
  }
  function renderPreview() {
    preview.innerHTML = markdown(session.draft?.toString() ?? session.base.content)
  }
  const modes = view.querySelectorAll('.file-modes button')
  for (const button of modes) button.onclick = () => {
    const mode = button.dataset.mode
    for (const b of modes) b.setAttribute('aria-pressed',String(b === button))
    if (mode === 'read') editor?.rememberScroll()
    preview.hidden = mode === 'edit'
    body.dataset.mode = session.mode = mode
    if (!preview.hidden) renderPreview()
    if (mode !== 'read' && !opening) opening = edit().catch(err => {
      host.textContent = '编辑器加载失败，' + err.message
      opening = null
    })
  }
  name.oninput = () => {
    session.title = name.value
    updateStatus()
  }
  name.onkeydown = e => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
      e.preventDefault()
      save.click()
    }
  }
  links.onclick = () => taskLinks(doc,path,update)
  versions.onclick = () => history(doc,path,session.dirty).catch(err => toast(err.message,true))
  view.querySelector('[data-move]').onclick = move
  view.querySelector('[data-delete]').onclick = async () => {
    if (!await confirmAction('移至回收站？','可以在回收站恢复「' + doc.title + '」及其版本记录。','移至回收站')) return
    try {
      await patch(path,{action:'delete'})
      location.hash = documentRoute(projectId)
    } catch (err) { toast(err.message,true) }
  }
  favorite.onclick = async () => {
    try {
      update(await patch(path,{action:'favorite',favorite:!doc.favorite}))
      changed(projectId)
    } catch (err) { toast(err.message,true) }
  }
  save.onclick = async () => {
    saving = name.disabled = true
    editor?.lock(true)
    updateStatus()
    const draft = session.draft
    const content = draft ? draft.sliceString(0,draft.length,lineEnd) : session.base.content
    const local = {title:session.title,content}
    try {
      if (doc.version === session.base.version) {
        try {
          const saved = await patch(path,{action:'edit',baseVersion:session.base.version,...local})
          session.base = saved
          name.value = session.title = saved.title
          if (draft) session.saved = draft
          session.draft = undefined
          update(saved)
          changed(projectId)
          return
        } catch (err) {
          if (err.status !== 409) throw err
          update(await request(path))
        }
      }
      merge(path,session.base,local,doc,saved => {
        session.dirty = false
        draw()
        changed(projectId)
        toast('已保存为 v' + saved.version)
      })
    } catch (err) { toast(err.message,true) }
    finally {
      saving = name.disabled = false
      editor?.lock(false)
      updateStatus()
    }
  }

  update(doc)
  updateStatus()
  const initial = session.mode || (doc.content ? 'read' : 'edit')
  view.querySelector(`[data-mode="${initial}"]`).click()
  preview.scrollTop = session.previewScroll || 0
  return {
    get doc() { return doc },
    sync(next,nextPaths) {
      if (next.deletedAt || (!session.dirty && next.version !== session.base.version)) return false
      paths = nextPaths
      update(next)
      updateStatus()
      return true
    },
    destroy() {
      clearTimeout(timer)
      session.previewScroll = preview.scrollTop
      editor?.destroy()
    },
  }
}
