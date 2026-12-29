import test from 'node:test'
import assert from 'node:assert/strict'
import { Text } from '../../web/vendor/editor/index.js'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { websiteRoot, websitePage, websiteDrafts, websitePath } = await import('../../web/file-preview.js')

test('不同站点按完整目录名取最近的根，带空格和井号的页面路径仍可引用上级资源', () => {
  const roots = new Set(['docs/demo', 'docs', 'shop'])
  const page = 'docs/demo/页面/订单 #1.htm'
  const root = websiteRoot(page, roots)
  assert.equal(root, 'docs/demo')
  assert.equal(websiteRoot('docs/demo-old/index.html', roots), 'docs')
  assert.equal(websiteRoot('shopping/index.html', roots), '')
  const url = new URL(websitePath(page, root), 'http://preview.localhost:8080')
  const frame = new URL('/.vk-frame#' + url.pathname, url.origin)
  assert.equal(new URL(frame.hash.slice(1), frame.origin).href, url.href)
  assert.equal(url.hash, '')
  assert.equal(decodeURIComponent(url.pathname), '/页面/订单 #1.htm')
  assert.equal(new URL('../css/layout.css', url).pathname, '/css/layout.css')
})

test('将已经打开的子目录设为单独站点后，两个站点都能找到对应的网页', () => {
  const roots = new Set()
  const pages = ['docs/demo/index.htm', 'index.html']
  assert.equal(websitePage('css/shop.css', roots, pages), pages[0])
  roots.add('docs/demo')
  assert.equal(websitePage('css/shop.css', roots, pages), 'index.html')
  assert.equal(websitePage('docs/demo/js/main.mjs', roots, pages), 'docs/demo/index.htm')
  assert.equal(websitePage('docs/demo/data.json', roots, pages), 'docs/demo/index.htm')
  assert.equal(websitePage('notes.md', roots, pages), undefined)
})

test('站点草稿以根目录为基准，保留清空的内容并排除同名前缀的其他目录', () => {
  const drafts = new Map([
    ['docs/demo/index.htm', Text.of(['未保存', '第二行'])],
    ['docs/demo/js/entry.mjs', Text.empty],
    ['docs/demo/css/theme.css', 'body{}'],
    ['docs/demo-old/config.json', '[]'],
    ['docs/notes.txt', '其他内容'],
  ])
  assert.deepEqual(websiteDrafts(drafts, 'docs/demo'), {
    'index.htm': '未保存\n第二行',
    'js/entry.mjs': '',
    'css/theme.css': 'body{}',
  })
})
