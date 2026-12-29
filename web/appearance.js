import { icon } from './icons.js'

export const styles = {
  a: ['侧栏工作台', '在项目下展开功能'],
  b: ['开发控制台', '用页签切换最近的工作'],
  c: ['横向清单', '按行对齐任务和说明'],
  d: ['项目页签', '上排选项目，下排选功能'],
  e: ['双栏收件箱', '对照队列和任务详情'],
}
export const blueprints = {
  original: '原版',
  ...Object.fromEntries(Object.entries(styles).map(([key, [name]]) => [key, name])),
}
export const editorThemes = {
  follow: '跟随界面',
  'github-light': 'GitHub Light',
  'github-dark': 'GitHub Dark',
  'one-dark': 'One Dark',
  dracula: 'Dracula',
  solarized: 'Solarized',
}

export const viewKey = style => style === 'a' ? 'vk-view' : 'vk-view-' + style
const viewFor = style => localStorage.getItem(viewKey(style)) || 'board'

export function readAppearance() {
  const layout = localStorage.getItem('vk-style')
  const style = Object.hasOwn(styles,layout) ? layout : 'a'
  const blueprintStyle = localStorage.getItem('vk-blueprint-style')
  const editorTheme = localStorage.getItem('vk-editor-theme')
  return {
    style,
    view: viewFor(style),
    blueprintStyle: Object.hasOwn(blueprints, blueprintStyle) ? blueprintStyle : 'original',
    editorTheme: Object.hasOwn(editorThemes, editorTheme) ? editorTheme : 'follow',
    formatOnSave: localStorage.getItem('vk-editor-format-on-save') === 'true',
  }
}

export function selectAppearance(state, kind, value) {
  if (kind === 'style') {
    localStorage.setItem('vk-style', value)
    state.style = value
    state.view = viewFor(value)
    state.archived = false
  } else if (kind === 'editor') {
    localStorage.setItem('vk-editor-theme', value)
    state.editorTheme = value
  } else if (kind === 'formatOnSave') {
    localStorage.setItem('vk-editor-format-on-save', String(value))
    state.formatOnSave = value
  } else {
    localStorage.setItem('vk-blueprint-style', value)
    state.blueprintStyle = value
  }
}

// 每套布局单独记忆明暗偏好。工作台沿用已有的浏览器设置。
export const themeKey = style => style === 'a' ? 'vk-theme' : 'vk-theme-' + style
export const themeFor = style => localStorage.getItem(themeKey(style)) || (style === 'b' ? 'dark' : 'light')

// 缩略图固定显示各风格的初始配色，选择其他方案时不跟随变色。
function layoutPreview(style) {
  const bar = (x, y, w, h, fill = 'var(--thumb-line)', r = 2) =>
    `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}" fill="${fill}"/>`
  const accent = 'var(--thumb-accent)'
  const paper = 'var(--thumb-paper)'
  const muted = 'var(--thumb-muted)'
  const tabs = (x, y) => bar(x, y, 27, 6, accent) + bar(x+32, y+1, 21, 4, muted) + bar(x+58, y+1, 19, 4, muted)
  const rows = (n, draw) => Array.from({length:n}, (_, i) => draw(i)).join('')
  const lanes = (x, y, w, h) => rows(3, i => {
    const a = x + i * (w + 4)
    return bar(a, y, w, 4, i === 1 ? accent : muted) +
      rows(i === 2 ? 1 : 2, j => bar(a, y+8+j*(h+4), w, h, paper) + bar(a+4, y+12+j*(h+4), w*(j ? .52 : .7), 2.5, muted))
  })
  let content
  if (style === 'a') {
    content = bar(0,0,42,94,paper,0) + bar(6,7,24,5,muted) + bar(5,20,31,8,accent) +
      rows(4,i => bar(13,34+i*9,i%2 ? 16 : 20,3)) + bar(50,10,38,6,muted) + bar(141,9,29,8,accent) + lanes(50,26,37,22)
  } else if (style === 'b') {
    content = bar(0,0,180,16,paper,0) + tabs(9,5) + bar(0,16,17,78,paper,0) +
      rows(5,i => bar(5,24+13*i,6,6,i ? muted : accent)) + lanes(25,23,46,13) + bar(25,72,146,16,paper) +
      bar(31,76,67,2.5,accent) + bar(31,82,98,2.5,muted)
  } else if (style === 'c') {
    content = tabs(9,6) + bar(9,16,162,1,muted) + bar(9,22,64,4,muted) +
      rows(5,i => bar(9,32+i*12,162,1) + bar(9,37+i*12,20,3,i%2 ? muted : accent) +
        bar(39,37+i*12,44,3,muted) + bar(91,37+i*12,i%2 ? 36 : 50,3) + bar(153,37+i*12,18,3,muted))
  } else if (style === 'd') {
    content = bar(0,0,180,32,paper,0) + tabs(9,5) + bar(9,16,162,1) + tabs(9,21) +
      bar(9,39,161,4) + bar(9,39,96,4,accent) + lanes(9,50,51,13)
  } else {
    content = bar(0,0,31,94,paper,0) + bar(4,8,23,7,accent) + bar(5,21,20,3,muted) + bar(5,31,17,3,muted) +
      tabs(39,7) + rows(5,i=>bar(38,21+i*14,48,11,i === 1 ? accent : paper)) +
      bar(93,21,79,67,paper,4) + bar(100,29,41,5,muted) + bar(100,41,65,3) +
      bar(100,48,50,3) + bar(100,59,65,20) + bar(137,68,22,7,accent)
  }
  return `<svg class="layout-preview thumb-${style}" viewBox="0 0 180 94" aria-hidden="true">${content}</svg>`
}

function blueprintPreview(key) {
  return `<span class="blueprint-preview" data-blueprint="${key}" aria-hidden="true">
    <svg viewBox="0 0 156 76">
      <g fill="none" stroke="var(--bp-exec)" stroke-width="1.8">
        <path d="M83 19 C98 19 100 10 114 10 M83 27 C101 27 100 33 114 33 M83 35 C102 35 97 57 114 57"/>
        <path d="M83 53 C101 53 96 67 114 67" stroke="var(--bp-data)"/>
      </g>
      <g fill="var(--bp-face)" stroke="var(--bp-cap)" stroke-width="1.5">
        <rect x="12" y="11" width="71" height="54" rx="5"/>
        <rect x="114" y="5" width="30" height="12" rx="3"/>
        <rect x="114" y="27" width="30" height="12" rx="3"/>
        <rect x="114" y="51" width="30" height="21" rx="3"/>
      </g>
      <path fill="var(--bp-cap)" d="M12 16Q12 11 17 11H78Q83 11 83 16V42H12Z"/>
      <g fill="var(--bp-ink)"><rect x="20" y="23" width="9" height="8" rx="2"/><rect x="34" y="24" width="26" height="4" rx="2"/></g>
      <path stroke="var(--bp-exec)" stroke-width="3" d="M79 19h6M79 27h6M79 35h6"/>
      <g fill="var(--bp-data)"><circle cx="12" cy="53" r="2.7"/><circle cx="83" cy="53" r="2.7"/>
        <rect x="20" y="51" width="23" height="3.5" rx="1.5"/></g>
    </svg>
  </span>`
}

function editorPreview(key) {
  return `<span class="editor-preview" data-editor-theme="${key}" aria-hidden="true">
    <span><span class="tok-keyword">const</span> <span class="tok-definition">n</span> = <span class="tok-number">3</span></span>
    <span><span class="tok-keyword">if</span> (n &gt; <span class="tok-number">0</span>) {</span>
    <span>  <span class="tok-propertyName">log</span>(<span class="tok-string">"OK"</span>)</span>
    <span>}</span>
  </span>`
}

export function appearancePanel(state) {
  const choices = (kind, current, items) => Object.entries(items).map(([key, value]) => {
    const layout = kind === 'style'
    const name = layout ? value[0] : value
    return `<button type="button" class="appearance-option" data-do="appearance" data-kind="${kind}" data-value="${key}"
      aria-pressed="${key === current}" aria-label="${name}">
      ${layout ? layoutPreview(key) : kind === 'editor' ? editorPreview(key) : blueprintPreview(key)}
      <span class="appearance-name"><strong>${name}</strong>${icon('check',16)}</span>
      ${layout ? `<small>${value[1]}</small>` : ''}
    </button>`
  }).join('')
  return `<section class="appearance-panel panel" aria-label="外观">
    <div class="appearance-title"><h2 id="layout-title">界面风格</h2><small>选择后立即生效，仅保存在当前浏览器。</small></div>
    <div class="layout-options" role="group" aria-labelledby="layout-title">${choices('style',state.style,styles)}</div>
    <div class="appearance-title"><h2 id="blueprint-title">蓝图风格</h2><small>独立应用于蓝图编辑和执行回放。</small></div>
    <div class="blueprint-options" role="group" aria-labelledby="blueprint-title">${choices('blueprint',state.blueprintStyle,blueprints)}</div>
    <div class="appearance-title"><h2 id="editor-title">编辑器配色</h2><small>用于项目文件的源码和分栏编辑。</small>
      <label class="check-line format-on-save"><input id="format-on-save" type="checkbox" ${state.formatOnSave ? 'checked' : ''}>保存时自动格式化</label>
    </div>
    <div class="editor-options" role="group" aria-labelledby="editor-title">${choices('editor',state.editorTheme,editorThemes)}</div>
  </section>`
}
