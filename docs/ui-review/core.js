// 每份原型持有自己的示例项目，切换方案或页面不覆盖另一份方案的输入。
const variant = document.documentElement.className
const $ = selector => document.querySelector(selector)
const esc = value => String(value ?? '').replace(/[&<>"']/g, ch => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[ch]))
const stages = ['未完成','进行中','已完成']
const exampleTasks = [
  [131,'为订单增加批量备注','选中多笔订单后统一填写备注，保留已有内容。',0,'6 分钟前',''],
  [130,'优化地址表单的校验提示','在对应字段下显示错误，提交后保留已填写的内容。',0,'28 分钟前',''],
  [129,'搜索结果支持按库存筛选','无库存的商品可单独查看。',0,'昨天',''],
  [128,'订单列表支持导出 CSV','支持按时间与订单状态筛选，保留当前排序。',1,'刚刚','待回答'],
  [127,'补齐优惠券过期校验','结算时重新核对有效期，过期后恢复原价。',1,'8 分钟前','执行中'],
  [125,'收货地址支持一键复制','复制完整的收货人、电话和地址。',1,'16 分钟前','排队中'],
  [126,'统一移动端空状态','购物车与订单列表使用一致的空状态插图。',2,'1 小时前',''],
  [124,'补全退款进度说明','展示发起、审核与到账时间。',2,'2 小时前',''],
  [123,'修正商品图片裁切','不同尺寸缩略图采用统一比例。',2,'昨天',''],
  [119,'订单号支持复制','点击编号旁的按钮即可复制。',2,'上周','',true],
  [114,'合并发票抬头入口','统一管理个人和企业抬头。',0,'上月','',true]
].map(([id,title,content,i,time,progress,archived=false])=>({id,title,content,status:stages[i],archived,progress,time}))
// 项目的任务、文件和蓝图一起切换。全局的代理与供应商在项目间共享。
function workspace(project,projectKind,tasks=[]) {
  return {project,projectKind,tasks,taskId:projectKind==='store'?128:tasks[0]?.id,
    pending:projectKind==='store'?2:0,inputs:{},trail:[],newStatus:stages[0]}
}
const workspaces=new Map([
  ['云舟商城',workspace('云舟商城','store',exampleTasks)],
  ['文档站',workspace('文档站','docs',[
    {id:82,title:'更新安装说明',content:'补充容器运行方式。',status:stages[1],time:'刚刚',progress:'执行中',archived:false},
    {id:81,title:'补齐接口示例',content:'列出常用请求参数。',status:stages[0],time:'昨天',progress:'',archived:false}
  ])],
  ['组件库',workspace('组件库','components',[
    {id:59,title:'规范输入框错误状态',content:'错误提示与字段对齐。',status:stages[1],time:'1 小时前',progress:'受阻',archived:false},
    {id:58,title:'补齐复选框状态',content:'展示部分选择和不可用状态。',status:stages[0],time:'昨天',progress:'',archived:false}
  ])]
])
let state=workspaces.get('云舟商城')
Object.assign(state,{
  page:'board',projects:[...workspaces.keys()],dark:variant==='b',
  projectPaths:{'云舟商城':'/projects/yunzhou','文档站':'/projects/docs','组件库':'/projects/components'}
})
function renameProject(name){
  const old=state.project
  state.projects[state.projects.indexOf(old)]=name
  state.projectPaths[name]=state.projectPaths[old]
  delete state.projectPaths[old]
  state['adDefault'+name]=defaultAgent()
  delete state['adDefault'+old]
  workspaces.delete(old)
  workspaces.set(name,state)
  state.project=name
  state.inputs.prTitle=name
}
function activateProject(name,path){
  if(name===state.project)return
  // 对比中的另一套方案刚改了项目名，目录和编辑中的内容仍属于同一项目。
  if(path&&path===state.projectPaths[state.project])return renameProject(name)
  if(!state.projects.includes(name)){
    state.projects.push(name)
    state.projectPaths[name]=path
  }
  if(!workspaces.has(name))workspaces.set(name,workspace(name,'new'))
  const next=workspaces.get(name)
  for(const key of Object.keys(state)){
    if(key.startsWith('ad')||['dark','projects','projectPaths','navFold'].includes(key))next[key]=state[key]
  }
  for(const key of Object.keys(state.inputs))if(key.startsWith('ad'))next.inputs[key]=state.inputs[key]
  state=next
  state.trail=[]
  state.page=''
  state.query=''
}
function switchProject(name,target='board'){
  activateProject(name)
  go(target)
}
function currentTask() {
  return state.tasks.find(t=>t.id===Number(state.taskId)) || state.tasks.find(t=>t.id===128) || state.tasks[0]
}
const btn = (label,target='',glyph='',style='') => `<button type="button" class="btn ${esc(style)}" ${target?`data-go="${esc(target)}"`:'disabled'}>${glyph?icon(glyph,16):''}${esc(label)}</button>`
const tool = (label,target,glyph,style='') => `<button type="button" aria-label="${esc(label)}" title="${esc(label)}" class="btn square ${style}" data-go="${esc(target)}">${icon(glyph,17)}</button>`
function title(text,actions='',sub='') {
  return `<header class="pg-heading"><div><h1>${esc(text)}</h1>${sub?`<p class="muted">${esc(sub)}</p>`:''}</div>${actions?`<div class="row pg-actions">${actions}</div>`:''}</header>`
}
function tabs(items,active) {
  return `<div class="tabset">${items.map(([id,label])=>`<button type="button" data-go="${esc(id)}" ${active===id?'aria-current="page"':''}>${esc(label)}</button>`).join('')}</div>`
}
function taskStage(status,attrs) {
  const icons=['todo','running','done']
  return `<div class="ex-stage" role="group" aria-label="任务状态">${stages.map((name,i)=>
    `<button type="button" ${attrs(name,i)} aria-pressed="${status===name}">${icon(icons[i],16)}${name}${status===name?icon('check',15):''}</button>`
  ).join(variant==='d'?icon('arrow',14):'')}</div>`
}
function choice(key,items,selected=items[0]) {
  return `<div class="choice" role="group">${items.map(label=>{
    const on=(state[key]??selected)===label
    return `<button type="button" data-go="@${esc(key)}=${esc(label)}" aria-pressed="${on}">${esc(label)}</button>`
  }).join('')}</div>`
}
const badge=(text,tone='')=>`<span class="badge ${esc(tone)}">${esc(text)}</span>`
function field(label,html,hint='') {
  const group=/<(button|div|label|fieldset)\b/.test(html)
  return `<${group?'div role="group" aria-label="'+esc(label)+'"':'label'} class="ui-field"><span>${esc(label)}</span>${html}${hint?`<small class="muted">${esc(hint)}</small>`:''}</${group?'div':'label'}>`
}
const navigation=[
  ['board','任务看板','board'],['files','项目文件','folder'],['blueprints','蓝图','network'],
  ['requests','待处理','inbox'],['history','执行记录','history'],['projectSettings','项目设置','settings'],
  ['agents','代理中心','robot'],['suppliers','供应商','layers'],['settings','系统设置','settings']
]
const logo=`<button class="brand" data-go="board" aria-label="VibeKanban 任务看板">${logoSVG}<b>VibeKanban</b></button>`
function menuKey(id) {
  if(id==='projectSettings'||id==='commands')return 'projectSettings'
  if(id==='projectTrigger')return 'board'
  if(id==='monitor'||id==='system')return 'monitor'
  return ['board','projects','files','requests','history','blueprints','blueprints','agents','suppliers','settings'][pages[id]?.group]||'board'
}
function navItem([key,label,glyph],short=false) {
  const current=menuKey(state.page)===key
  const name=short?({board:'看板',files:'文件',history:'记录',agents:'代理'}[key]||label):label
  const count=key==='requests'&&state.pending?`<b>${state.pending}</b>`:''
  return `<button class="nav-item" data-go="${key}" ${current?'aria-current="page"':''} title="${label}" aria-label="${label}">${icon(glyph,18)}<span>${name}</span>${count}</button>`
}
const capacity=()=>`<button class="capacity" data-go="monitor" title="运行监控" aria-label="运行监控，代理占用 2 / 4">${icon('activity',16)}<span>代理</span><b>2 / 4</b></button>`
const themeTool=()=>tool(state.dark?'切换到浅色':'切换到深色','theme',state.dark?'sun':'moon','ghost')
const projectMark=name=>`<span class="pmark" data-hue="${state.projects.indexOf(name)%4}">${esc(name[0])}</span>`
function projectButton(name) {
  return `<button class="workspace-id" data-project="${esc(name)}" aria-pressed="${name===state.project}" title="${esc(name)}" aria-label="${esc(name)}">${projectMark(name)}<strong>${esc(name)}</strong></button>`
}
function projectList() {
  const names=state.projects.slice(0,3)
  if(!names.includes(state.project))names[2]=state.project
  return names
}
function shell(content) {
  const id=state.page
  if(id==='login')return `<main class="login-shell">${content}</main>`
  if(elements[id])return `<main class="part-shell">${content}</main>`
  const page=`<main tabindex="-1" class="page-body"><div class="content">${content}</div></main>`
  const utils=`<div class="app-tools">${capacity()}${tool('键盘快捷键','shortcuts','keyboard','ghost')}${themeTool()}</div>`
  if(id==='welcome')return `<header class="setup-head">${logo}${utils}</header>${page}`
  const projects=projectList()
  const buttons=projects.map(projectButton).join('')
  const setup=tool('新建项目','newProject','plus','ghost mini')
  const all=btn('全部项目','projects','grid','ghost mini')
  const projectNav=`<nav class="project-nav" aria-label="${esc(state.project)}的功能">${navigation.slice(0,6).map(n=>navItem(n,variant==='b')).join('')}</nav>`
  const shared=`<nav class="shared-nav" aria-label="全局管理">${navigation.slice(6).map(n=>navItem(n,variant==='b')).join('')}</nav>`
  if(variant==='a'){
    const fold=state.navFold==='1'
    const rail=`<aside class="side-nav ${fold?'folded':''}">
      <header>${logo}${tool(fold?'展开侧栏':'收起侧栏',fold?'@navFold=0':'@navFold=1','dock','ghost mini')}</header>
      <div class="projects-head">${all}${setup}</div>
      <div class="project-tree">${projects.map(n=>projectButton(n)+(n===state.project?projectNav:'')).join('')}</div>
      <footer>${shared}${utils}</footer>
    </aside>`
    return rail+page
  }
  if(variant==='b'){
    const recent=[...new Set([id,...state.trail.slice().reverse()])].filter(n=>pages[n]&&pages[n].group!==1).slice(0,5).reverse()
    if(!recent.includes(id))recent.push(id)
    return `<header class="console-top">${logo}<div class="project-tabs">${buttons}${tool('全部项目','projects','grid','ghost mini')}${setup}</div>
      <button class="command" data-go="more">${icon('search',15)}查找功能<kbd>G</kbd></button>${utils}</header>
      <div class="console-work"><aside class="rail">${projectNav}${shared}</aside><div class="console-window">
      <nav class="console-tabs" aria-label="最近打开">${recent.map(n=>`<button class="nav-item" data-go="${n}" ${n===id?'aria-current="page"':''}>${icon(groups[pages[n]?.group]?.[1]||'grid',15)}${pages[n]?.name||'全部功能'}</button>`).join('')}</nav>
      ${page}</div></div><footer class="status-bar"><span>${icon('git',14)}${esc(state.projectPaths[state.project])}</span><span>已连接</span><button data-go="monitor">${icon('terminal',14)}运行监控</button><button data-go="shortcuts">? 快捷键</button></footer>`
  }
  if(variant==='c')return `<header class="paper-head">
    <div class="masthead">${logo}<button data-go="projects" class="paper-project" title="切换项目"><strong>${esc(state.project)}</strong>${icon('right',16)}</button>
      <div class="project-tabs">${projects.filter(n=>n!==state.project).map(projectButton).join('')}${all}${setup}</div>${utils}</div>
    <div class="function-bar">${projectNav}${shared}</div></header>${page}`
  if(variant==='d')return `<header class="flow-head">
    <div class="project-strip">${logo}<div class="project-tabs">${buttons}${setup}${all}</div>${utils}</div>
    <div class="function-bar">${projectNav}${shared}</div></header>${page}`
  return `<aside class="project-rail">${logo}<div class="projects-head">${all}${setup}</div>${buttons}${shared}</aside>
    <div class="focus-work"><header class="focus-head">${projectNav}${utils}</header>${page}</div>`
}

function morePage() {
  return title('全部功能',btn('返回','back','left','ghost'))+`<div class="stack">
  <input type="search" placeholder="搜索功能" aria-label="搜索功能" data-fn-search>
  <div class="tool-groups">${groups.map(([name,glyph,,items])=>`<section class="stack panel"><h3 class="row">${icon(glyph)}${name}</h3><div class="row">${items.map(([id,n])=>btn(n,id,'','mini')).join('')}</div></section>`).join('')}</div></div>`
}
let timeout
function notice(message) {
  const toast=$('#notice')
  toast.textContent=message
  toast.hidden=false
  clearTimeout(timeout)
  timeout=setTimeout(()=>{toast.hidden=true},2400)
}
function paint(reset=false,focusPage=true) {
  const focus=document.activeElement
  const scrolls=new Map()
  if(!reset) for(const x of document.querySelectorAll('main,[data-scroll]')) scrolls.set(x.dataset.scroll||'main',[x.scrollLeft,x.scrollTop])
  const id=state.page
  document.documentElement.classList.toggle('dark',state.dark)
  const content=elements[id]?elementPage(elements[id],variant,state):id==='more'?morePage():({flow:flowPage,work:workPage,task:taskPage,admin:adminPage})[pages[id].handler](id,variant,state)
  $('#app').innerHTML=shell(content)
  document.querySelectorAll('input[name],textarea[name]').forEach(el=>{
    if(!(el.name in state.inputs)||el.type==='file')return
    if(el.type==='checkbox') el.checked=state.inputs[el.name]
    else if(el.type==='radio') el.checked=state.inputs[el.name]===el.value
    else el.value=state.inputs[el.name]
  })
  for(const el of document.querySelectorAll('main,[data-scroll]')){
    const pos=scrolls.get(el.dataset.scroll||'main')
    if(pos)el.scrollTo(...pos)
  }
  if(!reset&&focus?.dataset.go) document.querySelector(`[data-go="${CSS.escape(focus.dataset.go)}"]`)?.focus({preventScroll:true})
  if(reset&&focusPage) ($('[data-tk-title]')||$('main'))?.focus({preventScroll:true})
  if(id==='more'&&focusPage) $('[data-fn-search]')?.focus()
}
function go(target,fromParent=false) {
  if(!target)return
  if(target.startsWith('!')) return notice(target.slice(1))
  if(target.startsWith('@')) {
    const i=target.indexOf('=')
    state[target.slice(1,i)]=target.slice(i+1)
    return paint()
  }
  if(target==='theme') {state.dark=!state.dark;return paint()}
  if(target==='back')target=state.trail.pop()||'board'
  else if(target!==state.page&&state.page) state.trail.push(state.page)
  if(!pages[target]&&!elements[target]&&target!=='more')throw Error('缺少原型页面 '+target)
  if(fromParent&&elements[state.page]?.page===target)openExample(elements[state.page].key,target)
  state.page=target
  paint(true,!fromParent)
  if(!fromParent)parent.previewChanged(variant,target)
}
document.addEventListener('click',e=>{
  const el=e.target.closest('[data-go]')
  if(el&&!el.disabled)go(el.dataset.go)
})
document.addEventListener('submit',e=>e.preventDefault())
document.addEventListener('input',e=>{
  const el=e.target
  if(el.name&&el.type!=='file')state.inputs[el.name]=el.type==='checkbox'?el.checked:el.value
  if(el.matches('[data-fn-search]'))for(const group of document.querySelectorAll('.tool-groups section')){
    for(const b of group.querySelectorAll('button'))b.hidden=!(group.querySelector('h3').textContent+b.textContent).toLowerCase().includes(el.value.trim().toLowerCase())
    group.hidden=!group.querySelector('button:not([hidden])')
  }
})
document.addEventListener('keydown',e=>{
  if(e.defaultPrevented||e.isComposing||e.metaKey||e.ctrlKey||e.altKey)return
  if(e.key==='Escape'&&state.trail.length)return go('back')
  if(e.target.closest('input,textarea,[contenteditable]'))return
  if(e.target.matches('svg [role="button"][data-go]')&&(e.key==='Enter'||e.key===' ')){
    e.preventDefault()
    return go(e.target.dataset.go)
  }
  if(e.key==='?')go('shortcuts')
  if(e.key.toLowerCase()==='g'){e.preventDefault();go('more')}
  if(e.key.toLowerCase()==='c'&&['board','list'].includes(state.page)){state.newStatus='未完成';go('newTask')}
  if(e.key==='/'){e.preventDefault();$('main input[type="search"]')?.focus()}
  if(/^[1-5]$/.test(e.key))parent.chooseDesign('abcde'[Number(e.key)-1])
})
window.demo={go,paint,activateProject,get state(){return state}}
