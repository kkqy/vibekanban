import test from 'node:test'
import assert from 'node:assert/strict'
import { readAppearance, selectAppearance, themeFor, appearancePanel } from '../../web/appearance.js'

const saved = new Map()
Object.defineProperty(globalThis, 'localStorage', {
  value: { getItem: key => saved.get(key) ?? null, setItem: (key, value) => saved.set(key, value) },
  configurable: true,
})

test('旧版偏好沿用于侧栏工作台，切换布局保留单独选择的蓝图', () => {
  saved.clear()
  saved.set('vk-view', 'list')
  saved.set('vk-theme', 'dark')
  const state = readAppearance()
  assert.deepEqual(state, { style: 'a', view: 'list', blueprintStyle: 'original' })
  assert.equal(themeFor(state.style), 'dark')
  selectAppearance(state, 'blueprint', 'd')
  selectAppearance(state, 'style', 'e')
  assert.equal(themeFor(state.style), 'light')
  assert.deepEqual(readAppearance(), { style: 'e', view: 'board', blueprintStyle: 'd' })
  selectAppearance(state, 'blueprint', 'original')
  assert.equal(readAppearance().style, 'e')
  selectAppearance(state, 'style', 'a')
  assert.equal(state.view, 'list')
})

test('外观仅在蓝图组提供原版，两组各标出一个当前选择', () => {
  const panel = appearancePanel({ style: 'b', blueprintStyle: 'original' })
  const [layouts, graphs] = panel.split('id="blueprint-title"')
  assert.equal(layouts.match(/data-kind="style"/g).length, 5)
  assert.equal(graphs.match(/data-kind="blueprint"/g).length, 6)
  assert.doesNotMatch(layouts, /原版/)
  for (const [html, name] of [[layouts, '开发控制台'], [graphs, '原版']]) {
    assert.deepEqual([...html.matchAll(/aria-pressed="true" aria-label="([^"]+)"/g)].map(m => m[1]), [name])
  }
})
