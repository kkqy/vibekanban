import { esc } from './ui.js'
import MarkdownIt from './vendor/markdown.js'

const md = new MarkdownIt({ html: false, breaks: true })
export function markdown(value) {
  return `<div class="markdown">${md.render(String(value ?? ''))}</div>`
}

export function renderDiff(diff) {
  if (!diff) return '<p class="hint">没有差异</p>'
  const lines = diff.split('\n').map((line) => {
    const type = line.startsWith('+')
      ? 'plus'
      : line.startsWith('-')
        ? 'minus'
        : line.startsWith('@@')
          ? 'range'
          : ''
    return `<span class="${type}">${esc(line)}</span>`
  })
  return `<pre class="diff">${lines.join('\n')}</pre>`
}

// 以相同行为锚点，从两个文本的当前位置向后对齐，避免整段插入后行号错位。
export function comparison({ title, before = '', after = '', diff }) {
  if (diff === undefined && before !== after) {
    const a = before ? before.split('\n') : []
    const b = after ? after.split('\n') : []
    const index = new Map()
    for (let j = b.length - 1; j >= 0; j--) {
      if (!index.has(b[j])) index.set(b[j], [])
      index.get(b[j]).push(j)
    }
    const lines = []
    let j = 0
    for (const line of a) {
      const possible = index.get(line)
      while (possible?.length && possible.at(-1) < j) possible.pop()
      if (!possible?.length) {
        lines.push('- ' + line)
        continue
      }
      const match = possible.pop()
      while (j < match) lines.push('+ ' + b[j++])
      lines.push('  ' + b[j++])
    }
    while (j < b.length) lines.push('+ ' + b[j++])
    diff = lines.join('\n')
  }
  return `<div class="change-preview"><b>${esc(title || '变更对比')}</b>${renderDiff(diff)}</div>`
}

export function commandOutput({ code, stdout, stderr }) {
  return `<b>退出码 ${esc(code ?? '未启动')}</b>${stdout ? `<pre class="path">${esc(stdout)}</pre>` : ''}${stderr ? `<pre class="path warning">${esc(stderr)}</pre>` : ''}`
}
