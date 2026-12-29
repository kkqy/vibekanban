export const compact = text => text.toLowerCase().replace(/\s+/g, '')

export function findNodes(index, query, group = '') {
  const terms = query.toLowerCase().trim().split(/\s+/)
  const q = terms.join('')
  const matches = index.filter(e => (!group || e.group === group) && terms.every(t => e.search.includes(t)))
  if (!q) return matches
  // 优先展示名称、标识和别名命中，再列出正文中提到该词的节点。
  const rank = ({ keys, pins, pin }) => {
    if (keys[0] === q || keys[1] === q || pin === q) return 0
    if (pin && q.includes(pin) && keys.includes(q)) return 0
    if (keys.includes(q)) return 1
    if (keys.some(n => n.includes(q))) return 2
    if (terms.every(t => keys.some(n => n.includes(t)))) return 3
    if (pins.includes(q)) return 4
    return 5
  }
  return matches.sort((a, b) => rank(a) - rank(b))
}
