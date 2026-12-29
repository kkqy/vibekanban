import { icon } from './icons.js'
import { projectPicker } from './board.js'
import { state, request, esc, empty, toast } from './ui.js'

const drafts = new Map()

export function renderFiles(main) {
  const base = 'projects/' + state.project.id + '/'
  const existing = main.querySelector('.project-files')
  if (existing?.dataset.base === base) {
    main.querySelector('.project-switch').outerHTML = projectPicker()
    return
  }
  main.innerHTML = `<div class="page-title wrap"><h1>项目文件</h1>${projectPicker()}</div>
    <div class="project-files">
      <aside><div class="file-bar"><h3>文件目录</h3>
        <button class="icon-btn" title="刷新目录" aria-label="刷新目录">${icon('refresh')}</button>
      </div><div class="file-tree"></div></aside>
      <section class="file-view">${empty('file', '选择文件', '从目录中打开文件，编辑文本或预览媒体。')}</section>
    </div>`
  const panel = main.querySelector('.project-files')
  panel.dataset.base = base
  const tree = panel.querySelector('.file-tree')
  const view = panel.querySelector('.file-view')
  let selected

  async function list(container, path) {
    container.innerHTML = '<small>正在读取…</small>'
    try {
      const items = await request(base + 'files?path=' + encodeURIComponent(path))
      container.innerHTML = items.length ? '' : '<small>空目录</small>'
      for (const { name, directory } of items) {
        const file = path ? path + '/' + name : name
        const row = document.createElement('button')
        row.title = file
        const url = base + 'file?path=' + encodeURIComponent(file)
        row.innerHTML = `${directory ? icon('right', 13) : ''}${icon(directory ? 'folder' : 'file', 16)}<span>${esc(name)}</span>`
        container.append(row)
        if (directory) {
          const children = document.createElement('div')
          children.hidden = true
          container.append(children)
          row.setAttribute('aria-expanded', 'false')
          row.onclick = () => {
            children.hidden = !children.hidden
            row.setAttribute('aria-expanded', String(!children.hidden))
            if (!children.hidden && !children.hasChildNodes()) list(children, file)
          }
        } else {
          row.className = 'file-leaf'
          row.dataset.url = url
          row.classList.toggle('dirty', drafts.has(url))
          if (selected === file) row.setAttribute('aria-current', 'true')
          row.onclick = () => {
            tree.querySelector('[aria-current]')?.removeAttribute('aria-current')
            row.setAttribute('aria-current', 'true')
            selected = file
            openFile(file, url)
          }
        }
      }
    } catch (err) {
      container.innerHTML = `<small>${esc(err.message)}</small>`
    }
  }

  async function openFile(file, url) {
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
        body.innerHTML = '<textarea aria-label="文件内容" wrap="off" spellcheck="false" autocapitalize="off" autocomplete="off"></textarea>'
        const editor = body.firstChild
        const save = bar.querySelector('button')
        const status = bar.querySelector('small')
        let saved = text.replace(/\r\n?/g, '\n')
        editor.value = drafts.get(url) ?? saved
        editor.oninput = () => {
          const dirty = editor.value !== saved
          if (dirty) drafts.set(url, editor.value)
          else drafts.delete(url)
          tree.querySelector(`[data-url="${CSS.escape(url)}"]`)?.classList.toggle('dirty', dirty)
          status.textContent = dirty ? '未保存' : ''
          save.disabled = !dirty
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
}
