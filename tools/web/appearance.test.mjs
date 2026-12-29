import test from 'node:test'
import assert from 'node:assert/strict'
import { readAppearance, selectAppearance, themeFor, appearancePanel } from '../../web/appearance.js'

test('旧版偏好沿用于侧栏工作台，切换布局保留独立的蓝图风格和编辑器配色', t => {
  const saved = new Map()
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  Object.defineProperty(globalThis, 'localStorage', {
    value: { getItem: key => saved.get(key) ?? null, setItem: (key, value) => saved.set(key, value) },
    configurable: true,
  })
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'localStorage', previous)
    else delete globalThis.localStorage
  })
  saved.set('vk-view', 'list')
  saved.set('vk-theme', 'dark')
  const state = readAppearance()
  assert.deepEqual(state, { style: 'a', view: 'list', blueprintStyle: 'original', editorTheme: 'follow', formatOnSave: false })
  assert.equal(themeFor(state.style), 'dark')
  selectAppearance(state, 'blueprint', 'd')
  selectAppearance(state, 'editor', 'one-dark')
  selectAppearance(state, 'formatOnSave', true)
  selectAppearance(state, 'style', 'e')
  assert.equal(themeFor(state.style), 'light')
  assert.deepEqual(readAppearance(), { style: 'e', view: 'board', blueprintStyle: 'd', editorTheme: 'one-dark', formatOnSave: true })
  assert.match(appearancePanel(readAppearance()), /id="format-on-save" type="checkbox" checked/)
  selectAppearance(state, 'formatOnSave', false)
  assert.equal(readAppearance().formatOnSave, false)
  selectAppearance(state, 'blueprint', 'original')
  assert.equal(readAppearance().style, 'e')
  selectAppearance(state, 'style', 'a')
  assert.equal(state.view, 'list')
  assert.equal(readAppearance().editorTheme, 'one-dark')
})

test('外观仅在蓝图组提供原版，三组各标出一个当前选择', () => {
  const panel = appearancePanel({ style: 'b', blueprintStyle: 'original', editorTheme: 'github-light' })
  const [layouts, graphs, editors] = panel.split(/id="(?:blueprint|editor)-title"/)
  assert.equal(layouts.match(/data-kind="style"/g).length, 5)
  assert.equal(graphs.match(/data-kind="blueprint"/g).length, 6)
  assert.equal(editors.match(/data-kind="editor"/g).length, 6)
  assert.doesNotMatch(layouts, /原版/)
  for (const [html, name] of [[layouts, '开发控制台'], [graphs, '原版'], [editors, 'GitHub Light']]) {
    assert.deepEqual([...html.matchAll(/aria-pressed="true" aria-label="([^"]+)"/g)].map(m => m[1]), [name])
  }
})
