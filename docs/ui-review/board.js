const symbols=['todo','running','done']
const workPage=(id,v,s)=>{
  if(['board','list','archive','emptyBoard'].includes(id))return boardPage(id,v,s)
  if(pages[id].group===2)return filePage(id,v,s)
  return projectPage(id,v,s)
}
function taskAction(t,target,html,cls='',name=''){
  return `<button class="${cls}" data-task="${t.id}" data-dest="${target}"${name?' title="'+esc(name)+'" aria-label="'+esc(name)+'"':''}>${html}</button>`
}
function taskLabel(t) {
  const tone={'待回答':'warn','执行中':'info','受阻':'bad'}[t.progress]
  if(t.progress==='待回答')return taskAction(t,'answer',icon('inbox',14)+'回答请求','btn mini wb-ask')
  return t.progress?taskAction(t,'run',icon('network',14)+esc(t.progress),'wb-progress '+(tone||''),'查看执行'):''
}
function boardCard(t,v,compact=false) {
  const num=`<span class="mono wb-number">#${t.id}</span>`
  const desc=t.content?`<span class="wb-desc">${esc(t.content)}</span>`:''
  const head=`<span class="wb-name">${esc(t.title)}</span>`
  const edit=taskAction(t,'editTask',icon('edit',14),'wb-control','编辑任务')
  const op=taskAction(t,'trigger',icon('bolt',15),'wb-control','执行任务操作')
  const tools=`<span class="wb-tools">${edit}${op}</span>`
  const time=`<time>${esc(t.time)}</time>`
  const actionable=taskLabel(t)
  let body=`<div class="row spread">${num}${tools}</div>${taskAction(t,'task',head+desc,'wb-link')}<div class="row spread">${actionable||time}${actionable?time:''}</div>`
  if(v==='b')body=`<div class="row spread">${num}${time}</div>${taskAction(t,'task',head,'wb-link')}<div class="row spread">${actionable||taskAction(t,'task',icon('file',14)+' 详情','wb-view')}${tools}</div>`
  if(v==='c')body=num+taskAction(t,'task',head+desc,'wb-link')+`<div class="wb-activity">${actionable}</div>`+time+tools
  if(v==='d')body=`<div class="row spread">${num}${actionable||time}</div>${taskAction(t,'task',head,'wb-link')}${t.progress==='待回答'?'<p class="wb-question">需要确认订单导出范围</p>':desc}<div class="row spread">${taskAction(t,'task','查看详情','wb-view')}${tools}</div>`
  if(v==='e'||compact)body=`<div class="row spread">${num}${time}</div>${taskAction(t,'task',head+desc,'wb-link')}<div class="row spread">${actionable}${tools}</div>`
  return `<article class="wb-card${t.progress==='待回答'?' needs-answer':''}" draggable="true" data-card="${t.id}">${body}</article>`
}
function taskRows(tasks,v,archive=false) {
  const row=t=>{
    const index=stages.indexOf(t.status)
    const id=`<span class="mono wb-number">#${t.id}</span>`
    const task=taskAction(t,'task',id+`<strong>${esc(t.title)}</strong>`,'wb-row-title')
    const stage=`<span class="wb-row-stage stage-${index}">${icon(symbols[index],15)}${esc(t.status)}</span>`
    const controls=archive?`<button data-restore="${t.id}" class="btn mini">${icon('undo',14)}恢复</button>`:taskAction(t,'editTask',icon('edit',15),'wb-control','编辑任务')
    const more=`<span class="wb-row-run">${taskLabel(t)||'<span class="muted">—</span>'}</span><time>${esc(t.time)}</time>${controls}`
    return `<div class="wb-row">${v==='b'?stage+task:task+stage}${more}</div>`
  }
  const headings=`<div class="wb-row wb-columns">${v==='b'?'<span>任务状态</span><span>编号与标题</span>':'<span>编号与标题</span><span>任务状态</span>'}<span>执行</span><span>更新</span><span>操作</span></div>`
  if(v==='c'||v==='d')return `<div class="wb-table">${stages.map((name,i)=>{
    const subset=tasks.filter(t=>t.status===name)
    return !subset.length?'':`<h3 class="row stage-${i}">${icon(symbols[i])}${name}<small>${subset.length}</small></h3>${subset.map(row).join('')}`
  }).join('')}</div>`
  return `<div class="wb-table">${headings}${tasks.map(row).join('')}</div>`
}
function boardPage(id,v,s) {
  const archive=id==='archive'
  const create=btn('新建任务','newTask','plus','primary')
  const project=btn('项目盘点','projectTrigger','bolt',v==='c'?'ghost':'')
  const toolset=btn('管理操作','operations','grid','ghost')
  const headings={a:'任务看板',b:'任务看板',c:'任务清单',d:'任务进度',e:'任务收件箱'}
  const header=title(archive?'已归档':id==='list'?'任务列表':headings[v],archive?btn('返回看板','board','left'):toolset+project+create)
  const views=tabs([['board',({c:'按状态分组',e:'收件箱'})[v]||'看板'],['list','列表'],['archive','已归档']],id)
  const search=`<label class="wb-search">${icon('search',16)}<input type="search" value="${esc(s.query||'')}" aria-label="搜索任务" data-task-search placeholder="搜索标题、内容或编号"><kbd>/</kbd></label>`
  const bar=`<div class="wb-bar">${views}${search}</div>`
  if(id==='emptyBoard')return title('任务看板',create)+`<div class="wb-empty-layout">${[0,1,2].map(i=>`<div class="stage-${i} wb-lane"><h3 class="row">${icon(symbols[i])}${stages[i]}</h3><p class="muted">${['写下第一个需求，或从现有项目盘点。','移到这里的任务将显示执行进度。','完成后可查看成果或归档。'][i]}</p>${i===0?`<div class="row">${project}${btn('打开示例看板','board','','ghost')}</div>`:''}</div>`).join('')}</div>`
  return `<div class="wb">${header}${bar}<div id="wb-results">${boardResults(id,v,s)}</div></div>`
}
function boardResults(id,v,s) {
  const archived=id==='archive'
  const query=(s.query||'').trim().toLowerCase().replace(/^vk-/,'#')
  const tasks=s.tasks.filter(t=>t.archived===archived&&('#'+t.id+' '+t.title+' '+t.content).toLowerCase().includes(query))
  if(!tasks.length)return `<div class="wb-empty panel stack">${icon(query?'search':archived?'inbox':'board',34)}<h2>${query?'没有匹配的任务':archived?'暂无归档任务':'还没有任务'}</h2>${query?btn('清除搜索','@query='):archived?btn('返回看板','board'):btn('新建任务','newTask','plus','primary')}</div>`
  if(id!=='board') return taskRows(tasks,v,archived)
  const buckets=stages.map(stage=>tasks.filter(t=>t.status===stage))
  const lane=(items,i)=>{
    const head=`<div class="wb-lane-head">${v==='c'?'<b>0'+(i+1)+'</b>':icon(symbols[i])}<h3>${stages[i]}</h3><span>${items.length}</span><button data-create="${i}" aria-label="添加${stages[i]}任务" title="添加${stages[i]}任务">${icon('plus',17)}</button></div>`
    return `<section class="wb-lane stage-${i}" data-lane="${i}">${head}<div class="wb-cards">${items.map(t=>boardCard(t,v)).join('')||'<p class="muted small">暂无任务</p>'}</div></section>`
  }
  if(v==='e'){
    const focus=tasks.find(t=>t.progress==='待回答')||tasks.find(t=>t.status==='进行中')||tasks[0]
    const active=tasks.find(t=>t.id===s.wbSelected)||focus
    const stage=taskStage(active.status,(_,i)=>`data-task="${active.id}" data-move="${i}"`)
    const waiting=active.progress==='待回答'
    const decision=waiting?`<section class="wb-decision stack"><div class="row spread"><h3 class="row">${icon('inbox')}请选择导出范围</h3>${taskAction(active,'answer','查看请求','wb-view')}</div>
      ${choice('wbAnswer',['当前筛选结果','全部订单'])}
      <div class="row spread"><small>${s.wbAnswer==='全部订单'?'忽略筛选条件，导出所有订单。':'保留当前筛选条件和排序。'}</small><button class="btn primary" data-submit-answer>${icon('check',16)}提交答复</button></div></section>`:''
    const info=active.id===128&&s.tkAnswers?.answer?`<p class="muted small">已答复　${esc(s.tkAnswers.answer)}</p>`:''
    const right=`<section class="wb-focus panel stack"><div class="row spread"><div class="row"><span class="wb-number">#${active.id}</span>${waiting?badge('待回答','warn'):taskLabel(active)}</div><time>${esc(active.time)}更新</time></div>
      <h2>${esc(active.title)}</h2><p>${esc(active.content)}</p>
      <div class="wb-state"><b>任务状态</b>${stage}</div>${decision}${info}
      <div class="row">${taskAction(active,'task',icon('file',15)+'查看详情','btn')}${taskAction(active,'editTask',icon('edit',15)+'编辑任务','btn ghost')}${taskAction(active,'trigger',icon('bolt',15)+'任务操作','btn ghost')}</div></section>`
    return `<div class="wb-inbox"><div class="wb-queue">${[1,0,2].map(i=>`<h3 class="row stage-${i}">${icon(symbols[i])}${stages[i]}<small>${buckets[i].length}</small></h3>`+buckets[i].map(t=>`<button class="wb-pick" data-pick="${t.id}" aria-pressed="${t===active}"><span class="wb-number">#${t.id}</span><strong>${esc(t.title)}</strong>${t.progress?badge(t.progress,t.progress==='待回答'?'warn':'info'):'<time>'+esc(t.time)+'</time>'}</button>`).join('')).join('')}</div>${right}</div>`
  }
  const lanes=`<div class="wb-lanes">${buckets.map(lane).join('')}</div>`
  if(v==='d'){
    const pending=tasks.find(t=>t.progress==='待回答'&&!s.flStop842)
    if(!pending)return lanes
    return `<div class="wb-trail"><button data-run="842" class="btn mini ghost">${icon('network',16)}导出确认 <b>#842</b></button><span class="stage-2">${icon('done',16)}已分析筛选条件</span>${icon('arrow',15)}${btn('选择导出范围','answer','inbox','mini wb-ask')}${icon('arrow',15)}<span>生成文件</span></div>${lanes}`
  }
  if(v==='b'){
    const history={store:[[842,'10:36','导出确认',s.tkAnswers?.answer?'执行中':'待回答','确认 CSV 导出范围'],[841,'10:32','默认开发','执行中','调用开发代理'],[840,'10:26','项目盘点',s.tkAnswers?.answerMany?'执行中':'待回答','挑选任务建议']],
      docs:[[831,'10:36','默认开发','执行中','整理文档']],components:[[830,'09:40','默认开发','已失败','测试组件']]}
    const recent=[...(s.tkRuns||[]).map(r=>[r.num,r.time,r.graph,r.status,r.step]),...history[s.projectKind]||[]].slice(0,3)
    const bottom=`<div class="wb-output"><div class="row spread"><b class="row">${icon('terminal',16)}最近执行</b>${btn('查看全部','history','right','ghost mini')}</div>
      ${recent.map(([id,at,name,status,desc])=>`<button data-run="${id}"><time>${at}</time><span class="mono">#${id}</span>${badge(s['flStop'+id]?'已停止':status,s['flStop'+id]?'':status==='执行中'?'info':status==='已失败'?'bad':'warn')}<span>${esc(name)}</span><span>${esc(desc)}</span></button>`).join('')||'<p class="muted">暂无执行记录</p>'}</div>`
    return lanes+bottom
  }
  return lanes
}
document.addEventListener('input',e=>{
  if(!e.target.matches('[data-task-search]'))return
  state.query=e.target.value
  $('#wb-results').innerHTML=boardResults(state.page,variant,state)
})
document.addEventListener('click',e=>{
  if(e.target.closest('[data-submit-answer]')){
    submitExportAnswer(state.wbAnswer||'当前筛选结果')
    state.wbSelected=128
    paint()
    return notice('已提交，导出继续执行')
  }
  const b=e.target.closest('[data-task],[data-create],[data-restore],[data-pick],[data-run]')
  if(!b)return
  const d=b.dataset
  if(d.create){state.newStatus=stages[d.create];return go('newTask')}
  if(d.restore){state.tasks.find(t=>t.id===+d.restore).archived=false;paint();return notice('已恢复到原来的任务列')}
  if(d.pick){state.taskId=state.wbSelected=+d.pick;paint();return}
  if(d.run){state.runId=+d.run;state.flStep=null;return go('run')}
  state.taskId=+d.task
  if(d.move){state.wbSelected=state.taskId;currentTask().status=stages[d.move];currentTask().time='刚刚';return paint()}
  if(d.dest==='run') state.runId=state.tkRuns?.find(r=>r.task===state.taskId)?.num||({128:842,125:833,82:831,59:830}[state.taskId]||841)
  go(d.dest)
})
let moving
document.addEventListener('dragstart',e=>{
  const card=e.target.closest('[data-card]')
  if(!card)return
  moving=+card.dataset.card
  e.dataTransfer.setData('text/plain',card.dataset.card)
  card.classList.add('wb-moving')
})
function clearOver() {
  document.querySelectorAll('.wb-over,.wb-before').forEach(x=>x.classList.remove('wb-over','wb-before'))
}
document.addEventListener('dragover',e=>{
  if(!moving)return
  clearOver()
  const lane=e.target.closest('[data-lane]')
  if(!lane)return
  e.preventDefault()
  lane.classList.add('wb-over')
  const before=Array.from(lane.querySelectorAll('[data-card]:not(.wb-moving)')).find(x=>e.clientY<x.getBoundingClientRect().top+x.offsetHeight/2)
  before?.classList.add('wb-before')
})
document.addEventListener('drop',e=>{
  const lane=e.target.closest('[data-lane]')
  if(!moving||!lane)return
  e.preventDefault()
  const t=state.tasks.splice(state.tasks.findIndex(x=>x.id===moving),1)[0]
  t.status=stages[lane.dataset.lane];t.time='刚刚'
  const before=lane.querySelector('.wb-before')
  state.tasks.splice(before?state.tasks.findIndex(x=>x.id===+before.dataset.card):state.tasks.length,0,t)
  moving=null
  paint()
  notice('已移动任务 #'+t.id)
})
document.addEventListener('dragend',()=>{
  moving=null
  clearOver()
  $('.wb-moving')?.classList.remove('wb-moving')
})
