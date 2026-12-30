import test from 'node:test'
import assert from 'node:assert/strict'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { dropPosition } = await import('../../web/modules/documents.js')
const { moveOptions, documentNames, folderOptions } = await import('../../web/modules/document-options.js')
const { bindMergedContent, mergeDraft } = await import('../../web/modules/documents-editor.js')

test('拖到文件夹中间移入目录，拖到两端按目标目录中的顺序插入', () => {
  const from = { kind: 'folder', id: 'f', parent: '' }
  const siblings = ['a', 'b'].map(id => ({ kind: 'folder', id, parent: 'p' }))
  const drop = (ratio, target = siblings[0]) => dropPosition(from, target, ratio, siblings)
  assert.deepEqual(drop(.1), { into: 'p', beforeId: 'a', mark: 'before' })
  assert.deepEqual(drop(.5), { into: 'a', mark: 'inside' })
  assert.deepEqual(drop(.9), { into: 'p', beforeId: 'b', mark: 'after' })
  assert.deepEqual(drop(.9, siblings[1]), { into: 'p', beforeId: '', mark: 'after' })
  assert.deepEqual(drop(.5, { kind: 'root' }), { into: '', mark: 'inside' })
  assert.equal(drop(.5, from), undefined)
  assert.deepEqual(dropPosition({ kind: 'doc', id: 'd' }, siblings[0], .05, []), { into: 'a', mark: 'inside' })
})

test('冲突时保留本地修改和另一方独立更新的字段，正文清空也算修改', () => {
  const base = { title: '计划', content: '原文' }
  const latest = { title: '修订版', content: '蓝图追加后的正文' }
  assert.deepEqual(mergeDraft(base, { ...base, title: '我的计划' }, latest),
    { title: '我的计划', content: latest.content })
  assert.deepEqual(mergeDraft(base, { ...base, content: '' }, latest),
    { title: latest.title, content: '' })
  const edited = { title: '本地标题', content: '本地正文' }
  assert.deepEqual(mergeDraft(base, edited, latest), edited)
})

test('合并保留正文首行空行和未改动的混合换行，修改后沿用原换行格式', () => {
  const field = {
    set value(text) { this.text = text.replace(/\r\n?/g, '\n') },
    get value() { return this.text },
  }
  const original = '\r\n第一段\n第二段\r'
  const read = bindMergedContent(field, original)
  assert.equal(field.value, '\n第一段\n第二段\n')
  assert.equal(read(), original)
  field.value = '\n改过的正文\n'
  assert.equal(read(), '\r\n改过的正文\r\n')
  field.value = ''
  assert.equal(read(), '')
})

test('移动时保留目录顺序和根目录选中项，重名路径和排序目标用短编号区分', () => {
  const entries = [['z123456', '文档 / 说明'], ['only', '其他'], ['a123456', '文档 / 说明']]
  const folders = moveOptions([['', '根目录'], ['root123', '根目录'], ...entries], '')
  assert.match(folders, /^<option value="" selected >根目录<\/option>.*根目录 · root12/)
  assert.match(folders, /文档 \/ 说明 · z12345.*>其他<.*文档 \/ 说明 · a12345/)
  const peers = moveOptions(entries, '', ' 之前')
  assert.match(peers, /z12345 之前.*>其他 之前<.*a12345 之前/)
})

test('复制操作按目录区分同名文档，失效的目录不会自动改为根目录', () => {
  const names = documentNames({
    documentFolders: [{ id: 'f', name: '设计', parentId: '' }],
    documents: [{ id: 'a', title: '初稿', folderId: 'f' }, { id: 'b', title: '初稿', folderId: '' }],
  })
  assert.equal(names.get('a'), '设计 / 初稿')
  assert.equal(names.get('b'), '初稿')
  assert.match(folderOptions('old'), /value="old" selected disabled>原目录已删除/)
})
