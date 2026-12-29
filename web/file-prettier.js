import { formatWithCursor } from './vendor/prettier/standalone.js'

const plugins = {
  babel: ['babel', 'estree'],
  typescript: ['typescript', 'estree'],
  'json-stringify': ['babel', 'estree'],
  html: ['html', 'postcss', 'babel', 'estree'],
  css: ['postcss'],
  markdown: ['markdown', 'yaml'],
  yaml: ['yaml'],
}

export async function formatWithPrettier({ source, parser, cursorOffset, unit, bounds }) {
  const names = [...plugins[parser]]
  if (parser === 'markdown' && /^ {0,3}(?:```|~~~)/m.test(source))
    names.push('html', 'postcss', 'babel', 'estree', 'typescript')
  const loaded = await Promise.all(names.map(name => import(`./vendor/prettier/${name}.js`)))
  const options = {
    parser, ...bounds, plugins: loaded.map(plugin => plugin.default),
    useTabs: unit === '\t', tabWidth: unit === '\t' ? 4 : unit.length,
  }
  const start = await formatWithCursor(source, { ...options, cursorOffset: bounds?.rangeStart ?? cursorOffset })
  // 清空纯空白文档后，Prettier 用 -1 表示没有可跟踪的字符。
  if (!bounds) return { formatted: start.formatted, cursor: Math.max(0, start.cursorOffset) }
  // Prettier 可能扩大到整条语句。映射两个边界，只取原选区对应的结果。
  const end = await formatWithCursor(source, { ...options, cursorOffset: bounds.rangeEnd })
  return { formatted: start.formatted.slice(start.cursorOffset, end.cursorOffset).trim() }
}
