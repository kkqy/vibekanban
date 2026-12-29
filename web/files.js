import { icon } from './icons.js'
import { markdown } from './detail.js'
import { state, request, esc, empty, toast, actionLink } from './ui.js'
import { setupWebsite, setupDivider } from './file-preview.js'

const workspaces = new Map()
let activeEditor

export function closeFileEditor() {
  activeEditor?.destroy()
  activeEditor = null
}

export function renderFiles(main) {
  const base = 'projects/' + state.project.id + '/'
  const existing = main.querySelector('.project-files')
  if (existing?.dataset.base === base) return
  closeFileEditor()
  if (!workspaces.has(base)) workspaces.set(base, {
    expanded: new Set(), recent: [], drafts: new Map(), pages: [], sites: new Map(), views: new Map(),
    documents: new Map(),
  })
  const files = workspaces.get(base)
  const { drafts } = files
  const consoleView = state.style === 'b'
  main.innerHTML = `<div class="page-title wrap"><h1>项目文件</h1>
      <button class="btn compact" data-tree-toggle aria-expanded="true">${icon('dock',16)}<span>收起目录</span></button></div>
    <div class="project-files">
      <aside><div class="file-bar"><h3>文件目录</h3>
        <button class="icon-btn" title="刷新目录" aria-label="刷新目录">${icon('refresh')}</button>
      </div><div class="file-tree"></div></aside>
      <section class="file-view">
        <div class="file-tabs" aria-label="最近打开的文件" hidden></div>
        <div class="file-content">
          <div class="file-bar" hidden></div>
          <div class="file-body">
            <div class="file-source">${empty('file', '选择文件', '从目录中打开网页、编辑文本或预览媒体。')}</div>
            <div class="file-divider" role="separator" aria-label="调整分栏宽度" aria-orientation="vertical"
              aria-valuemin="20" aria-valuemax="80" tabindex="0"></div>
            <article class="file-markdown" aria-label="文档预览" hidden></article>
            <section class="website" aria-label="网站预览" hidden></section>
          </div>
        </div>
      </section>
      ${state.style === 'd' ? `<div class="file-inspector"><h3>所在位置</h3><strong>${esc(state.project.name)}</strong>
        <code></code>${actionLink('board','查看任务','board','btn compact')}${actionLink('blueprints','查看蓝图','network','btn compact')}</div>` : ''}
    </div>`
  const panel = main.querySelector('.project-files')
  panel.dataset.base = base
  const tree = panel.querySelector('.file-tree')
  const bar = panel.querySelector('.file-content .file-bar')
  const body = panel.querySelector('.file-body')
  const source = body.querySelector('.file-source')
  const documentView = body.querySelector('.file-markdown')
  const webView = body.querySelector('.website')
  const website = setupWebsite(panel, base, files, openFile)
  setupDivider(body, files)
  const tabs = panel.querySelector('.file-tabs')
  const toggle = main.querySelector('[data-tree-toggle]')
  toggle.onclick = () => {
    const collapsed = panel.classList.toggle('collapsed')
    toggle.setAttribute('aria-expanded', String(!collapsed))
    toggle.querySelector('span').textContent = collapsed ? '展开目录' : '收起目录'
  }

  const fileUrl = path => base + 'file?path=' + encodeURIComponent(path)

  async function list(container, path) {
    container.innerHTML = '<small>正在读取…</small>'
    try {
      const items = await request(base + 'files?path=' + encodeURIComponent(path))
      container.innerHTML = items.length ? '' : '<small>空目录</small>'
      for (const { name, directory } of items) {
        const file = path ? path + '/' + name : name
        const row = document.createElement('button')
        row.title = file
        const url = fileUrl(file)
        row.innerHTML = `${directory ? icon('right', 13) : ''}${icon(directory ? 'folder' : 'file', 16)}<span>${esc(name)}</span>`
        if (directory) {
          const header = document.createElement('div')
          header.className = 'file-folder'
          header.append(row, website.folderButton(file))
          const children = document.createElement('div')
          children.className = 'tree-children'
          children.hidden = !files.expanded.has(file)
          container.append(header, children)
          row.setAttribute('aria-expanded', String(!children.hidden))
          if (!children.hidden) list(children, file)
          row.onclick = () => {
            children.hidden = !children.hidden
            if (children.hidden) files.expanded.delete(file)
            else files.expanded.add(file)
            row.setAttribute('aria-expanded', String(!children.hidden))
            if (!children.hidden && !children.hasChildNodes()) list(children, file)
          }
        } else {
          container.append(row)
          row.className = 'file-leaf'
          row.dataset.url = url
          row.classList.toggle('dirty', drafts.has(file))
          if (files.selected === file) row.setAttribute('aria-current', 'true')
          row.onclick = () => openFile(file)
        }
      }
    } catch (err) {
      container.innerHTML = `<small>${esc(err.message)}</small>`
    }
  }

  async function openFile(file) {
    closeFileEditor()
    files.selected = file
    const url = fileUrl(file)
    tree.querySelector('[aria-current]')?.removeAttribute('aria-current')
    tree.querySelector(`[data-url="${CSS.escape(url)}"]`)?.setAttribute('aria-current', 'true')
    if (consoleView) {
      if (!files.recent.includes(file)) files.recent = [...files.recent, file].slice(-6)
      tabs.hidden = false
      tabs.replaceChildren()
      for (const path of files.recent) {
        const tab = document.createElement('button')
        tab.title = path
        tab.innerHTML = icon('file',14) + esc(path.split('/').at(-1))
        tab.classList.toggle('dirty',drafts.has(path))
        if (path === file) tab.setAttribute('aria-current','true')
        tab.onclick = () => openFile(path)
        tabs.append(tab)
      }
    }
    const location = panel.querySelector('.file-inspector code')
    if (location) location.textContent = file
    const src = '/api/v1/' + base + 'media?path=' + encodeURIComponent(file)
    bar.hidden = false
    bar.innerHTML = `<strong title="${esc(file)}">${esc(file)}</strong>
      <a class="icon-btn" href="${esc(src)}&amp;download" download title="下载文件" aria-label="下载文件">${icon('download')}</a>`
    source.innerHTML = '<span class="muted">正在打开…</span>'
    source.classList.remove('full-image')
    body.dataset.mode = 'edit'
    body.dataset.kind = ''
    documentView.hidden = webView.hidden = true
    try {
      let { kind, text = '' } = await request(url)
      if (files.selected !== file || !panel.isConnected) return
      const page = kind === 'text' && website.pageFor(file)
      if (!page) website.hide()
      if (kind === 'text') {
        bar.insertAdjacentHTML('beforeend', `<small></small><button class="btn primary compact" title="保存 (Ctrl / ⌘ + S)">${icon('save', 15)}保存</button>`)
        const isDocument = /\.(md|markdown)$/i.test(file)
        const host = document.createElement('div')
        host.className = 'file-editor'
        host.dataset.editorTheme = state.editorTheme
        source.replaceChildren(host)
        const save = bar.querySelector('button')
        const status = bar.querySelector('small')
        const lineEnd = text.match(/\r\n?|\n/)?.[0] || '\n'
        const session = files.documents.get(file) || {}
        let editor, loading, markdownTimer, saving = false

        function renderMarkdown() {
          if (host.isConnected && !documentView.hidden)
            documentView.innerHTML = markdown((drafts.get(file) ?? text).toString())
        }

        function updateStatus() {
          const dirty = drafts.has(file)
          tree.querySelector(`[data-url="${CSS.escape(url)}"]`)?.classList.toggle('dirty', dirty)
          if (files.selected === file) tabs.querySelector('[aria-current]')?.classList.toggle('dirty', dirty)
          status.textContent = dirty ? '未保存' : '已保存'
          status.classList.toggle('unsaved', dirty)
          save.disabled = saving || !dirty
        }

        // 草稿保留编辑器的文本结构，保存和实际预览时才需要整份字符串。
        function changed(doc) {
          if (doc.eq(session.saved)) drafts.delete(file)
          else drafts.set(file, doc)
          updateStatus()
          if (page) website.change(file)
          if (isDocument && !documentView.hidden) {
            clearTimeout(markdownTimer)
            markdownTimer = setTimeout(renderMarkdown, 100)
          }
        }

        function showEditor() {
          if (loading) return loading
          host.innerHTML = '<span class="muted">正在打开编辑器…</span>'
          loading = import('./file-editor.js').then(async ({ openEditor }) => {
            if (!host.isConnected) return
            files.documents.set(file, session)
            editor = await openEditor(host, { file, text, lineEnd, session, draft: drafts.get(file), changed, save })
            if (editor) activeEditor = editor
          }).catch(err => {
            host.textContent = '编辑器加载失败，' + err.message
            loading = null
          })
          return loading
        }

        updateStatus()
        if (isDocument || page) {
          const modes = document.createElement('div')
          modes.className = 'file-modes'
          modes.setAttribute('role', 'group')
          modes.setAttribute('aria-label',page ? '网页视图' : '文档视图')
          bar.querySelector('a').before(modes)
          const views = page ? [['read','预览'],['split','分栏'],['edit','源码']] : [['edit','编辑'],['split','分栏'],['read','预览']]
          for (const [mode, name] of views) {
            const button = document.createElement('button')
            button.type = 'button'
            button.textContent = name
            button.dataset.mode = mode
            button.onclick = () => {
              if (mode === 'read') editor?.rememberScroll()
              body.dataset.mode = mode
              for (const b of modes.children) b.setAttribute('aria-pressed', String(b === button))
              files.views.set(file, mode)
              webView.hidden = !page || mode === 'edit'
              documentView.hidden = !isDocument || mode === 'edit'
              if (!webView.hidden) website.show(page)
              else if (page) website.hide()
              if (!documentView.hidden) renderMarkdown()
              if (mode !== 'read') showEditor()
            }
            modes.append(button)
          }
          const initial = page ? (page === file ? 'read' : 'split') : (['c','e'].includes(state.style) ? 'split' : 'edit')
          const start = files.views.get(file) || initial
          modes.querySelector('[data-mode=' + start + ']').click()
        } else showEditor()
        save.onclick = async () => {
          saving = true
          save.disabled = true
          let formatError
          try {
            // 回到只显示预览的网页时，草稿可能还没有对应的编辑视图。
            if (state.formatOnSave) await showEditor()
            editor?.lock(true)
            if (state.formatOnSave && editor?.format) {
              try {
                await editor.format()
              } catch (err) {
                formatError = err.message
              }
            }
            const doc = drafts.get(file) ?? session.saved
            const value = doc.sliceString(0, doc.length, lineEnd)
            await request(url, 'PUT', { text: value })
            text = value
            session.saved = doc
            drafts.delete(file)
            if (page) website.change(file, true)
            if (formatError) toast('已保存原文，未能格式化。' + formatError, true)
            else toast('已保存 ' + file)
          } catch (err) {
            toast(err.message, true)
          } finally {
            saving = false
            editor?.lock(false)
            updateStatus()
          }
        }
      } else if (kind === 'binary') {
        source.innerHTML = empty('file', '无法预览此文件', '请下载后使用本地应用打开。')
      } else {
        const media = document.createElement(kind === 'image' ? 'img' : kind)
        body.dataset.kind = kind
        if (kind === 'image') {
          const zoom = document.createElement('button')
          zoom.className = 'btn compact'
          zoom.textContent = '实际大小'
          zoom.onclick = () => {
            zoom.textContent = source.classList.toggle('full-image') ? '适应窗口' : '实际大小'
          }
          bar.querySelector('a').before(zoom)
        }
        media.controls = true
        media.alt = file
        media.onerror = () => { if (files.selected === file) source.innerHTML = empty('file', '媒体加载失败', '请下载后使用本地应用打开。') }
        media.src = src
        source.replaceChildren(media)
      }
    } catch (err) {
      if (files.selected === file) source.textContent = err.message
    }
  }

  panel.querySelector('aside button').onclick = () => list(tree, '')
  list(tree, '')
  if (files.selected) openFile(files.selected)
}
