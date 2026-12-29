import { $, state as S, esc, option, projectPath, request, showModal, taskEvents, documentEvents, targetNames } from './ui.js'
import { icon } from './icons.js'
import { typeName, summary, hasSession, builtinShapes } from './fields.js'
import { nodeIcon } from './blueprint/cards.js'
import { properties } from './blueprint/document.js'
import { comparisons, mathNames } from './blueprint/options.js'

const categoryNames = {
  event: '事件', action: '动作', function: '函数', variable: '变量', constant: '常量', composite: '组合',
}

const compact = text => text.toLowerCase().replace(/\s+/g, '')

// 用当前画布补全动态名称和引脚，不把输入值、任务内容或执行结果写进搜索文本。
export function nodeIndex(entries, { catalog = S.catalog, variables = [], nodes = [], current } = {}) {
  const aliases = {
    'event.task': [...Object.values(taskEvents), ...Object.keys(taskEvents)],
    'event.document': [...Object.values(documentEvents), ...Object.keys(documentEvents)],
    'event.operation': catalog.operations.map(o => o.name),
    'operation.emit': catalog.operations.map(o => '触发' + targetNames[o.target] + '操作 ' + o.name),
    'project.command': (S.project?.commands || []).map(c => c.name),
    'agent.profile': S.profiles.map(p => p.name),
    math: Object.values(mathNames),
    compare: Object.values(comparisons),
    'variable.get': [], 'variable.set': [], field: [], constant: [], 'struct.make': [],
  }
  for (const v of variables) {
    aliases['variable.get'].push('读取' + v.name)
    aliases['variable.set'].push('设置' + v.name, ...properties(v.type, true, catalog).map(f => '设置' + v.name + '.' + f.name))
    aliases.field.push(...properties(v.type, false, catalog).map(f => '读取' + v.name + '.' + f.name))
  }
  const types = ['text', 'int', 'decimal', 'bool']
  for (const t of [...S.builtins, ...catalog.types]) {
    const type = builtinShapes.includes(t.id) ? t.id : t.kind + ':' + t.id
    types.push(type)
    if (t.kind === 'struct') {
      if (type !== 'task' && type !== 'document') aliases['struct.make'].push('构造' + typeName(type, catalog))
      aliases.field.push(...properties(type, false, catalog).map(f => typeName(type, catalog) + '.' + f.name))
    }
  }
  for (const t of types) {
    if (!hasSession(t, catalog)) aliases.constant.push(typeName(t, catalog) + '常量', typeName(t, catalog) + '数组常量')
  }
  for (const node of nodes) (aliases[node.kind] ||= []).push(node.name)
  return entries.map(entry => {
    const { kind, name, keywords, group, summary, usage, example, notes = [] } = entry
    const node = current?.kind === kind ? current : null
    const ports = node?.ports || entry.ports
    const names = [name, kind, ...new Set([...(aliases[kind] || []), ...keywords])]
    const keys = names.map(compact)
    const pins = ports.flatMap(p => [p.name, p.id, p.type, typeName(p.type, catalog)]).join(' ').toLowerCase()
    const text = [group, categoryNames[entry.category], ...keys, pins, summary, ...usage, example, ...notes]
    return { ...entry, node, ports, names, keys, pins, search: text.join(' ').toLowerCase() }
  })
}

export function findNodes(index, query, group = '') {
  const terms = query.toLowerCase().trim().split(/\s+/)
  const q = terms.join('')
  const matches = index.filter(e => (!group || e.group === group) && terms.every(t => e.search.includes(t)))
  if (!q) return matches
  // 优先展示名称、标识和别名命中，再列出正文中提到该词的节点。
  const rank = ({ keys, pins }) => {
    if (keys[0] === q || keys[1] === q) return 0
    if (keys.includes(q)) return 1
    if (keys.some(n => n.includes(q))) return 2
    if (terms.every(t => keys.some(n => n.includes(t)))) return 3
    if (pins.includes(q)) return 4
    return 5
  }
  return matches.sort((a, b) => rank(a) - rank(b))
}

function symbol(entry) {
  return `<span class="guide-symbol" data-category="${entry.category}" aria-hidden="true">${nodeIcon(entry.kind)}</span>`
}

function unconnected(entry, p, catalog) {
  if (hasSession(p.type, catalog)) return '需连线'
  if (entry.node?.config?.inputSchema?.required?.includes(p.id) && p.rule?.optional) return '必填'
  if (p.rule?.optional && entry.kind === 'agent.call' && ['model', 'mcpIds', 'skillIds'].includes(p.id))
    return '继承代理'
  if (p.rule?.default === undefined) return '无默认值'
  if (entry.node?.inputs?.[p.id]) return '已设默认值'
  return p.rule.default === '\n' ? '换行符' : summary(p.type, p.rule.default, catalog)
}

function ports(entry, catalog) {
  if (!entry.ports.length) return entry.node ? '<p class="guide-current">当前组合没有对外可见的引脚。</p>' : ''
  const lines = [], tables = []
  for (const side of ['in', 'out']) {
    const input = side === 'in'
    const pins = entry.ports.filter(p => p.direction === side)
    const exec = pins.filter(p => p.kind === 'exec')
    if (exec.length) lines.push(`<div><dt>执行${input ? '入口' : '出口'}</dt><dd>${exec.map(p =>
      `<span>${esc(p.name)}</span>`).join('')}</dd></div>`)
    const data = pins.filter(p => p.kind === 'data')
    if (data.length) tables.push(`<table aria-label="数据${input ? '输入' : '输出'}">
      <thead><tr><th scope="col">数据${input ? '输入' : '输出'}</th><th scope="col">类型</th>${input ? '<th scope="col">未连线时</th>' : ''}</tr></thead>
      <tbody>${data.map(p => `<tr><th scope="row">${esc(p.name)}</th><td>${esc(typeName(p.type, catalog))}</td>${input ? `<td>${esc(unconnected(entry, p, catalog))}</td>` : ''}</tr>`).join('')}</tbody>
    </table>`)
  }
  return `<section class="guide-ports"><h4>${entry.node ? '当前节点引脚' : '示例引脚'}</h4>
    ${lines.length ? `<dl>${lines.join('')}</dl>` : ''}${tables.join('')}</section>`
}

export function article(entry, index, catalog) {
  const { node, name, kind, category, group, summary, usage, example, notes, related } = entry
  return `<header>${symbol(entry)}<div>
    <div class="guide-meta">${esc(group)} · ${categoryNames[category]}<code>${esc(kind)}</code></div>
    <h3 tabindex="-1">${esc(name)}</h3></div></header>
    ${node && node.name !== name ? `<p class="guide-current">画布中的「${esc(node.name)}」</p>` : ''}
    <p class="guide-summary">${esc(summary)}</p>
    <section><h4>用法</h4><ul>${usage.map(line => `<li>${esc(line)}</li>`).join('')}</ul></section>
    <section class="guide-example"><h4>示例</h4><p>${esc(example)}</p></section>
    ${ports(entry, catalog)}
    ${notes?.length ? `<section><h4>注意事项</h4><ul>${notes.map(line => `<li>${esc(line)}</li>`).join('')}</ul></section>` : ''}
    <section><h4>相关节点</h4><div class="guide-related">${related.map(k =>
      `<button class="btn compact" data-related="${esc(k)}">${esc(index.find(e => e.kind === k).name)}${icon('right', 13)}</button>`
    ).join('')}</div></section>`
}

let entries
export async function showNodeHelp(editor, id) {
  // 管理页和文件页平时不读取项目目录。历史画布沿用当时的类型与操作。
  const [topics, catalog] = await Promise.all([
    entries || request('nodes/help'),
    editor?.catalog || (S.project && !S.catalogLoaded ? request(projectPath('catalog')) : S.catalog),
  ])
  entries = topics
  const current = editor?.view.nodes.get(id)
  const index = nodeIndex(topics, {
    catalog, current, variables: editor?.g.variables, nodes: editor?.view.nodes.values(),
  })
  const groups = [...new Set(index.map(e => e.group))]
  showModal(
    `${icon('book', 20)}帮助<span>蓝图节点手册</span>`,
    `<div class="node-guide">
      <div class="guide-browser">
        <search>
          <label class="search">${icon('search', 16)}<input type="search" aria-label="搜索节点" placeholder="搜索名称、引脚或用途" autofocus></label>
          <div><select aria-label="节点分类">${option('', '全部分类')}${groups.map(g => option(g, g)).join('')}</select>
          <span role="status"></span></div>
        </search>
        <nav aria-label="节点目录"></nav>
      </div>
      <div class="guide-reader">
        <button class="text-btn guide-back">${icon('left', 15)}<span>返回目录</span></button>
        <div class="guide-empty" hidden>${icon('search', 30)}<h3>没有匹配的节点</h3>
          <p>换个关键词，或在全部分类中查找。</p><button class="btn compact">清除筛选</button></div>
        <article></article>
      </div>
    </div>`,
    'node-help'
  )
  const box = $('.node-guide')
  const input = box.querySelector('input')
  const filter = box.querySelector('select')
  const list = box.querySelector('nav')
  const detail = box.querySelector('article')
  const back = box.querySelector('.guide-back')
  const trail = []
  let selected

  function display(entry, open = false) {
    selected = entry
    box.classList.toggle('reading', open)
    box.classList.toggle('has-previous', trail.length > 0)
    back.querySelector('span').textContent = trail.length ? '返回「' + trail.at(-1).name + '」' : '返回目录'
    list.querySelector('[aria-current]')?.removeAttribute('aria-current')
    detail.innerHTML = entry ? article(entry, index, catalog) : ''
    detail.parentElement.scrollTop = 0
    if (!entry) return
    const active = list.querySelector(`[data-topic="${entry.kind}"]`)
    active?.setAttribute('aria-current', 'true')
    if (open) {
      active?.scrollIntoView({ block: 'nearest' })
      detail.querySelector('h3').focus({ preventScroll: true })
    }
  }

  function search(initial) {
    const query = compact(input.value)
    const matches = findNodes(index, input.value, filter.value)
    box.querySelector('[role=status]').textContent = matches.length + ' 个节点'
    box.querySelector('.guide-empty').hidden = !!matches.length
    list.hidden = !matches.length
    let group = ''
    list.innerHTML = matches.map(e => {
      const heading = !query && !filter.value && group !== e.group ? `<h3>${esc(e.group)}</h3>` : ''
      group = e.group
      const match = query && !e.keys[0].includes(query) && e.names[e.keys.findIndex(n => n.includes(query))]
      return `${heading}<button data-topic="${esc(e.kind)}">${symbol(e)}
        <span>${esc(e.name)}${query ? `<small>${esc(match || group)}</small>` : ''}</span></button>`
    }).join('')
    list.scrollTop = 0
    trail.length = 0
    const preselected = initial && matches.find(e => e.kind === initial)
    display(preselected || matches[0], !!preselected)
  }

  input.oninput = filter.onchange = () => search()
  input.onkeydown = e => {
    if (e.isComposing) return
    if (e.key === 'Enter' && selected) display(selected, true)
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      list.querySelector('button')?.focus()
    }
  }
  list.onclick = e => {
    const item = e.target.closest('[data-topic]')
    if (!item) return
    trail.length = 0
    display(index.find(t => t.kind === item.dataset.topic), true)
  }
  list.onkeydown = e => {
    if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return
    e.preventDefault()
    const buttons = [...list.querySelectorAll('button')]
    const next = buttons.indexOf(e.target) + (e.key === 'ArrowUp' ? -1 : 1)
    if (next < 0) input.focus()
    else buttons[next]?.focus()
  }
  detail.onclick = e => {
    const item = e.target.closest('[data-related]')
    if (!item) return
    trail.push(selected)
    display(index.find(t => t.kind === item.dataset.related), true)
  }
  back.onclick = () => {
    if (trail.length) display(trail.pop(), true)
    else {
      box.classList.remove('reading')
      list.querySelector('[aria-current]').focus()
    }
  }
  box.querySelector('.guide-empty button').onclick = () => {
    input.value = filter.value = ''
    search()
    input.focus()
  }
  search(current?.kind)
  if (!current) input.focus()
}
