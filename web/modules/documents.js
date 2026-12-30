import { icon } from '../icons.js'
import {
  state as S, $, esc, date, empty, toast, byID, projectPath, request, post, patch, changed,
  modalForm, showModal, input, option, select, confirmAction, navigateOrRefresh, documentRoute,
} from '../ui.js'
import { openDocument, star } from './documents-editor.js'
import { folderPaths, moveOptions } from './document-options.js'

const workspaces = new Map()
let current

export function closeEditor() {
  current?.destroy()
  current = null
}

export function render(main) {
  const pid = S.project.id
  if (current?.pid !== pid || !current.panel.isConnected) {
    closeEditor()
    if (!workspaces.has(pid)) workspaces.set(pid, {
      folder: '', expanded: new Set(), sessions: new Map(), collapsed: false,
    })
    current = mount(main, pid, workspaces.get(pid))
  }
  return current.refresh()
}

function children(items, key) {
  const groups = new Map()
  for (const item of items.toSorted((a,b) => a.position - b.position)) {
    if (!groups.has(item[key])) groups.set(item[key], [])
    groups.get(item[key]).push(item)
  }
  return id => groups.get(id) || []
}

// 文件夹行的中部接收子项，两端调整同级顺序。接口用后一项标识插入位置。
export function dropPosition(source, target, ratio, siblings) {
  if (source.id === target.id) return
  if (target.kind === 'root') return { into: '', mark: 'inside' }
  if (target.kind === 'folder' && (source.kind === 'doc' || (ratio > .25 && ratio < .75)))
    return { into: target.id, mark: 'inside' }
  if (source.kind !== target.kind) return
  const after = ratio >= .5
  const next = siblings.findIndex(item => item.id === target.id) + Number(after)
  return { into: target.parent, beforeId: siblings[next]?.id || '', mark: after ? 'after' : 'before' }
}

function mount(main, pid, workspace) {
  const base = projectPath('documents')
  const folders = projectPath('document-folders')
  const { expanded, sessions } = workspace
  let active, signature, searchTimer, results, favorites = false
  let subfolders, leaves, paths
  main.innerHTML = `<div class="page-title wrap docs-heading">
    <div class="title-group"><button class="icon-btn" data-doc="toggle">${icon('dock')}</button>
      <h1>文档中心</h1><span class="total"></span></div>
    <div class="row wrap">
      <button class="btn compact" data-doc="import">${icon('upload',16)}导入 Markdown</button>
      <input type="file" multiple accept=".md" hidden aria-label="导入 Markdown 文件">
      <a class="btn compact" href="/api/v1/${base}/export" download>${icon('download',16)}导出全部</a>
      <button class="btn primary" data-doc="create">${icon('plus',17)}新建文档</button>
    </div></div>
    <div class="docs-panel">
      <aside aria-label="文档目录">
        <label class="search">${icon('search',16)}<input type="search" placeholder="搜索标题和正文" aria-label="搜索标题和正文"></label>
        <div class="docs-row" data-kind="root">
          <button data-doc="root">${icon('book',16)}全部文档</button>
          <button class="icon-btn" title="新建文件夹" aria-label="新建文件夹" data-doc="new-folder">${icon('plus',17)}</button>
        </div>
        <button class="docs-filter" data-doc="favorites" aria-pressed="false">${star}我的收藏</button>
        <div class="docs-tree"></div>
        <button data-doc="trash" class="docs-filter">${icon('trash',16)}回收站</button>
      </aside>
      <section class="docs-view" aria-label="文档"></section>
    </div>`
  const panel = main.querySelector('.docs-panel')
  const view = panel.querySelector('.docs-view')
  const sidebar = panel.querySelector('aside')
  const tree = panel.querySelector('.docs-tree')
  const search = sidebar.querySelector('input')
  const files = main.querySelector('.docs-heading input')
  const toggle = main.querySelector('[data-doc=toggle]')
  function setCollapsed(value) {
    workspace.collapsed = value
    panel.classList.toggle('collapsed',value)
    toggle.setAttribute('aria-expanded', String(!value))
    toggle.setAttribute('aria-label', toggle.title = value ? '展开目录' : '收起目录')
  }
  setCollapsed(workspace.collapsed)

  function index() {
    subfolders = children(S.documentFolders, 'parentId')
    leaves = children(S.documents, 'folderId')
    paths = folderPaths(S.documentFolders)
    paths.set('', '根目录')
    if (!paths.has(workspace.folder)) workspace.folder = ''
  }

  function selectFolder(id) {
    workspace.folder = id
    while (id) {
      expanded.add(id)
      id = byID(S.documentFolders,id)?.parentId
    }
  }

  function folderOptions(selected, exclude) {
    const entries = []
    function visit(id) {
      if (id === exclude) return
      entries.push([id, paths.get(id)])
      for (const item of subfolders(id)) visit(item.id)
    }
    visit('')
    return moveOptions(entries, selected)
  }

  function leaf(doc) {
    const title = esc(doc.title)
    return `<a class="docs-row docs-leaf" data-kind="doc" data-id="${esc(doc.id)}" data-parent="${esc(doc.folderId)}"
      href="#${esc(documentRoute(pid,doc.id))}" draggable="${results == null && !favorites}" title="${title}"
      ${S.id === doc.id ? 'aria-current="page"' : ''}>
      ${icon('file',16)}<span>${title}</span>${doc.favorite ? star : ''}${sessions.get(doc.id)?.dirty ? '<i aria-label="未保存"></i>' : ''}</a>`
  }

  function branch(parent) {
    return subfolders(parent).map(({id, name}) => {
      const open = expanded.has(id)
      return `<div class="docs-row" data-kind="folder" data-id="${esc(id)}" data-parent="${esc(parent)}" draggable="true">
        <button aria-expanded="${open}" aria-pressed="${workspace.folder === id}" data-doc="folder" title="${esc(name)}">
          ${icon('right',13)}${icon('folder',16)}<span>${esc(name)}</span></button>
        <button data-doc="manage" class="icon-btn" aria-label="管理文件夹 ${esc(name)}" title="管理文件夹">${icon('more',16)}</button>
      </div>${open ? `<div class="docs-children">${branch(id) || '<small>空文件夹</small>'}</div>` : ''}`
    }).join('') + leaves(parent).map(leaf).join('')
  }

  function draw() {
    const list = favorites ? S.documents.filter(d => d.favorite) : results
    const folder = workspace.folder
    main.querySelector('.docs-heading .total').textContent = S.documents.length
    main.querySelector('[data-doc=import]').title = '导入到' + paths.get(folder)
    sidebar.querySelector('[data-doc=root]').setAttribute('aria-pressed', String(!list && !folder))
    sidebar.querySelector('[data-doc=favorites]').setAttribute('aria-pressed', String(favorites))
    const focused = tree.contains(document.activeElement) ? document.activeElement : null
    const id = focused?.closest('[data-id]')?.dataset.id
    const scroll = tree.scrollTop
    tree.innerHTML = list ? list.map(leaf).join('') || `<small>${favorites ? '还没有收藏' : '没有找到文档'}</small>` : branch('')
    if (id) tree.querySelector(`[data-id="${CSS.escape(id)}"]${focused.dataset.doc ? ' [data-doc=' + focused.dataset.doc + ']' : ''}`)?.focus({preventScroll:true})
    tree.scrollTop = scroll
    if (S.id) return
    const title = favorites ? '我的收藏' : list ? '搜索结果' : folder ? paths.get(folder) : '最近更新'
    const docs = list ?? (folder ? leaves(folder) : S.documents.toSorted((a,b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt)))
    const items = docs.map(d => `<a class="docs-entry" href="#${esc(documentRoute(pid,d.id))}">
      ${icon('file',19)}<span><b>${esc(d.title)}</b><small>${esc(paths.get(d.folderId))}</small></span>
      ${d.favorite ? star : ''}<small>v${d.version}</small><time>${date(d.updatedAt)}</time></a>`).join('')
    const dirs = list || !folder ? '' : subfolders(folder).map(f =>
      `<button class="docs-entry" data-id="${esc(f.id)}" data-doc="folder">${icon('folder',19)}<b>${esc(f.name)}</b>${icon('right',15)}</button>`).join('')
    const top = view.querySelector('.docs-index')?.scrollTop || 0
    view.innerHTML = `<div class="docs-index"><h2>${esc(title)}</h2>${dirs + items || (list ?
      empty(favorites ? 'book' : 'search',favorites ? '还没有收藏' : '没有找到文档',favorites ? '点击文档标题旁的星标即可收藏。' : '试试其他关键词。') :
      empty('book',folder ? '文件夹里还没有文档' : '还没有文档','新建一篇文档，或从本地导入 Markdown 文件。',
        '<button class="btn compact" data-doc="create">' + icon('plus',16) + '新建文档</button>'))}</div>`
    view.firstElementChild.scrollTop = top
  }

  async function find() {
    const query = search.value.trim()
    const docs = query ? await request(base + '?q=' + encodeURIComponent(query)) : null
    if (query !== search.value.trim() || !panel.isConnected) return
    results = docs
    draw()
  }
  search.oninput = () => {
    clearTimeout(searchTimer)
    favorites = false
    searchTimer = setTimeout(() => find().catch(err => toast(err.message,true)), 180)
  }
  function clearFilter() {
    clearTimeout(searchTimer)
    search.value = ''
    results = null
    favorites = false
  }

  function create(isFolder) {
    modalForm(isFolder ? '新建文件夹' : '新建文档',
      input('name', isFolder ? '文件夹名称' : '文档标题', '', 'required autofocus') +
      select('parent','所在目录',folderOptions(workspace.folder)), '创建', async data => {
        const parent = data.get('parent')
        const name = data.get('name').trim()
        const item = isFolder ? await post(folders,{name,parentId:parent}) : await post(base,{title:name,folderId:parent,content:''})
        clearFilter()
        selectFolder(parent)
        if (isFolder) {
          expanded.add(item.id)
          workspace.folder = item.id
          changed(pid)
        } else location.hash = documentRoute(pid,item.id)
      })
  }

  async function move(kind, id, into, beforeId) {
    if (kind === 'folder') await patch(folders + '/' + id,{action:'move',parentId:into,beforeId})
    else await patch(base + '/' + id,{action:'move',folderId:into,beforeId})
    clearFilter()
    selectFolder(into)
    changed(pid)
  }

  function moveDialog(kind, item) {
    const folder = kind === 'folder'
    const form = modalForm(folder ? '移动文件夹' : '移动文档',
      select('parent','移动到',folder ? folderOptions(item.parentId, item.id) : folderOptions(item.folderId)) +
      select('before','排在',''), '移动', data => move(kind,item.id,data.get('parent'),data.get('before')))
    const parent = form.elements.parent
    parent.onchange = () => {
      const peers = folder ? subfolders(parent.value) : leaves(parent.value)
      const entries = peers.filter(p => p.id !== item.id).map(p => [p.id, folder ? p.name : p.title])
      form.elements.before.innerHTML = option('','末尾') + moveOptions(entries, '', ' 之前')
    }
    parent.onchange()
  }

  function manage(folder) {
    const path = folders + '/' + folder.id
    const form = modalForm('管理文件夹',input('name','文件夹名称',folder.name,'required autofocus'),
      '重命名',async data => {
        await patch(path,{action:'rename',name:data.get('name')})
        changed(pid)
      })
    form.querySelector('footer').insertAdjacentHTML('afterbegin',
      '<button class="btn red" type="button" data-remove>删除</button><button class="btn" type="button" data-move>移动</button><span class="space"></span>')
    form.querySelector('[data-move]').onclick = () => moveDialog('folder',folder)
    form.querySelector('[data-remove]').onclick = async () => {
      if (!await confirmAction('删除文件夹？','将删除空文件夹「' + folder.name + '」。','删除')) return
      try {
        await patch(path,{action:'delete'})
        $('#modal').close()
        changed(pid)
      } catch (err) { toast(err.message,true) }
    }
  }

  files.onchange = async () => {
    const folderId = workspace.folder
    const selected = [...files.files]
    files.value = ''
    if (!selected.length) return
    let first, count = 0
    for (const file of selected) {
      try {
        const item = await post(base,{folderId,title:file.name.replace(/\.md$/i,''),content:await file.text()})
        first ||= item
        count++
      } catch (err) {
        toast(`已导入 ${count} 篇，${file.name} 导入失败。${err.message}`,true)
        changed(pid)
        return
      }
    }
    toast(`已导入 ${count} 篇文档`)
    clearFilter()
    location.hash = documentRoute(pid,first.id)
  }

  async function trash() {
    const items = await request(base + '?deleted=true')
    showModal('回收站', `<div class="modal-body docs-trash">${items.map(item =>
      `<div class="row"><a class="docs-entry" href="#${esc(documentRoute(pid,item.id))}">${icon('file',16)}
        <span><b>${esc(item.title)}</b><small>${date(item.deletedAt)} 删除</small></span></a>
        <button class="btn compact" data-restore="${esc(item.id)}">恢复</button></div>`).join('') || empty('trash','回收站为空')}</div>`)
    $('.docs-trash').onclick = async e => {
      const button = e.target.closest('[data-restore]')
      if (!button) return
      try {
        const item = await patch(base + '/' + button.dataset.restore,{action:'restore'})
        $('#modal').close()
        clearFilter()
        navigateOrRefresh(documentRoute(pid,item.id),pid)
        toast('文档已恢复')
      } catch (err) { toast(err.message,true) }
    }
  }

  function action(e) {
    const button = e.target.closest('[data-doc]')
    if (!button) return
    const id = button.closest('[data-id]')?.dataset.id
    switch (button.dataset.doc) {
      case 'toggle': return setCollapsed(!workspace.collapsed)
      case 'create': return create(false)
      case 'new-folder': return create(true)
      case 'import': return files.click()
      case 'manage': return manage(byID(S.documentFolders,id))
      case 'trash': return trash().catch(err => toast(err.message,true))
      case 'folder':
        if (workspace.folder === id && expanded.has(id)) expanded.delete(id)
        else selectFolder(id)
        break
      case 'favorites': {
        const show = !favorites
        clearFilter()
        favorites = show
        break
      }
      case 'root':
        clearFilter()
        selectFolder('')
        if (S.id) location.hash = documentRoute(pid)
        break
    }
    draw()
  }
  main.querySelector('.docs-heading').onclick = action
  panel.onclick = action

  let moving, destination
  sidebar.ondragstart = e => {
    const row = e.target.closest('[draggable=true]')
    if (!row) return
    moving = row
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain',row.dataset.id)
    row.classList.add('moving')
  }
  sidebar.ondragover = e => {
    if (!moving) return
    sidebar.querySelector('[data-drop]')?.removeAttribute('data-drop')
    const row = e.target.closest('[data-kind]')
    if (!row || row === moving) return
    const { top, height } = row.getBoundingClientRect()
    const siblings = moving.dataset.kind === 'folder' ? subfolders : leaves
    destination = dropPosition(moving.dataset,row.dataset,(e.clientY-top)/height,siblings(row.dataset.parent))
    if (!destination) return
    e.preventDefault()
    row.dataset.drop = destination.mark
  }
  sidebar.ondrop = e => {
    if (!moving || !e.target.closest('[data-drop]')) return
    e.preventDefault()
    move(moving.dataset.kind,moving.dataset.id,destination.into,destination.beforeId).catch(err => toast(err.message,true))
  }
  sidebar.ondragend = () => {
    moving?.classList.remove('moving')
    moving = null
    sidebar.querySelector('[data-drop]')?.removeAttribute('data-drop')
  }

  async function refresh() {
    const meta = byID(S.documents,S.id)
    const next = JSON.stringify([S.id,S.documents,S.documentFolders])
    const switched = S.id !== active?.doc.id
    if (switched) {
      active?.destroy()
      active = null
    }
    if (next !== signature) {
      signature = next
      index()
      if (meta && meta.folderId !== active?.doc.folderId) selectFolder(meta.folderId)
      if (search.value.trim()) await find()
      else draw()
      if (switched) tree.querySelector('[aria-current]')?.scrollIntoView({block:'nearest'})
    }
    if (!S.id) return
    let doc = active?.doc
    if (!doc || doc.updatedAt !== meta?.updatedAt || doc.version !== meta?.version) {
      try {
        doc = await request(base + '/' + S.id)
      } catch (err) {
        view.innerHTML = empty('file','无法打开文档',esc(err.message),`<a class="btn" href="#${esc(documentRoute(pid))}">返回文档中心</a>`)
        return
      }
    }
    if (!panel.isConnected) return
    if (active && active.sync(doc,paths)) return
    active?.destroy()
    active = openDocument(view,doc,workspace,paths,() => moveDialog('doc',byID(S.documents,doc.id)),draw)
  }
  return { panel,pid,refresh,destroy() {
    clearTimeout(searchTimer)
    active?.destroy()
  } }
}
