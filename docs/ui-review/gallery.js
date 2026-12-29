// 评审器只负责目录、视口和选择记录。五个预览各自运行示例应用。
const $ = selector => document.querySelector(selector)
const esc = s => String(s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))
const items = {...pages,...elements, more:{name:'全部功能',desc:'可按名称搜索和跳转到任一功能。'}}
const pageIds=Object.keys(pages), partIds=Object.keys(elements)
const variants=Object.keys(designs)
const options={...designs, r:['改版前参照','改版前静态画面','以 bcef467 为参照。','#506761']}
const letter=v=>v==='r'?'原':v.toUpperCase()
const tag=v=>`<span class="tag ${v==='r'?'ref':''}" style="--tag:${options[v][3]}">${letter(v)}</span>`
const shortcut=(id,label=items[id].name)=>`<button data-route="${id}">${label}</button>`
const routeList=keys=>keys.map(id=>shortcut(id)).join('')
const narrow=matchMedia('(max-width:970px)')
const directory=$('#directory'), search=$('#lookup input'), sheet=$('#sheet'), grid=$('#grid')
const storageKey='vibekanban.design-review.picks'
let saved={}, persistent=true
try{saved=JSON.parse(localStorage.getItem(storageKey)||'{}')}catch{persistent=false}
let id='', selected='', mode='', part=false, lastPage='board',lastPart=partIds[0],lastDesign='a',lastPair='ad'
let expanded=new Set(), currentFolder='', rightSlot=1, noticeTimer
const activeIds=()=>part?partIds:pageIds
const named=v=>v==='r'&&id==='x-outlets'?'原版蓝图（静态参照）':options[v][0]
function toast(message) {
  const el=$('#status')
  el.textContent=message
  el.hidden=false
  clearTimeout(noticeTimer)
  noticeTimer=setTimeout(()=>el.hidden=true,2200)
}
function persist() {
  if(persistent)try{localStorage.setItem(storageKey,JSON.stringify(saved))}catch{persistent=false}
  if(!persistent)toast('此浏览器仅临时保留选择，请在离开前导出清单。')
}
function dialog(name,html) {
  sheet.innerHTML=`<header class="sheet-head"><h2 id="sheet-title">${name}</h2><button class="plain" data-close aria-label="关闭">${icon('close')}</button></header>${html}`
  sheet.showModal()
  sheet.scrollTop=0
}
function help() {
  dialog('如何比较方案',`<p><b>同一场景，五套操作方式。</b> 总览可先比布局。点击画面进入单套体验，点“双栏”可并排试用两套，点“铺满窗口”把空间留给项目。双栏中先点已选方案确定要换的位置，再点其他方案替换。</p>
  <p>先选项目，再打开看板、文件或蓝图。切换项目和页面时，其他方案会跟随。表单、拖放和文件草稿在每套内独立保留。点“重置示例”可恢复当前可见方案的初始数据。</p>
  <p><b>星标记录本项偏好。</b> 同一项可改选，在“已选”中可以写理由并导出 Markdown。仅选择和备注保存在本机浏览器中。</p>
  <p>评审使用虚构项目，保存、执行、删除等操作只演示界面行为。改版前界面仅供静态对照，部分内容按原结构还原。请勿填写真实密码或密钥。</p>
  <p><kbd>/</kbd> 搜索目录　<kbd>←</kbd> <kbd>→</kbd> 上一项和下一项　<kbd>1</kbd> 至 <kbd>5</kbd> 放大方案　<kbd>Esc</kbd> 退出全宽预览或回到总览。在原型内，搜索及返回快捷键作用于原型。</p>
  <div class="refs">${shortcut('x-nav','项目与功能导航')}${shortcut('x-outlets','查看出向流程')}${shortcut('x-status','试试任务状态')}${shortcut('audit','了解设计依据')}</div>`)
}
function header() {
  const tabs=[[lastPage,'页面对比',pageIds.length],[lastPart,'控件对比',partIds.length],['audit','设计依据','']]
  $('#sections').innerHTML=tabs.map(([k,title,count],i)=>`<button data-route="${k}" ${(i===2?id==='audit':items[id]&&part===Boolean(i))?'aria-current="page"':''}>${title}${count?`<span>${count}</span>`:''}</button>`).join('')
  $('#picks').innerHTML=icon('star',16)+'已选 <b>'+Object.keys(saved).length+'</b>'
  $('#picks').setAttribute('aria-pressed',String(id==='picks'))
}
function renderLibrary(reveal=false) {
  const q=search.value.trim().toLowerCase()
  const entry=(k,hit=false)=>`<button data-route="${k}" class="entry${hit?' search-hit':''}" ${k===id?'aria-current="page"':''}>
    ${hit?'<small>'+(elements[k]?'控件':'页面')+'</small>':''}${items[k].name}<span class="pick-dot">${saved[k]?letter(saved[k].v):''}</span></button>`
  if(q){
    const hits=[...pageIds,...partIds].filter(k=>{
      const it=items[k]
      return [k,it.name,it.desc,...it.values||[],...it.refs?.map(a=>a[0])||[]].join(' ').toLowerCase().includes(q)
    })
    hits.sort((a,b)=>Number(items[b].name.toLowerCase().includes(q))-Number(items[a].name.toLowerCase().includes(q)))
    directory.innerHTML=hits.length?`<h3>找到 ${hits.length} 项</h3>`+hits.map(k=>entry(k,true)).join(''):'<p>没有找到匹配项，试试“状态”或“蓝图”。</p>'
  }else{
    const current=items[id]?.group
    const tree=part?partGroups:groups
    const folder=Number.isInteger(current)?Number(part)+'-'+current:''
    if(folder&&folder!==currentFolder){
      expanded.add(folder)
      currentFolder=folder
    }
    directory.innerHTML=tree.map(([title,glyph,,list],i)=>{
      const key=Number(part)+'-'+i, open=expanded.has(key)
      return `<button class="folder" data-folder-key="${key}" aria-expanded="${open}">${icon(glyph,16)}${title}<small>${list.length}</small>${icon(open?'down':'right',14)}</button>${open?list.map(([key])=>entry(key)).join(''):''}`
    }).join('')
  }
  const ids=activeIds(), index=ids.indexOf(id)
  if(index===-1){$('#pager').innerHTML=shortcut('board','返回看板');return}
  $('#pager').innerHTML=`<button class="plain" data-step="-1" title="上一项" aria-label="上一项" ${index<=0?'disabled':''}>${icon('left',16)}</button><span>${index+1} / ${ids.length}</span><button class="plain" data-step="1" title="下一项" aria-label="下一项" ${index===ids.length-1?'disabled':''}>${icon('arrow',16)}</button>`
  if(reveal)directory.querySelector('[aria-current]')?.scrollIntoView({block:'nearest'})
}
function drawTools() {
  const related=byPage(id)
  $('#heading').textContent=items[id].name
  $('#reason').textContent=items[id].desc
  $('#related').hidden=!part&&!related.length
  $('#related').innerHTML=part?icon('board',14)+'查看所在页面':icon('blocks',14)+'相关控件 '+related.length
  $('#modes').innerHTML='<div class="seg" role="group" aria-label="对比布局">'+[
    ['','总览','grid'],['pair','双栏','pair'],['single','单套','expand']
  ].map(([key,name,glyph])=>`<button data-mode="${key}" aria-pressed="${key===mode}">${icon(glyph,15)}${name}</button>`).join('')+'</div>'
  if(!mode){$('#switcher').innerHTML='';return}
  const focus=document.body.classList.contains('focus')
  const keys=Object.keys(options)
  const replace=mode==='pair'?`<span class="replace-side">替换${['左侧','右侧'].map((label,i)=>`<button data-slot="${i}" aria-pressed="${rightSlot===i}">${label}</button>`).join('')}</span>`:''
  $('#switcher').innerHTML=`<div class="variants" role="group" aria-label="选择方案">
    ${keys.map(v=>`<button class="pair-pick" data-show="${v}" aria-pressed="${selected.includes(v)}" title="${named(v)}" aria-label="${named(v)}" style="--tag:${options[v][3]}">${tag(v)}<span>${v==='r'?'改版前':named(v)}</span></button>`).join('')}
    </div><div class="toolbar">${replace}${focus&&part?`<button class="plain" data-route="${elements[id].page}">${icon('board',15)}看整页</button>`:''}${mode==='single'&&selected!=='r'?star(selected,true):''}
    ${selected!=='r'?`<button class="plain" data-reset title="重置示例" aria-label="重置示例">${icon('refresh',15)}<span>重置示例</span></button>`:''}
    <button class="plain" data-focus aria-label="${focus?'退出全宽':'铺满窗口'}" title="${focus?'退出全宽':'铺满窗口'}" aria-pressed="${focus}">${icon(focus?'shrink':'fullscreen',16)}${focus?'退出全宽':'铺满窗口'}</button></div>`
}
function star(v,full=false){
  const on=saved[id]?.v===v
  const label=on?'取消选择':'选择方案 '+letter(v)
  return `<button class="plain pick" data-save="${v}" aria-pressed="${on}" title="${label}" aria-label="${label}">${icon('star',16)}${full?on?'已选':'选用':''}</button>`
}
function links() {
  const el=elements[id]
  if(!el){$('#links').innerHTML='';return}
  const related=byPage(el.page).filter(k=>k!==id)
  const groups=['select','dot'].map(kind=>{
    const refs=el.refs.filter(ref=>ref[2]===kind)
    const files=[...new Set(refs.map(ref=>ref[0]))]
    return !refs.length?'':`<div class="ref-row"><b>${kind==='select'?'下拉框':'间隔号'} ${refs.reduce((n,r)=>n+r[3],0)} 处</b>${files.map(f=>`<code>web/${f}　${refs.filter(r=>r[0]===f).map(r=>r[1]).join('、')} 行</code>`).join('')}</div>`
  }).join('')
  $('#links').innerHTML=`<div class="refs"><b>所在页面</b>${shortcut(el.page)}${related.length?'<b>一起比较</b>'+routeList(related):''}</div>${groups}`
}
// 五套可操作的预览始终保留在原有节点中，切换布局时不丢失输入和媒体位置。
const panels={}
const frameObserver=new ResizeObserver(entries=>entries.forEach(({target})=>sizeFrame(target)))
function sizeFrame(screen){
  const frame=screen.querySelector('iframe')
  const w=screen.clientWidth,h=screen.clientHeight
  if(!w||!h||frame.hidden)return
  const desktop=mode?Math.max(w,1024):Math.max(1280,Math.ceil(w*720/h))
  const width=part?w:desktop
  const scale=w/width
  frame.style.width=width+'px'
  frame.style.height=Math.ceil(h/scale)+'px'
  frame.style.transform='scale('+scale+')'
}
function initPanel(v) {
  const panel=document.createElement('article')
  panel.className='panel'
  panel.style.setProperty('--tag',options[v][3])
  panel.dataset.variant=v
  panel.innerHTML=`<header class="panel-title"></header><div class="screen">
    <iframe title="${named(v)}" ${v==='r'?'sandbox=""':'allowfullscreen'}></iframe><div class="guide" hidden></div>
    <button class="enlarge" data-zoom="${v}" tabindex="-1"><span>${icon('expand',16)}${v==='r'?'查看改版前':'放大体验'}</span></button>
    </div><footer class="panel-foot"></footer>`
  grid.append(panel)
  panels[v]=panel
  const screen=panel.querySelector('.screen')
  frameObserver.observe(screen)
  if(v!=='r')loadDemo(v)
}
function loadDemo(v) {
  const frame=panels[v].querySelector('iframe')
  const prior=frame.contentWindow.demo?.state
  frame.onload=()=>{
    if(!items[id])return
    const demo=frame.contentWindow.demo
    if(prior){
      const path=prior.projectPaths[prior.project]
      const name=demo.state.projects.find(n=>demo.state.projectPaths[n]===path)
      if(name)demo.activateProject(name)
    }
    demo.go(id,true)
    if(prior&&prior.project!==demo.state.project)previewChanged(v,id)
  }
  frame.srcdoc=src.replace('VARIANT',v)
}
// 旧控件用示意结构展示，所在页面提供原组件渲染的上下文。
function oldSample(el){
  const {name,kind,key,values,original}=el
  if(key==='fileInfo')return '<b>订单导出.md</b><code>docs/订单导出.md</code><p>文件名与相对路径</p>'
  if(kind==='meta')return '<b>'+name+'</b><div class="old-control">'+esc(original)+'</div><p>原有信息排列示意</p>'
  if(kind!=='sample')return `<b>${name}</b><div class="old-control"><span>${esc(kind==='stage'?'进行中':values[0]||'请选择')}</span>${icon('down',16)}</div><p>原有选择框示意</p>`
  const before={
    card:'任务标题、状态、时间和操作集中在一张卡片里。',new:'项目操作和新建任务分散在看板头部与任务列里。',creationMode:'项目对话框提供三种创建方式。',projectSearch:'从项目选择框中切换项目。',limits:'并发限制使用数字设置。',
    answer:'在请求对话框中选择一项后继续执行。',multiple:'候选内容和已选数量显示在同一组表单内。',timeFilter:'时间范围与其他执行筛选项并排列出。',capacity:'顶部运行状态入口展示代理占用。',
    diffText:'在任务成果内展开变更内容。',waiting:'从待处理问题进入请求对话框。',stateBadges:'查看监控中的运行状态和步骤记录。',toggleGraph:'在蓝图条目旁切换启用状态。',param:'在操作定义中增删参数。',
    pin:'画布中的引脚用于连线，数据类型随引脚显示。',zoom:'通过画布工具栏调整视野。',trace:'在执行画布上选择节点查看过程。',clientSwitch:'扩展按客户端和使用状态筛选。',compat:'主协议与兼容协议在供应商表单中设置。',
    input:'字段、默认值和使用说明显示在设置页。',error:'项目创建时反馈名称或目录冲突。',password:'远程登录使用密码输入框。',destructive:'在任务详情中执行归档或删除。',empty:'显示列表为空或没有匹配结果的提示。',loading:'客户端列表提供安装操作和进度。',toast:'文件保存后提示结果。',
    tree:'左侧目录按层展开，右侧显示选中的文件。',save:'文本区配有保存按钮和快捷键。',picture:'在项目文件中直接显示图片。',sound:'浏览器原生音频播放器。',video:'浏览器原生视频播放器。',nav:'主要功能沿页面顶部排列。',views:'在看板标题旁切换列表、看板和归档。',actions:'表单底部提供提交和取消。',text:'任务抽屉中依次查看标题、内容和附加信息。',palette:'浅色和深色主题使用相同的层级与布局。',keyboard:'通过快捷键说明查看操作与按键。'
  }
  return '<b>'+name+'</b><p>'+before[key]+'</p>'+shortcut(el.page,'查看原页面')
}
function drawReference(panel) {
  const frame=panel.querySelector('iframe'), guide=panel.querySelector('.guide')
  const markup=baseline.docs[id]
  frame.hidden=!markup
  guide.hidden=!!markup
  if(!markup){
    guide.innerHTML=part?oldSample(elements[id]):'<b>功能入口</b><p>可从改版前顶部导航访问各模块。</p>'+shortcut('board','查看任务看板')
    return
  }
  if(frame.dataset.topic===id)return
  // 静态参照随场景重新挂载，避免浏览器在连续切换时恢复旧的空白文档。
  const next=document.createElement('iframe')
  next.setAttribute('sandbox','')
  next.title=frame.title
  next.tabIndex=-1
  next.inert=frame.inert
  next.dataset.topic=id
  next.srcdoc=`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>${baseline.css}</style><body inert>${markup}</body></html>`
  frame.replaceWith(next)
}
function drawPanels() {
  grid.className=[mode,part?'parts':''].join(' ')
  const shown=selected||(id==='x-outlets'?'abcder':variants.join(''))
  for(const [v,panel] of Object.entries(panels)){
    const frame=panel.querySelector('iframe')
    panel.hidden=!shown.includes(v)
    const disabled=!part&&!mode
    const ref=v==='r'
    if(!ref){
      const demo=frame.contentWindow.demo
      if(panel.hidden||disabled)frame.contentDocument.querySelectorAll('audio,video').forEach(node=>node.pause())
      if(demo&&demo.state.page!==id)demo.go(id,true)
    }
    if(panel.hidden)continue
    panel.style.order=shown.indexOf(v)
    panel.querySelector('.panel-title').innerHTML=`<button class="variant" data-zoom="${v}">${tag(v)}${named(v)}</button>
      ${ref?'':star(v)}<button class="plain" data-zoom="${v}" aria-label="放大${named(v)}" title="放大${named(v)}">${icon('expand',16)}</button>`
    const line=ref?'改版前静态还原':caption(id,v)
    if(part)panel.querySelector('.variant').insertAdjacentHTML('afterend',`<button class="inline" data-context="${v}">看整页</button>`)
    panel.querySelector('.panel-foot').innerHTML=`<span>${line}</span><button data-compare="${v}">${mode?'单独看':'对比'} ${icon('right',13)}</button>`
    frame.title=named(v)+' '+items[id].name
    frame.tabIndex=disabled||ref?-1:0
    frame.inert=disabled
    panel.querySelector('.enlarge').hidden=!disabled
    if(ref)drawReference(panel)
    sizeFrame(panel.querySelector('.screen'))
  }
}
function drawComparison() {
  drawTools()
  drawPanels()
  links()
}
function togglePick(v){
  const previous=saved[id]
  if(previous?.v===v)delete saved[id]
  else saved[id]={v,note:previous?.note||''}
  header()
  renderLibrary()
  drawTools()
  drawPanels()
  toast(saved[id]?items[id].name+' 已选 '+letter(v)+' '+named(v):'已取消选择')
  persist()
}
function filesSheet(file) {
  const rows=partIds.map(k=>[k,elements[k].refs.filter(([f])=>f===file)]).filter(([,refs])=>refs.length)
  dialog('web/'+file, ['select','dot'].map(kind=>{
    const html=rows.map(([k,refs])=>{
      const lines=refs.filter(ref=>ref[2]===kind).map(r=>r[1])
      return lines.length?shortcut(k,items[k].name+'　'+lines.join('、')+' 行'):''
    }).join('')
    return html?'<p>'+(kind==='select'?'下拉框':'间隔号')+'</p><div class="refs">'+html+'</div>':''
  }).join(''))
}
function rationale(){
  const count=key=>audit.reduce((n,entry)=>n+entry[key],0)
  const max=Math.max(...audit.map(x=>x.total+x.dots))
  const sample=(title,copy,ids)=>`<article><h3>${title}</h3><p>${copy}</p><div class="step-links">${routeList(ids)}</div></article>`
  const focus=['board','runLogs','files','blueprint','requests']
  return `<h1>先选项目，再开始工作</h1>
    <p>五套桌面设计都把项目放在功能之前。切换项目后，看板、文件和执行记录会随之更新。可以先比较项目导航，再查看同一动作的多个执行出口。</p>
    <section class="step-links">${routeList(['projects','x-nav','board','files','blueprint','x-outlets','run'])}</section>
    <h2>五套方案分别解决什么问题</h2>
    <div class="compare-list">${variants.map((v,i)=>`<article class="guide-head">${tag(v)}<div><h3>${named(v)}</h3>
      <p>${options[v][2]}</p><button class="inline" data-example="${focus[i]}/${v}">体验${items[focus[i]].name} ${icon('arrow',15)}</button></div></article>`).join('')}
      <article class="recommend"><h3>先比较 A 和 D 的项目导航</h3><p>A 在当前项目下展开功能树，可收起侧栏。D 把项目和功能分成上下两行，让画布占满横向空间。两套都在节点标题右侧集中展示出向流程。</p>
      <button class="inline" data-example="board/ad">并排试用 ${icon('arrow',15)}</button></article>
    </div>
    <h2>具体改动</h2>
    <div class="guide-list">
    ${sample('工作区随桌面宽度铺开','清单把标题与说明横向对齐，文件可分栏编辑预览，队列旁就能处理问题。',['list','files','requests','history'])}
    ${sample('把同一动作的出口放在一起','执行出口按行靠齐在标题右侧，每一行保留自己的连线。数据输入输出放在下面，查找分支时无需跨过字段。',['x-outlets','blueprint','wiring','run'])}
    ${sample('少量选项可以直接点','任务状态从展开后选择改为点击目标状态。互斥值用单选，多项并存用复选，动作直接使用动词。',['x-status','x-target','x-compat','x-creationMode'])}
    ${sample('长列表先找再选','项目、模型、任务和类型支持查找，选择结果留在原处。常用筛选直接可见。',['projects','x-model','x-taskRef','history'])}
    ${sample('用层级说明信息的关系','标题表达对象，来源和时间分行，数值对齐。只有路径、流向或版本差异需要明确的方向提示。',['x-requestInfo','x-sessionInfo','x-versionInfo','x-portInfo'])}
    ${sample('把需要回答的问题放在前面','任务的看板进度和执行步骤独立呈现。先看待办内容，再决定答复、查看执行还是稍后处理。',['board','answerMany','breakpoint','monitor'])}
    ${sample('保留工作上下文','文件目录和编辑区相邻。画布保留节点和步骤信息，缩放、定位和连线都提供点击方式。',['files','image','wiring','runStep'])}
    ${sample('重要操作先说明影响范围','分开项目与系统默认值。归档可恢复，删除和清理先核对对象，备份说明实际包含的内容。',['projectSettings','deleteTask','cleanup','backup'])}
    </div>
    <h2>改版前检查范围</h2>
    <section class="audit-total"><article><strong>${count('total')}</strong><p>下拉框生成位置</p></article><article><strong>${count('dots')}</strong><p>间隔号字符</p></article><article><strong>${audit.length}</strong><p>包含以上内容的源文件</p></article></section>
    <p>以版本 <code>bcef467</code> 的 web 业务脚本为准。选择框统计实际渲染调用和原生标签，排除通用函数、目录与画布的同名回调。间隔号按源码字符计数。两项均不含第三方脚本，数量与运行时显示次数不同。点文件名可查看对应行与替代控件。</p>
    <details class="suggestions"><summary>另有 5 处可输入的候选建议</summary><p>输入建议允许自填，单独列出。新方案在输入框旁提供常用值或可检索的列表。</p>
      <div class="refs">${shortcut('install','安装版本')}${shortcut('agentEdit','代理模型')}${shortcut('supplierEdit','密钥与供应商模型')}${shortcut('wiring','调用节点模型')}</div>
      <div class="ref-row"><code>clients.js 第 60 行</code><code>model-options.js 第 59 行</code><code>supplier-forms.js 第 62、69 行</code><code>blueprint/config.js 第 591 行</code></div>
    </details>
    <section class="score-list"><header><b>源文件</b><i></i><span>下拉框</span><span>间隔号</span><em></em></header>
    ${[...audit].sort((a,b)=>b.total+b.dots-a.total-a.dots).map(({file,total,dots})=>`<button data-file="${file}"><code>${file}</code><i><b style="width:${(total+dots)*100/max}%"></b></i><span>${total||'—'}</span><span>${dots||'—'}</span>${icon('right',16)}</button>`).join('')}</section>
    <div class="note"><h3>如何理解改版前参照</h3><p>页面使用固定示例数据和改版前的组件生成静态画面，部分弹窗、画布及其展开状态按现有结构还原。控件对比展示原用法或排列示意。目录中的页面包括操作步骤、弹窗、错误及空状态。可复用控件按用途归类，同类重复项共享一份样例。</p></div>`
}
function summary() {
  const list=Object.keys(saved)
  const total=list.filter(k=>pages[k]).length
  const back=shortcut(lastPage,'继续比较页面')+shortcut(lastPart,'继续比较控件')
  return `<h1>我的选择</h1><p>${list.length?'已选 '+total+' 个页面和 '+(list.length-total)+' 个控件。可逐项补充理由，点击方案名返回预览。':'点击方案旁的星标，记录你希望保留的页面布局和控件。'}</p>
    <div class="summary-actions"><button class="action" data-export ${list.length?'':'disabled'}>${icon('download',16)}导出选择清单</button><div class="refs">${back}</div></div>
    <p>${persistent?'选择和备注保存在本机浏览器中。':'此浏览器仅临时保留选择，请在离开前导出。'}</p>
    ${list.map(k=>{
      const it=items[k],{v,note}=saved[k]
      return `<article class="saved-item"><div><small>${elements[k]?'控件':'页面'} / ${it.name}</small><button class="variant" data-example="${k}/${v}">${tag(v)}${named(v)}${icon('open',15)}</button></div>
        <textarea rows="2" data-note="${k}" placeholder="希望保留或调整的细节" aria-label="${it.name}备注">${esc(note)}</textarea>
        <button class="plain" data-remove="${k}" aria-label="移除${it.name}">${icon('close',16)}移除</button></article>`
    }).join('')}`
}
function download(){
  const content=['# VibeKanban 界面选择清单','依据改版前 bcef467 的离线设计评审生成。']
  for(const [title,ids] of [['页面与场景',pageIds],['控件与信息',partIds]]){
    const picked=ids.filter(k=>saved[k])
    if(!picked.length)continue
    content.push('## '+title)
    for(const k of picked){
      const {v,note}=saved[k]
      content.push('### '+items[k].name+'　'+letter(v)+' '+named(v),'评审位置 `#'+k+'/'+v+'`')
      if(note.trim())content.push(note.trim())
    }
  }
  const link=document.createElement('a')
  link.href=URL.createObjectURL(new Blob([content.join('\n\n')+'\n'],{type:'text/markdown;charset=utf-8'}))
  link.download='VibeKanban-界面选择.md'
  link.click()
  setTimeout(()=>URL.revokeObjectURL(link.href),1000)
}
function route(k,choice=selected,full=document.body.classList.contains('focus')) {
  sheet.close()
  if(!k)return
  const hash='#'+k+(items[k]&&choice?'/'+choice+(full?'/full':''):'')
  if(location.hash!==hash)history.pushState(null,'',hash)
  readLocation()
}
function readLocation() {
  let [k,which='',view]=location.hash.slice(1).split('/')
  if(!Object.hasOwn(items,k)&&k!=='audit'&&k!=='picks')k='board'
  const changed=k!==id, oldMode=mode
  id=k
  const article=!items[k]
  if(!article){
    part=Boolean(elements[id])
    if(part)lastPart=id
    else if(pages[id])lastPage=id
    selected=/^[abcder]{1,2}$/.test(which)?[...new Set(which)].join(''):''
    mode=selected.length===1?'single':selected?'pair':''
    if(selected.length===1)lastDesign=selected
    if(mode==='pair')lastPair=selected
  }
  document.title=(article?id==='picks'?'我的选择':'设计依据':items[id].name)+' | VibeKanban 设计评审'
  if(mode!==oldMode){
    document.body.classList.toggle('zoomed',Boolean(mode))
    document.body.classList.remove('show-library','compact')
  }
  document.body.classList.remove('menu')
  document.body.classList.toggle('focus',!article&&!!mode&&view==='full')
  document.body.classList.toggle('reading',article)
  $('#compare').hidden=article
  $('#article').hidden=!article
  header()
  if(article){
    for(const v of variants)panels[v].querySelector('iframe').contentDocument.querySelectorAll('audio,video').forEach(el=>el.pause())
    $('#article').innerHTML=id==='picks'?summary():rationale()
    $('main').scrollTop=0
    return
  }
  if(changed)search.value=''
  renderLibrary(changed)
  drawComparison()
  if(changed||mode!==oldMode)$('#canvas').scrollTop=0
}
function chooseDesign(v) {
  route(id,v)
}
function previewChanged(v,target) {
  if(!items[id]||selected&&!selected.includes(v))return
  // 同步对比对象，表单、拖动位置与执行结果由各方案独立保存。
  const from=panels[v].querySelector('iframe').contentWindow.demo.state
  for(const other of variants){
    if(other===v)continue
    const demo=panels[other].querySelector('iframe').contentWindow.demo
    if(!demo)continue
    if(demo.state.project!==from.project)demo.activateProject(from.project,from.projectPaths[from.project])
    const s=demo.state
    if(pages[target]?.group===0&&s.tasks.some(t=>t.id===from.taskId))s.taskId=from.taskId
    if(target==='newTask')s.newStatus=from.newStatus
    if(pages[target]?.group===2){s.fIndex=from.fIndex;s.recent=from.recent?.slice()}
    if(target.startsWith('run')&&(from.runId??842)<=842){s.runId=from.runId;s.flStep=from.flStep}
    if(pages[target]?.group===6&&(from.flBP??0)<3){s.flBP=from.flBP;s.flNode=from.flNode}
    if(s.page===target)demo.paint()
  }
  route(target,selected)
}
function step(n){
  const list=activeIds()
  const k=list[list.indexOf(id)+n]
  if(k)route(k)
}
function setMode(to){
  if(to===mode)return
  if(to==='pair'){
    rightSlot=1
    route(id,selected?selected+([...lastPair,...variants].find(v=>v!==selected)):lastPair)
  }else route(id,to==='single'?(selected[0]||lastDesign):'')
}
function replacePanel(v){
  if(mode!=='pair')return chooseDesign(v)
  if(selected.includes(v)){
    rightSlot=selected.indexOf(v)
    return drawTools()
  }
  const pair=selected.split('')
  pair[rightSlot]=v
  route(id,pair.join(''))
}
function libraryToggle(){
  const b=document.body.classList
  if(!narrow.matches&&mode){
    b.remove('compact')
    b.toggle('show-library')
  }else b.toggle(narrow.matches?'menu':'compact')
  renderLibrary(true)
}
function focusToggle(){
  route(id,selected,!document.body.classList.contains('focus'))
}
$('#symbol').innerHTML=logo
$('#lookup span').innerHTML=icon('search',16)
$('#collapse').innerHTML=icon('dock',18)+'<span>目录</span>'
$('#help').insertAdjacentHTML('afterbegin',icon('info',16))
$('#help').setAttribute('aria-label','使用说明')
$('#help').onclick=help
$('#picks').onclick=()=>route('picks')
$('#collapse').onclick=libraryToggle
$('#shade').onclick=libraryToggle
$('#related').onclick=()=>{
  if(part)return route(elements[id].page)
  dialog(items[id].name+'的相关控件','<div class="refs">'+routeList(byPage(id))+'</div>')
}
search.oninput=()=>renderLibrary()
search.onkeydown=e=>{
  if(e.key==='Enter'&&!e.isComposing)directory.querySelector('[data-route]')?.click()
  if(e.key==='Escape'){search.value='';renderLibrary(true);search.blur()}
}
sheet.addEventListener('click',e=>{
  if(e.target!==sheet)return
  const r=sheet.getBoundingClientRect()
  if(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom)sheet.close()
})
document.addEventListener('click',ev=>{
  const el=ev.target.closest('button')
  if(!el)return
  const d=el.dataset
  if(d.route){
    if(d.route==='picks'||d.route==='audit')return route(d.route)
    if((id==='audit'||id==='picks')&&el.closest('#article,dialog'))return route(d.route,'',false)
    return route(d.route)
  }
  if(d.folderKey){
    if(expanded.has(d.folderKey))expanded.delete(d.folderKey)
    else expanded.add(d.folderKey)
    renderLibrary()
    directory.querySelector('[data-folder-key="'+d.folderKey+'"]').focus({preventScroll:true})
  }
  if(d.step)step(Number(d.step))
  if('mode'in d)setMode(d.mode)
  if('close'in d)sheet.close()
  if(d.zoom)chooseDesign(d.zoom)
  if(d.show)replacePanel(d.show)
  if('slot'in d){rightSlot=+d.slot;drawTools()}
  if(d.context)route(elements[id].page,d.context)
  if(d.compare){
    if(!mode){
      rightSlot=1
      route(id,d.compare+(d.compare==='a'?'d':'a'))
      toast('点击上方方案可替换右侧，点已选方案可指定替换位置。')
    }else chooseDesign(d.compare)
  }
  if(d.save)togglePick(d.save)
  if('focus'in d)focusToggle()
  if('reset'in d){
    for(const v of selected)if(v!=='r')loadDemo(v)
    toast('已重置当前可见方案的示例数据')
  }
  if(d.file)filesSheet(d.file)
  if(d.example){
    const [k,v]=d.example.split('/')
    route(k,v,false)
  }
  if(d.remove){
    delete saved[d.remove]
    persist()
    header()
    $('#article').innerHTML=summary()
  }
  if('export'in d)download()
})
$('#article').addEventListener('input',e=>{
  const key=e.target.dataset.note
  if(key){
    saved[key].note=e.target.value
    persist()
  }
})
document.addEventListener('keydown',e=>{
  if(e.isComposing||e.metaKey||e.altKey||e.ctrlKey||sheet.open||e.target.closest('input,textarea,[contenteditable]'))return
  if(e.key==='?'||e.key==='F1'){e.preventDefault();return help()}
  if(!items[id])return
  if(e.key==='Escape'){
    if(document.body.classList.contains('menu'))libraryToggle()
    else if(document.body.classList.contains('focus'))focusToggle()
    else if(mode)setMode('')
  }
  if(e.key==='/'){
    e.preventDefault()
    document.body.classList.remove('compact','focus')
    document.body.classList.add('show-library')
    document.body.classList.toggle('menu',narrow.matches)
    drawTools()
    search.focus()
  }
  if(e.key==='ArrowLeft'||e.key==='ArrowRight'){e.preventDefault();step(e.key==='ArrowLeft'?-1:1)}
  if(/^[1-5]$/.test(e.key))chooseDesign(variants[Number(e.key)-1])
})
window.addEventListener('popstate',readLocation)
narrow.addEventListener('change',()=>document.body.classList.remove('menu','compact'))
Object.keys(options).forEach(initPanel)
readLocation()
