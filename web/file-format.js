import { post } from './ui.js'
import { indentUnit, isolateHistory, syntaxTree } from './vendor/editor/index.js'

const parsers = {
  HTML: 'html', CSS: 'css', JavaScript: 'babel', JSX: 'babel',
  TypeScript: 'typescript', TSX: 'typescript', JSON: 'json-stringify',
  Markdown: 'markdown', YAML: 'yaml', Go: 'go',
}

export function fileFormatter(file, name) {
  // JSON Lines 每行都是独立文档，不能按单个 JSON 对象重排。
  if (!/\.jsonl$/i.test(file)) return parsers[name]
}

let worker
async function runFormatter(input) {
  if (input.parser === 'go') {
    const { text } = await post('format/go', { text: input.source })
    const cursor = input.cursorOffset === input.source.length ? text.length : Math.min(input.cursorOffset, text.length)
    return { formatted: text, cursor }
  }
  worker ??= new Worker(new URL('./file-format-worker.js', import.meta.url), { type: 'module' })
  return new Promise((resolve, reject) => {
    const { port1, port2 } = new MessageChannel()
    const fail = () => reject(new Error('格式化工具加载失败'))
    worker.addEventListener('error', fail, { once: true })
    port1.onmessage = ({ data }) => {
      worker.removeEventListener('error', fail)
      port1.close()
      if (data.error) reject(new Error(data.error))
      else resolve(data)
    }
    worker.postMessage(input, [port2])
  })
}

// HTML 里的脚本和样式需要交给对应的语言处理，整段标签仍按 HTML 处理。
function selectedLanguage(state, parser, start, end) {
  if (parser === 'html') {
    const embedded = { Script: 'babel', StyleSheet: 'css', Styles: 'css', SingleExpression: 'json-stringify' }
    for (let node = syntaxTree(state).resolveInner(start, 1); node; node = node.parent) {
      if (node.to >= end && embedded[node.name])
        return { parser: embedded[node.name], from: node.from, to: node.to }
    }
  }
  return { parser, from: 0, to: state.doc.length }
}

export async function formattingEdit(state, parser, selected, run = runFormatter) {
  const { doc } = state
  const range = state.selection.main
  const from = selected ? range.from : 0
  const to = selected ? range.to : doc.length
  const original = doc.sliceString(from, to)
  let source = original, before = '', after = '', indent = '', bounds
  if (selected) {
    if (!original.trim()) return
    before = original.match(/^\s*/)[0]
    after = original.match(/\s*$/)[0]
    const start = from + before.length, end = to - after.length
    const language = selectedLanguage(state, parser, start, end)
    parser = language.parser
    if (['babel', 'typescript', 'json-stringify'].includes(parser)) {
      // 保留语句上下文，避免把参数、对象或表达式误当成独立语句。
      source = doc.sliceString(language.from, language.to)
      bounds = { rangeStart: start - language.from, rangeEnd: end - language.from }
    } else {
      // 不支持范围格式化的语言按片段整理，再补回外层缩进。
      indent = doc.lineAt(start).text.match(/^[ \t]*/)[0]
      source = original.trim()
      if (indent) source = source.replaceAll('\n' + indent, '\n')
    }
  }
  const { formatted, cursor } = await run({
    source, parser, bounds, unit: state.facet(indentUnit), cursorOffset: selected ? -1 : range.head,
  })
  let insert = formatted
  if (selected) {
    let code = formatted.trimEnd()
    if (parser === 'css' && code.endsWith(';') && doc.sliceString(to, to + 1) === ';') code = code.slice(0, -1)
    insert = before + code.replace(/\n(?=.)/g, '\n' + indent) + after
  }
  if (insert === original) return
  const end = from + insert.length
  const selection = selected
    ? (range.anchor === from ? { anchor: from, head: end } : { anchor: end, head: from })
    : { anchor: cursor }
  return { changes: { from, to, insert }, selection, annotations: isolateHistory.of('full') }
}
