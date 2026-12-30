import { icon } from './icons.js'
import { moduleRoute } from './modules.js'
import { $, state as S, moduleEnabled, esc, iconButton, button, actionLink, showModal } from './ui.js'

function projectLinks() {
  const pages = S.modulePages.filter(p => p.scope === 'project').map(p => [p.path, p.name, p.icon])
  return [
    ['board','任务看板','board'], ...pages, ['files','项目文件','folder'], ['blueprints','蓝图','network'],
    ['requests','待处理','inbox'], ['history','执行记录','history'],
  ]
}
function systemLinks() {
  return [...S.modulePages.filter(p => !p.scope).map(p => [p.path, p.name, p.icon]), ['settings','系统设置','settings']]
}
const recent = new Map()
let lastNavigation

function projectMark(project, index) {
  return `<span class="project-mark" aria-hidden="true" data-color="${index % 4}">${esc([...project.name][0])}</span>`
}

function projectButton(project) {
  const name = esc(project.name)
  return `<button type="button" class="workspace-id" title="${name}" aria-label="${name}" aria-pressed="${project.id === S.project.id}"
    data-do="open-project" data-id="${esc(project.id)}">${projectMark(project,S.projects.indexOf(project))}<strong>${name}</strong></button>`
}

export function navigation(online) {
  const features = projectLinks()
  const system = systemLinks()
  const active = ({
    task:'board', blueprint:'blueprints', operations:'blueprints', types:'blueprints',
    run:'history', event:'history', monitor:'history', calls:'history', artifacts:'history',
  })[S.page] || moduleRoute(S.page)
  const style = S.style
  const folded = style === 'a' && localStorage.getItem('vk-sidebar-compact') === 'true'
  const panel = $('#app-navigation')
  const theme = document.documentElement.dataset.theme
  const pending = S.requests.filter(q => q.projectId === S.project?.id).length
  const status = online ? '已连接' : '正在重连'
  const list = S.projects.slice(0,3)
  if (S.project && !list.some(p => p.id === S.project.id)) list[2] = S.project
  const visible = list.filter(p => style !== 'c' || p.id !== S.project.id)
  const signature = JSON.stringify([style, theme, features, system, folded, active, S.project?.id, S.project?.path,
    list.map(p => [p.id,p.name]), pending, online, S.session?.username, S.session?.local,
    S.data.activeAgents, S.data.concurrency])
  if (lastNavigation === signature) return
  lastNavigation = signature
  const names = Object.fromEntries([...features, ...system, ['projects','全部项目','grid']].map(([key, name, glyph]) => [key, { name, glyph }]))
  const current = names[active] || { name: '模块不可用' }
  document.title = [current.name, S.project?.name, 'VibeKanban'].filter(Boolean).join(' — ')
  $('#app-shell').classList.toggle('compact-sidebar', folded)
  const brand = '<a class="brand" href="#board" aria-label="VibeKanban 任务看板"><img src="/logo.svg" alt="" width="29" height="29"><b>VibeKanban</b></a>'
  const link = ([key, name, glyph]) => {
    const text = style === 'b' ? ({board:'看板',documents:'文档',files:'文件',history:'记录',agents:'代理'})[key] || name : name
    const count = key === 'requests' && pending ? `<b class="pending-count">${pending}</b>` : ''
    return `<a class="nav-item" href="#${esc(key)}" aria-label="${esc(name)}" title="${esc(name)}" ${key === active ? 'aria-current="page"' : ''}>
      ${icon(glyph)}<span>${esc(text)}</span>${count}</a>`
  }
  const edit = `<button class="nav-item" data-do="project-edit" aria-label="项目设置" title="项目设置">${icon('settings')}<span>项目设置</span></button>`
  const functions = S.project ? `<nav class="project-links" aria-label="${esc(S.project.name)}的功能">${features.map(link).join('')}${edit}</nav>` : ''
  const help = button('node-help','<span>帮助</span>','book','nav-item','aria-label="帮助" title="帮助 · 节点手册" aria-haspopup="dialog"')
  const global = `<nav class="system-links" aria-label="全局管理">${system.map(link).join('')}${help}</nav>`
  const statusControl = `<button class="nav-capacity" id="connection" data-do="system" title="${status}，查看运行状态" aria-label="${status}，查看运行状态">
    <span class="status-dot${online ? ' online' : ''}"></span>${icon('activity',16)}
    ${moduleEnabled('agent') || S.data.activeAgents ? `<span>代理</span><b>${S.data.activeAgents ?? 0} / ${S.data.concurrency ?? 0}</b>` : '<span>运行状态</span>'}</button>`
  const utils = `<div class="nav-utils">${statusControl}${iconButton('keys','键盘快捷键','keyboard')}
    ${iconButton('theme',theme === 'dark' ? '切换到浅色' : '切换到深色',theme === 'dark' ? 'sun' : 'moon','id="theme"')}
    ${S.session && !S.session.local ? iconButton('logout','退出登录（' + S.session.username + '）','logout','id="logout"') : ''}</div>`
  const add = iconButton('project-new', '新建项目', 'plus')
  const all = `<a href="#projects" class="all-projects" aria-label="全部项目" title="全部项目" ${active === 'projects' ? 'aria-current="page"' : ''}>${icon('grid',16)}<span>全部项目</span></a>`
  const projectTabs = `<div class="project-tabs" aria-label="切换项目">${visible.map(projectButton).join('')}${all}${add}</div>`
  if (style === 'a' || style === 'e') {
    const side = style === 'a'
    const toggle = side ? iconButton('toggle-sidebar',folded ? '展开侧栏' : '收起侧栏','dock',`aria-expanded="${!folded}"`) : ''
    panel.innerHTML = `<aside class="app-sidebar">
      <div class="side-brand">${brand}${toggle}</div>
      <div class="project-head">${all}${add}</div>
      <div class="project-tree">${visible.map(p => projectButton(p) + (side && p.id === S.project.id ? functions : '')).join('')}</div>
      <div class="side-bottom">${global}${side ? utils : ''}</div>
    </aside>${side ? '' : `<div class="function-bar">${functions}${utils}</div>`}`
  } else if (style === 'b') {
    const key = S.project?.id
    const currentTab = names[active] ? active : 'board'
    const tabs = [...(recent.get(key) || []).filter(id => id !== currentTab && names[id]),currentTab].slice(-5)
    recent.set(key,tabs)
    panel.innerHTML = `<header class="project-strip">${brand}${projectTabs}
      <button type="button" class="quick-open" data-do="go-to">${icon('search',15)}查找功能<kbd>G</kbd></button>${utils}</header>
      <aside class="app-sidebar">${functions}${global}</aside>
      <nav class="recent-pages" aria-label="最近打开">${tabs.map(id => link([id,names[id].name,names[id].glyph])).join('')}</nav>
      <div class="console-status"><span>${icon('folder',14)}${esc(S.project?.path || '尚未选择项目')}</span>
        <span>${status}</span>${actionLink('monitor','运行监控','terminal','console-monitor')}</div>`
  } else {
    const heading = style === 'c' && S.project ?
      `<a href="#projects" class="current-project" title="切换项目"><strong>${esc(S.project.name)}</strong>${icon('right',14)}</a>` : ''
    panel.innerHTML = `<header class="project-strip">${brand}${heading}${projectTabs}${utils}</header>
      <div class="function-bar">${functions}${global}</div>`
  }
}

export function renderProjects(main) {
  const rows = S.projects.map((project, index) => {
    const id = esc(project.id)
    const open = (page, name, glyph) => button('open-project',name,glyph,'btn compact',`data-id="${id}" data-page="${page}"`)
    return `<article class="project-tile panel" data-project-row="${esc(project.name + ' ' + project.path)}">
      <button class="open-workspace" data-do="open-project" data-id="${id}">
        ${projectMark(project,index)}<strong>${esc(project.name)}</strong>
        ${project.id === S.project?.id ? '<small>当前项目</small>' : icon('right',16)}
      </button>
      <code>${esc(project.path)}</code>
      ${project.description ? `<p>${esc(project.description)}</p>` : ''}
      <div class="actions wrap">${open('board','看板','board')}${moduleEnabled('document') ? open('documents','文档','file') : ''}${open('files','文件','folder')}${open('blueprints','蓝图','network')}
        ${open('requests','待处理 <span></span>','inbox')}</div>
    </article>`
  }).join('')
  main.innerHTML = `<div class="page-title"><h1>全部项目</h1>${button('project-new','新建项目','plus','btn primary')}</div>
    <div class="project-finder"><label class="search">${icon('search',16)}<input type="search" id="project-search" aria-label="搜索项目" placeholder="搜索项目名称或目录"></label></div>
    <div class="project-tiles">${rows}</div><p class="no-projects" hidden>没有匹配的项目</p>`
  updateProjectRequests(main)
}

export function updateProjectRequests(main) {
  for (const button of main.querySelectorAll('[data-page="requests"]')) {
    const pending = S.requests.filter(q => q.projectId === button.dataset.id).length
    button.hidden = !pending
    button.querySelector('span').textContent = pending
  }
}

export function findFeature() {
  const items = [...(S.project ? [...projectLinks(), ['calls','调用记录','bolt'], ['artifacts','产物','download']] : []),
    ['projects','全部项目','grid'], ...systemLinks(), ['settings/modules','模块管理','blocks'],
    ['settings/apps','外部应用','globe'], ['monitor','运行监控','activity']]
  showModal('查找功能', `<div class="modal-body feature-finder">
    <input type="search" placeholder="输入功能名称" aria-label="查找功能" autofocus>
    <div>${items.map(([key,name,glyph])=> actionLink(key,name,glyph,'feature-link')).join('')}
      ${button('node-help','帮助 · 节点手册','book','feature-link')}</div>
    <p hidden>没有匹配的功能</p>
  </div>`)
  const box = $('.feature-finder')
  const search = box.querySelector('input')
  search.oninput = () => {
    for (const link of box.querySelectorAll('.feature-link')) link.hidden = !link.textContent.includes(search.value.trim())
    box.querySelector('p').hidden = !!box.querySelector('.feature-link:not([hidden])')
  }
  search.onkeydown = e => {
    if (e.key === 'Enter' && !e.isComposing) box.querySelector('.feature-link:not([hidden])')?.click()
  }
  box.onclick = e => { if (e.target.closest('a')) $('#modal').close() }
}
