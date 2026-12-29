import { icon } from './icons.js'
import { markdown } from './detail.js'
import { state, request, esc, empty, toast, actionLink } from './ui.js'

const drafts = new Map()
const workspaces = new Map()

export function renderFiles(main) {
  const base = 'projects/' + state.project.id + '/'
  const existing = main.querySelector('.project-files')
  if (existing?.dataset.base === base) return
  if (!workspaces.has(base)) workspaces.set(base, { expanded: new Set(), recent: [] })
  const files = workspaces.get(base)
  const consoleView = state.style === 'b'
  main.innerHTML = `<div class="page-title wrap"><h1>项目文件</h1>
      <button class="btn compact" data-tree-toggle aria-expanded="true">${icon('dock',16)}<span>收起目录</span></button></div>
    <div class="project-files">
      <aside><div class="file-bar"><h3>文件目录</h3>
        <button class="icon-btn" title="刷新目录" aria-label="刷新目录">${icon('refresh')}</button>
      </div><div class="file-tree"></div></aside>
      <section class="file-view">
        <div class="file-tabs" aria-label="最近打开的文件" hidden></div>
        <div class="file-content">${empty('file', '选择文件', '从目录中打开文件，编辑文本或预览媒体。')}</div>
      </section>
      ${state.style === 'd' ? `<div class="file-inspector"><h3>所在位置</h3><strong>${esc(state.project.name)}</strong>
        <code></code>${actionLink('board','查看任务','board','btn compact')}${actionLink('blueprints','查看蓝图','network','btn compact')}</div>` : ''}
    </div>`
  const panel = main.querySelector('.project-files')
  panel.dataset.base = base
  const tree = panel.querySelector('.file-tree')
  const view = panel.querySelector('.file-content')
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
        container.append(row)
        if (directory) {
          const children = document.createElement('div')
          children.hidden = !files.expanded.has(file)
          container.append(children)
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
          row.className = 'file-leaf'
          row.dataset.url = url
          row.classList.toggle('dirty', drafts.has(url))
          if (files.selected === file) row.setAttribute('aria-current', 'true')
          row.onclick = () => openFile(file)
        }
      }
    } catch (err) {
      container.innerHTML = `<small>${esc(err.message)}</small>`
    }
  }

  async function openFile(file) {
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
        tab.classList.toggle('dirty',drafts.has(fileUrl(path)))
        if (path === file) tab.setAttribute('aria-current','true')
        tab.onclick = () => openFile(path)
        tabs.append(tab)
      }
    }
    const location = panel.querySelector('.file-inspector code')
    if (location) location.textContent = file
    const src = '/api/v1/' + base + 'media?path=' + encodeURIComponent(file)
    view.innerHTML = `<div class="file-bar"><strong title="${esc(file)}">${esc(file)}</strong>
      <a class="icon-btn" href="${esc(src)}&amp;download" download title="下载文件" aria-label="下载文件">${icon('download')}</a></div>
      <div class="file-body"><span class="muted">正在打开…</span></div>`
    const body = view.querySelector('.file-body')
    const bar = view.querySelector('.file-bar')
    try {
      const { kind, text = '' } = await request(url)
      if (kind === 'text') {
        bar.insertAdjacentHTML('beforeend', `<small></small><button class="btn primary compact" title="保存 (Ctrl / ⌘ + S)">${icon('save', 15)}保存</button>`)
        const isDocument = /\.(md|markdown)$/i.test(file)
        body.innerHTML = `<div class="file-editor">${consoleView ? '<pre class="line-numbers" aria-hidden="true"></pre>' : ''}
          <textarea aria-label="文件内容" wrap="off" spellcheck="false" autocapitalize="off" autocomplete="off"></textarea></div>
          ${isDocument ? '<article class="file-markdown" aria-label="文档预览"></article>' : ''}`
        const editor = body.querySelector('textarea')
        const lines = body.querySelector('.line-numbers')
        const preview = body.querySelector('article')
        const save = bar.querySelector('button')
        const status = bar.querySelector('small')
        let saved = text.replace(/\r\n?/g, '\n')
        editor.value = drafts.get(url) ?? saved
        if (lines) editor.onscroll = () => { lines.scrollTop = editor.scrollTop }
        if (preview) {
          const modes = document.createElement('div')
          modes.className = 'file-modes'
          modes.setAttribute('role', 'group')
          modes.setAttribute('aria-label','文档视图')
          bar.querySelector('a').before(modes)
          for (const [mode, name] of [['edit','编辑'],['split','分栏'],['read','预览']]) {
            const button = document.createElement('button')
            button.type = 'button'
            button.textContent = name
            button.dataset.mode = mode
            button.onclick = () => {
              body.dataset.mode = mode
              for (const b of modes.children) b.setAttribute('aria-pressed', String(b === button))
              if (mode !== 'edit') preview.innerHTML = markdown(editor.value)
            }
            modes.append(button)
          }
          const start = ['c','e'].includes(state.style) ? 'split' : 'edit'
          modes.querySelector('[data-mode=' + start + ']').click()
        }
        editor.oninput = () => {
          const dirty = editor.value !== saved
          if (dirty) drafts.set(url, editor.value)
          else drafts.delete(url)
          tree.querySelector(`[data-url="${CSS.escape(url)}"]`)?.classList.toggle('dirty', dirty)
          tabs.querySelector('[aria-current]')?.classList.toggle('dirty', dirty)
          status.textContent = dirty ? '未保存' : '已保存'
          status.classList.toggle('unsaved',dirty)
          save.disabled = !dirty
          if (lines) {
            const count = editor.value.split('\n').length
            if (Number(lines.dataset.count) !== count) {
              lines.dataset.count = count
              lines.textContent = Array.from({length:count}, (_,i)=>i+1).join('\n')
            }
          }
          if (preview && body.dataset.mode === 'split') preview.innerHTML = markdown(editor.value)
        }
        editor.oninput()
        save.onclick = async () => {
          const value = editor.value
          save.disabled = true
          editor.readOnly = true
          try {
            await request(url, 'PUT', { text: text.includes('\r\n') ? value.replaceAll('\n', '\r\n') : value })
            saved = value
            toast('已保存 ' + file)
          } catch (err) {
            toast(err.message, true)
          } finally {
            editor.readOnly = false
            editor.oninput()
          }
        }
        editor.onkeydown = (e) => {
          if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
            e.preventDefault()
            save.click()
          }
        }
      } else if (kind === 'binary') {
        body.innerHTML = empty('file', '无法预览此文件', '请下载后使用本地应用打开。')
      } else {
        const media = document.createElement(kind === 'image' ? 'img' : kind)
        body.dataset.kind = kind
        if (kind === 'image') {
          const zoom = document.createElement('button')
          zoom.className = 'btn compact'
          zoom.textContent = '实际大小'
          zoom.onclick = () => {
            zoom.textContent = body.classList.toggle('full-image') ? '适应窗口' : '实际大小'
          }
          bar.querySelector('a').before(zoom)
        }
        media.controls = true
        media.alt = file
        media.onerror = () => { body.innerHTML = empty('file', '媒体加载失败', '请下载后使用本地应用打开。') }
        media.src = src
        body.replaceChildren(media)
      }
    } catch (err) {
      body.textContent = err.message
    }
  }

  panel.querySelector('aside button').onclick = () => list(tree, '')
  list(tree, '')
  if (files.selected) openFile(files.selected)
}
