import { icon } from './icons.js'
import { toast } from './ui.js'
import { fileFormatter, formattingEdit } from './file-format.js'
import {
  Compartment, EditorState, EditorView, StateEffect, Text, languageFor, keymap,
  lineNumbers, highlightActiveLine, highlightActiveLineGutter, drawSelection, dropCursor, rectangularSelection,
  history, historyKeymap, defaultKeymap, indentWithTab, undo, redo, undoDepth, redoDepth, selectAll,
  toggleComment, indentLess, indentMore, indentUnit, indentOnInput, indentationMarkers,
  bracketMatching, syntaxHighlighting, classHighlighter, foldGutter, foldKeymap, foldAll, unfoldAll,
  autocompletion, completionKeymap, closeBrackets, closeBracketsKeymap,
  search, searchKeymap, gotoLine, openSearchPanel, highlightSelectionMatches,
} from './vendor/editor/index.js'

const wrapping = new Compartment()
const editing = new Compartment()
const phrases = {
  Find: '查找', Replace: '替换为', next: '下一个', previous: '上一个', all: '全选',
  'match case': '区分大小写', regexp: '正则表达式', 'by word': '全词匹配',
  replace: '替换', 'replace all': '全部替换', close: '关闭', 'Go to line': '跳转到行', go: '跳转',
  'current match': '当前匹配', 'on line': '所在行', 'replaced match on line $': '已替换第 $ 行的匹配项',
  'replaced $ matches': '已替换 $ 处', 'Fold line': '折叠', 'Unfold line': '展开',
  'folded code': '已折叠的代码', unfold: '展开', 'Folded lines': '已折叠行', 'Unfolded lines': '已展开行',
  to: '至', Completions: '补全建议', 'Selection deleted': '已删除所选内容', 'Control character': '控制字符',
}

function openReplace(view) {
  openSearchPanel(view)
  view.dom.querySelector('input[name=replace]')?.select()
  return true
}

function editorExtensions(doc, name, language, wrap, prose) {
  const firstIndent = doc.sliceString(0, Math.min(doc.length, 4096)).match(/^(\t| {2,})\S/m)?.[1]
  const unit = ['Go', 'Makefile'].includes(name) ? '\t' : firstIndent || (name === 'Python' ? '    ' : '  ')
  return [
    EditorState.phrases.of(phrases), EditorState.allowMultipleSelections.of(true),
    EditorView.contentAttributes.of({ 'aria-label': prose ? '文档正文' : '文件内容', spellcheck: 'false', autocapitalize: 'off' }),
    lineNumbers(), highlightActiveLineGutter(), highlightActiveLine(), foldGutter(),
    drawSelection(), dropCursor(), rectangularSelection(), history(), highlightSelectionMatches(),
    indentUnit.of(unit), EditorState.tabSize.of(4), indentOnInput(),
    indentationMarkers({ colors: { light: 'var(--code-guide)', activeLight: 'var(--code-guide-active)' } }),
    language || [], syntaxHighlighting(classHighlighter), bracketMatching(), closeBrackets(),
    autocompletion({ activateOnTyping: false }), search({ top: true }),
    wrapping.of(wrap ? EditorView.lineWrapping : []), editing.of([]),
    keymap.of([
      { key: 'Ctrl-h', run: openReplace, scope: 'editor search-panel' },
      { key: 'Mod-Alt-f', run: openReplace, scope: 'editor search-panel' },
      { key: 'Ctrl-g', run: gotoLine, scope: 'editor search-panel' },
      ...completionKeymap, ...closeBracketsKeymap, ...searchKeymap, ...historyKeymap,
      ...foldKeymap, ...defaultKeymap, indentWithTab,
    ]),
  ]
}

// 文件切换时只保留文档状态和滚动位置。事件和 DOM 绑定在当前视图上。
export async function openEditor(host, { file, text, lineEnd, session, draft, changed, save, prose = false }) {
  const descriptor = languageFor(file)
  const name = descriptor?.name ?? '纯文本'
  const parser = fileFormatter(file, name)
  const language = await descriptor?.load()
  if (!host.isConnected) return
  const wrapKey = prose ? 'vk-document-wrap' : 'vk-editor-wrap'
  const wrap = (localStorage.getItem(wrapKey) ?? String(prose)) === 'true'
  const disk = Text.of(text.split(/\r\n?|\n/))
  session.saved = disk
  let state = session.state
  if (!state || !state.doc.eq(draft ?? disk)) {
    const doc = draft ?? disk
    session.extensions = editorExtensions(doc, name, language, wrap, prose)
    state = EditorState.create({ doc, extensions: session.extensions })
    session.scroll = undefined
  } else {
    state = state.update({ effects: wrapping.reconfigure(wrap ? EditorView.lineWrapping : []) }).state
  }

  const ending = lineEnd === '\r\n' ? 'CRLF' : lineEnd === '\r' ? 'CR' : 'LF'
  host.innerHTML = `<div class="code-surface"></div>
    <div class="code-status">
      <span class="code-language">${icon('braces',14)}${name}</span>
      <button type="button" data-find aria-label="查找" title="查找 (Ctrl / ⌘ + F)">${icon('search',14)}</button>
      ${parser ? `<button type="button" data-format aria-label="格式化文档" title="格式化文档 (Shift + Alt + F)">${icon('format',15)}<span>格式化</span></button>` : ''}
      <button type="button" data-wrap aria-label="自动换行" title="自动换行 (Alt + Z)">${icon('wrap',15)}<span>自动换行</span></button>
      <button type="button" data-position title="跳转到行 (Ctrl + G)"></button>
      <span class="code-encoding">UTF-8</span><span class="code-ending">${ending}</span>
    </div>`
  const position = host.querySelector('[data-position]')
  const wrapButton = host.querySelector('[data-wrap]')
  const formatButton = host.querySelector('[data-format]')
  function updatePosition(state) {
    const head = state.selection.main.head
    const line = state.doc.lineAt(head)
    position.textContent = `第 ${line.number} 行，第 ${head - line.from + 1} 列`
  }
  const view = new EditorView({
    state, parent: host.firstElementChild, scrollTo: session.scroll,
    dispatchTransactions(transactions, view) {
      view.update(transactions)
      if (transactions.some(tr => tr.docChanged)) changed(view.state.doc)
      if (transactions.some(tr => tr.docChanged || tr.selection)) updatePosition(view.state)
    },
  })
  updatePosition(view.state)
  function lock(locked) {
    if (!host.isConnected) return
    if (formatButton) formatButton.disabled = locked
    view.dispatch({ effects: editing.reconfigure(locked ? EditorState.readOnly.of(true) : []) })
  }
  async function format(selected = false) {
    formatButton.setAttribute('aria-busy', 'true')
    try {
      const edit = await formattingEdit(view.state, parser, selected)
      if (edit && host.isConnected) view.dispatch(edit)
      return !!edit
    } finally {
      formatButton.removeAttribute('aria-busy')
    }
  }
  async function formatCommand(selected = false) {
    if (view.state.readOnly) return
    lock(true)
    save.disabled = true
    try {
      const updated = await format(selected)
      if (host.isConnected) toast(updated ? '已格式化' : '格式无需调整')
    } catch (err) {
      toast((selected ? '请选中完整的代码片段。' : '格式化失败。') + err.message, true)
    } finally {
      lock(false)
      // 项目文档还需检查标题变化和新版本提示。
      if (prose && host.isConnected) changed(view.state.doc)
      else save.disabled = view.state.doc.eq(session.saved)
    }
  }
  if (formatButton) formatButton.onclick = () => {
    view.focus()
    formatCommand()
  }
  position.onclick = () => gotoLine(view)
  host.querySelector('[data-find]').onclick = () => openSearchPanel(view)
  wrapButton.setAttribute('aria-pressed', String(wrap))
  wrapButton.onclick = () => {
    const next = wrapButton.getAttribute('aria-pressed') !== 'true'
    wrapButton.setAttribute('aria-pressed', String(next))
    localStorage.setItem(wrapKey, String(next))
    view.dispatch({ effects: wrapping.reconfigure(next ? EditorView.lineWrapping : []) })
    view.focus()
  }
  host.onkeydown = e => {
    if (e.isComposing) return
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
      e.preventDefault()
      save.click()
    } else if (e.shiftKey && e.altKey && e.code === 'KeyF') {
      e.preventDefault()
      if (formatButton) formatButton.click()
      else toast('当前文件类型暂不支持格式化')
    } else if (e.altKey && e.key.toLowerCase() === 'z') {
      e.preventDefault()
      wrapButton.click()
    }
  }
  view.contentDOM.oncontextmenu = e => {
    if (e.shiftKey) return
    e.preventDefault()
    showMenu(host, view, e, parser && formatCommand)
  }

  function rememberScroll() {
    if (view.dom.clientHeight) session.scroll = view.scrollSnapshot()
  }
  return {
    rememberScroll,
    lock,
    format: parser && format,
    destroy() {
      rememberScroll()
      // 跳行框绑定旧视图。移除临时追加的扩展，保留各文件的选区、折叠与历史。
      session.state = view.state.update({ effects: [
        StateEffect.reconfigure.of(session.extensions), editing.reconfigure([]),
      ] }).state
      view.destroy()
    },
  }
}

function showMenu(host, view, event, format) {
  const { state } = view
  const mac = /Mac/.test(navigator.platform)
  const mod = mac ? '⌘' : 'Ctrl+'
  const items = [
    ['撤销', mod + 'Z', undo, !undoDepth(state)], ['重做', mod + 'Shift+Z', redo, !redoDepth(state)],
    ['剪切', mod + 'X', () => clipboard('X'), state.selection.main.empty],
    ['复制', mod + 'C', () => clipboard('C'), state.selection.main.empty],
    ['粘贴', mod + 'V', () => clipboard('V')], ['全选', mod + 'A', selectAll],
    ['查找', mod + 'F', openSearchPanel], ['替换', mac ? '⌥⌘F' : 'Ctrl+H', openReplace],
    ['跳转到行', 'Ctrl+G', gotoLine],
    ['切换行注释', mod + '/', toggleComment], ['增加缩进', mod + ']', indentMore], ['减少缩进', mod + '[', indentLess],
    ['全部折叠', '', foldAll], ['全部展开', '', unfoldAll],
  ]
  if (format) items.push(
    ['格式化文档', mac ? '⇧⌥F' : 'Shift+Alt+F', () => format(), state.readOnly],
    ['格式化选中代码', '', () => format(true), state.readOnly || state.selection.main.empty],
  )
  async function clipboard(key) {
    try {
      if (key === 'V') {
        const value = await navigator.clipboard.readText()
        if (value) view.dispatch(state.replaceSelection(value))
      } else {
        const selected = state.selection.ranges.map(r => state.sliceDoc(r.from, r.to)).join('\n')
        await navigator.clipboard.writeText(selected)
        if (key === 'X') view.dispatch(state.replaceSelection(''))
      }
    } catch {
      toast('请使用 ' + mod + key + ' 操作剪贴板')
    }
  }
  host.querySelector('.code-menu')?.remove()
  const menu = document.createElement('div')
  menu.className = 'code-menu'
  menu.popover = 'auto'
  menu.setAttribute('role', 'menu')
  menu.innerHTML = items.map(([name, key, , disabled], i) =>
    `${[2,6,9,12,14].includes(i) ? '<hr>' : ''}<button type="button" role="menuitem" data-index="${i}" ${disabled ? 'disabled' : ''}>${name}<span>${key}</span></button>`
  ).join('')
  menu.onclick = e => {
    const action = e.target.closest('button')
    if (!action) return
    menu.hidePopover()
    view.focus()
    items[action.dataset.index][2](view)
  }
  menu.onkeydown = e => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const buttons = [...menu.querySelectorAll('button:enabled')]
    const next = buttons.indexOf(document.activeElement) + (e.key === 'ArrowDown' ? 1 : -1)
    buttons[(next + buttons.length) % buttons.length].focus()
  }
  host.append(menu)
  menu.showPopover()
  menu.style.left = Math.min(event.clientX, innerWidth - menu.offsetWidth - 6) + 'px'
  menu.style.top = Math.min(event.clientY, innerHeight - menu.offsetHeight - 6) + 'px'
  menu.querySelector('button:enabled').focus()
}
