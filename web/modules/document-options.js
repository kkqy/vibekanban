import { option, request, state as S } from '../ui.js'

// 选择器与目录树只取元数据，正文在打开文档或执行读取节点时获取。
export async function documentChoices(projectId) {
  const base = 'projects/' + projectId + '/'
  const [documents, documentFolders] = await Promise.all([request(base + 'documents'), request(base + 'document-folders')])
  return { documents, documentFolders }
}

export function folderPaths(folders) {
  const byId = new Map(folders.map(f => [f.id, f]))
  const labels = new Map([['', '']])
  function visit(id) {
    if (labels.has(id)) return labels.get(id)
    const f = byId.get(id)
    if (!f) return ''
    const name = [visit(f.parentId), f.name].filter(Boolean).join(' / ')
    labels.set(id, name)
    return name
  }
  for (const f of folders) visit(f.id)
  return labels
}

// 移动时保持目录顺序，其他选择器按完整路径排列。仅重名时附上短编号。
function uniqueNames(entries) {
  const counts = new Map()
  for (const [, name] of entries) counts.set(name, (counts.get(name) || 0) + 1)
  return new Map(entries.map(([id, name]) => [id, id && counts.get(name) > 1 ? name + ' · ' + id.slice(0, 6) : name]))
}

export function moveOptions(entries, selected, suffix = '') {
  return [...uniqueNames(entries)].map(([id, name]) => option(id, name + suffix, selected)).join('')
}

function byName(a, b) {
  return a[1].localeCompare(b[1], 'zh-CN')
}

export function folderOptions(selected) {
  const names = folderPaths(S.documentFolders)
  names.delete('')
  const missing = selected && !names.has(selected) ? option(selected, '原目录已删除，请重新选择', selected, true) : ''
  return missing + moveOptions([['', '根目录'], ...[...names].sort(byName)], selected)
}

export function documentNames({ documents, documentFolders } = S) {
  const names = folderPaths(documentFolders)
  return uniqueNames(documents.map(d => [d.id, [names.get(d.folderId), d.title].filter(Boolean).join(' / ')]))
}

export function documentOptions(selected, choices) {
  return [...documentNames(choices)].sort(byName).map(([id, label]) => option(id, label, selected)).join('')
}
