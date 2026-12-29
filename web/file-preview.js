import { icon } from './icons.js'
import { esc, post, showModal, state } from './ui.js'

// 同一项目可以有多个静态站点。嵌套时，最近的已选目录对应网页中的「/」。
export function websiteRoot(file, roots) {
  let match = ''
  for (const root of roots)
    if (root.length > match.length && file.startsWith(root + '/')) match = root
  return match
}

// 目录可以在打开网页之后再设为站点，用当前的目录设置查找最近看过的匹配页面。
export function websitePage(file, roots, pages) {
  if (/\.html?$/i.test(file)) return file
  if (!/\.(css|m?js|json)$/i.test(file)) return
  const folder = websiteRoot(file, roots)
  return pages.find(entry => websiteRoot(entry, roots) === folder)
}

export function websiteDrafts(drafts, root) {
  const prefix = root ? root + '/' : ''
  return Object.fromEntries([...drafts]
    .filter(([file]) => file.startsWith(prefix) && /\.(?:html?|css|m?js|json|svg|txt|xml|csv|tsv|webmanifest)$/i.test(file))
    .map(([file, text]) => [file.slice(prefix.length), text.toString()]))
}

export function websitePath(file, root) {
  return '/' + file.slice(root ? root.length + 1 : 0).split('/').map(encodeURIComponent).join('/')
}

export function setupWebsite(panel, base, files, openFile) {
  const storageKey = 'vk-web-roots-' + base
  const roots = new Set(JSON.parse(localStorage.getItem(storageKey) || '[]'))
  const container = panel.querySelector('.website')
  container.innerHTML = `<div class="website-bar">
    <button class="website-root" title="更改预览根目录">${icon('folder',15)}<span>根目录</span><b></b>${icon('edit',13)}</button>
    <button class="website-page"></button>
    <div class="website-actions">
      <button class="icon-btn" title="刷新预览" aria-label="刷新预览">${icon('refresh',16)}</button>
      <button class="icon-btn" title="网页全屏" aria-label="网页全屏">${icon('expand',16)}</button>
      <a class="icon-btn" title="在新标签页打开" aria-label="在新标签页打开" target="_blank" rel="noopener noreferrer">${icon('external',16)}</a>
    </div>
  </div>
  <div class="website-info" role="status"></div>`
  const message = container.querySelector('.website-info')
  const rootButton = container.querySelector('.website-root')
  const pageButton = container.querySelector('.website-page')
  const [refresh, fullscreen, tab] = container.querySelector('.website-actions').children
  if (state.session && !state.session.local) tab.title = '在新标签页打开（地址可读取站点文件和草稿，请勿转发）'
  let page, root, channel, frame

  function markFolder(button) {
    const folder = button.dataset.website
    const active = roots.has(folder)
    button.setAttribute('aria-pressed', String(active))
    button.title = active ? '取消「' + folder + '」的预览根目录设置' : '将「' + folder + '」设为预览根目录'
    button.setAttribute('aria-label', button.title)
  }

  function updateRoots() {
    localStorage.setItem(storageKey, JSON.stringify([...roots]))
    for (const button of panel.querySelectorAll('[data-website]')) markFolder(button)
    if (!page) return
    if (websitePage(files.selected, roots, files.pages) === page) show(page)
    else openFile(files.selected)
  }

  function folderButton(folder) {
    const button = document.createElement('button')
    button.className = 'site-marker'
    button.dataset.website = folder
    button.innerHTML = icon('globe', 15)
    markFolder(button)
    button.onclick = () => {
      if (roots.has(folder)) roots.delete(folder)
      else roots.add(folder)
      updateRoots()
    }
    return button
  }

  rootButton.onclick = () => {
    const parts = page.split('/').slice(0, -1)
    const folders = ['', ...parts.map((_,i) => parts.slice(0,i+1).join('/'))]
    showModal('选择预览根目录', `<div class="modal-body website-folders">
      <p>网页中以 / 开头的地址会从所选目录读取。也可以在文件树中为其他网站单独设置。</p>
      ${folders.map(path => `<button aria-pressed="${path === root}">${icon('folder',16)}<span>${esc(path || '项目根目录')}</span>${path === root ? icon('check',16) : ''}</button>`).join('')}
    </div>`, 'small')
    const modal = document.querySelector('#modal')
    for (const [i, button] of modal.querySelectorAll('.website-folders button').entries()) {
      button.onclick = () => {
        for (const deeper of folders.slice(i+1)) roots.delete(deeper)
        if (i) roots.add(folders[i])
        modal.close()
        updateRoots()
      }
    }
  }

  function closeFrame() {
    channel?.close()
    channel = null
    frame?.remove()
    frame = null
  }

  // 预览地址按标签页和根目录复用，草稿始终是当前目录内的完整快照。
  async function publish(action = 'open', folder = root) {
    const entry = page
    if (!files.sites.has(folder)) files.sites.set(folder, {})
    const site = files.sites.get(folder)
    clearTimeout(site.timer)
    site.timer = null
    const drafts = websiteDrafts(files.drafts, folder)
    const send = () => post(base + 'web-preview', {root:folder, host:site.host, drafts})
    site.pending = (site.pending || Promise.resolve()).then(send, send)
    try {
      const { host } = await site.pending
      site.host = host
      if (action === 'sync' || entry !== page || folder !== root || !panel.isConnected) return
      if (action !== 'open' && channel && tab.host === host) {
        channel.postMessage(action)
        return
      }
      const origin = location.protocol + '//' + host
      const path = websitePath(entry, folder)
      tab.href = origin + path
      message.hidden = true
      // 切换入口页时重新创建框架，同一页的样式更新继续使用原来的文档。
      closeFrame()
      frame = document.createElement('iframe')
      frame.title = '网页预览'
      frame.referrerPolicy = 'no-referrer'
      frame.setAttribute('sandbox', 'allow-scripts allow-same-origin allow-forms allow-downloads')
      frame.onload = () => {
        const {port1, port2} = new MessageChannel()
        channel = port1
        channel.onmessage = ({data}) => {
          if (data === 'escape' && container.classList.contains('full-website')) fullscreen.click()
          else if (data.startsWith(origin + '/')) tab.href = data
        }
        frame.contentWindow.postMessage('connect', origin, [port2])
      }
      frame.src = origin + '/.vk-frame#' + path
      container.append(frame)
    } catch (error) {
      if (!site.host) files.sites.delete(folder)
      if (action === 'sync' || entry !== page || folder !== root) return
      closeFrame()
      tab.removeAttribute('href')
      message.hidden = false
      message.textContent = error.message
    }
  }

  function show(entry) {
    const folder = websiteRoot(entry, roots)
    pageButton.hidden = entry === files.selected
    pageButton.textContent = entry.split('/').at(-1)
    pageButton.title = '返回 ' + entry
    if (page === entry && root === folder) return
    page = entry
    root = folder
    files.pages = [entry, ...files.pages.filter(path => path !== entry)]
    rootButton.querySelector('span').hidden = !root
    rootButton.querySelector('b').textContent = root || '项目根目录'
    rootButton.setAttribute('aria-label', root ? '根目录 ' + root : '项目根目录')
    rootButton.title = '更改预览根目录（' + (root || '项目根目录') + '）'
    tab.removeAttribute('href')
    message.textContent = '正在打开网页…'
    message.hidden = false
    closeFrame()
    publish()
  }

  refresh.onclick = () => publish('reload')
  pageButton.onclick = () => openFile(page)
  fullscreen.onclick = () => {
    const active = container.classList.toggle('full-website')
    fullscreen.title = active ? '退出网页全屏' : '网页全屏'
    fullscreen.setAttribute('aria-label', fullscreen.title)
    fullscreen.innerHTML = icon(active ? 'shrink' : 'expand', 16)
    fullscreen.focus()
  }
  container.onkeydown = e => {
    if (e.key === 'Escape' && container.classList.contains('full-website')) fullscreen.click()
  }

  return {
    folderButton, show,
    pageFor(file) {
      return websitePage(file, roots, files.pages)
    },
    change(file, saved = false) {
      const folder = websiteRoot(file, roots)
      const site = files.sites.get(folder)
      if (!site || (saved && site.timer)) return
      clearTimeout(site.timer)
      const css = /\.css$/i.test(file)
      // 切到源码时也同步已经打开的网站，便于在独立标签页中刷新查看。
      site.timer = setTimeout(() => {
        const visible = !saved && page && root === folder && panel.isConnected
        publish(visible ? (css ? 'css' : 'reload') : 'sync', folder)
      }, css ? 120 : 300)
    },
    hide() {
      page = null
      closeFrame()
    },
  }
}

export function setupDivider(body, files) {
  const divider = body.querySelector('.file-divider')
  function set(width) {
    files.split = Math.max(20, Math.min(80, Math.round(width)))
    body.style.setProperty('--file-split', files.split + '%')
    divider.setAttribute('aria-valuenow', files.split)
  }
  set(files.split || 50)
  divider.onpointerdown = e => {
    divider.setPointerCapture(e.pointerId)
    body.classList.add('resizing')
    const rect = body.getBoundingClientRect()
    divider.onpointermove = pointer => set((pointer.clientX - rect.left) / rect.width * 100)
  }
  divider.onlostpointercapture = () => {
    body.classList.remove('resizing')
    divider.onpointermove = null
  }
  divider.ondblclick = () => set(50)
  divider.onkeydown = e => {
    if (!['ArrowLeft','ArrowRight'].includes(e.key)) return
    e.preventDefault()
    set(files.split + (e.key === 'ArrowLeft' ? -5 : 5))
  }
}
