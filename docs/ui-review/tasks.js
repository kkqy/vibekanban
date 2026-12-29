// 看板和待处理队列共用导出请求，提交后分别留在各自的工作区。
function submitExportAnswer(value) {
  state.tkAnswers ||= {}
  state.tkAnswers.answer=value
  state.pending--
  const task=state.tasks.find(x=>x.id===128)
  if(task)task.progress='执行中'
}

// 任务、交互请求和执行共用当前项目的记录。每次渲染只保留当前页的操作。
function taskPage(id, v, s) {
  const t = currentTask()
  const answers = s.tkAnswers ||= {}
  const actions = taskPage.actions = {}
  const store = s.projectKind==='store'
  const pending = store ? ['answer','answerMany'].filter(key => !answers[key]) : []
  const block = html => `<div class="tk-stack">${html}</div>`
  const box = html => `<section class="tk-box tk-stack">${html}</section>`
  const hint = text => `<p class="muted small">${esc(text)}</p>`
  const row = (html,spread=false) => `<div class="row${spread?' spread':''}">${html}</div>`
  const meta = entries => `<dl class="tk-meta">${entries.map(([key,val])=>`<dt>${key}</dt><dd>${val}</dd>`).join('')}</dl>`
  const link = (txt,target,im='') => btn(txt,target,im,'mini ghost')
  const head = (name,glyph,number='') => `<h3 class="tk-heading">${v==='c' && number ? `<span class="tk-num">${number}</span>` : icon(glyph,17)}${esc(name)}</h3>`
  const pre = value => `<pre class="tk-pre">${esc(typeof value==='string'?value:JSON.stringify(value,null,2))}</pre>`
  const fold = (text,html,open=false) => `<details class="tk-fold" ${open?'open':''}><summary>${esc(text)}</summary>${html}</details>`
  const empty = (name,desc='',more='') => `<div class="tk-empty">${icon('inbox',26)}<b>${esc(name)}</b>${hint(desc)}${more}</div>`
  function act(name,key,callback,glyph='',style='') {
    actions[key]=callback
    return `<button class="btn ${style}" type="button" data-tk="${key}">${glyph?icon(glyph,16):''}${esc(name)}</button>`
  }
  function split(body,side) {
    const mode={b:'tk-tree',c:'tk-sheet',e:'tk-desk'}[v]||''
    const left=v==='b'||v==='e'
    return `<div class="tk-split ${mode}"><div>${left?side:body}</div><div>${left?body:side}</div></div>`
  }
  function queue(html){
    return `<div class="tk-queue" data-scroll="tk-${id}">${html}</div>`
  }
  function taskQueue(){
    const draft=id==='newTask', archived=!draft&&t.archived
    const tasks=s.tasks.filter(x=>!!x.archived===archived)
    const items=tasks.map(x=>{
      actions['select'+x.id]=()=>{
        s.taskId=x.id
        if(id==='task'||id==='editTask')paint()
        else go('task')
      }
      return `<button class="tk-message" data-tk="select${x.id}" aria-pressed="${!draft&&x===t}"><span>#${x.id}　${stateMark(x.progress||x.status)}　${esc(x.time)}</span><b>${esc(x.title)}</b></button>`
    })
    if(draft)items.unshift(`<div class="tk-message" aria-current="true"><span>新建任务</span><b data-tk-preview>${esc(s.inputs.tkTitleNew||'任务标题')}</b></div>`)
    return box(row(head((archived?'已归档':'任务队列')+' '+tasks.length,'list')+(draft?'':link('新建','newTask','plus')),true)+queue(items.join('')))
  }
  function path(items,selected=1) {
    return `<div class="tk-path">${items.map((text,i)=>`<span class="${i===selected?'tk-now':i<selected?'tk-past':''}"><i>${i<selected?icon('check',15):i+1}</i>${esc(text)}</span>`).join('')}</div>`
  }
  function tones(status) {
    return ['受阻','已失败','失败'].includes(status)?'bad':['等待交互','等待','排队','等待执行','待回答'].includes(status)?'warn':status==='已完成'?'ok':['已停止','未完成'].includes(status)?'':'info'
  }
  function stateMark(status) {return badge(status,tones(status))}
  function statusBar(status,update) {
    return taskStage(status,(stage,i)=>{
      actions['stage'+i]=()=>{update(stage);paint();document.querySelector('[data-tk=stage'+i+']').focus({preventScroll:true})}
      return `data-tk="stage${i}"`
    })
  }
  function taskLink(num,full=false) {
    const task=s.tasks.find(x=>x.id===num)
    if(!task) return `<small class="muted">#${num} 已删除</small>`
    return act('#'+num+(full?' '+task.title:''),'task'+num,()=>{s.taskId=num; go('task')},'file','mini ghost tk-wrap')
  }
  const historyRows = (store ? [
    [842,'导出确认',3,128,answers.answer?'执行中':'等待交互','10:36','选择导出范围',4],
    [841,'默认开发',6,127,'执行中','10:32','调用开发代理',3],
    [840,'项目盘点',2,0,answers.answerMany?'执行中':'等待交互','10:26','挑选任务建议',5],
    [839,'默认开发',6,127,'已失败','09:55','调用开发代理',3],
    [838,'默认开发',6,126,'已完成','09:46','移动任务',5],
    [837,'默认开发',6,128,'已停止','09:38','调用开发代理',3],
    [836,'项目盘点',2,0,'已失败','17:41','读取需求文档',2],
    [835,'导出确认',3,128,'已完成','15:23','生成预览',5],
    [834,'默认开发',6,128,'已完成','15:23','整理结果',5],
    [833,'默认开发',6,125,'等待执行','15:22','启动代理',3],
  ] : s.projectKind==='docs' ? [[831,'默认开发',6,82,'执行中','10:36','整理文档',3]]
    : s.projectKind==='components' ? [[830,'默认开发',6,59,'已失败','09:40','测试组件',3]]
    : []).map(([num,graph,ver,task,status,time,step,no])=>({num,graph,ver,task,status,time,step,no,date:store&&num<=836?'2026-12-28':'2026-12-29'}))
  const runs = [...(s.tkRuns||[]),...historyRows].map(r=>s['flStop'+r.num]?{...r,status:'已停止'}:r)
  const runFor = num=>runs.find(x=>x.num===num)
  function openRun(num,step=null){
    s.runId=num
    s.tkEvent=({841:839,834:835})[num]||num
    s.flStep=step
    go('run')
  }
  function runBtn(num,text='查看执行',style='mini ghost') {
    return act(text,'run'+num,()=>openRun(num),'network',style)
  }
  function runRow(r,select=false,active=false) {
    const key=(select?'pickRun':'run')+r.num
    actions[key]=()=>{
      if(!select)return openRun(r.num)
      s.tkActive=r.num
      paint()
      document.querySelector('[data-tk='+key+']').focus({preventScroll:true})
    }
    const stamp=(r.date.endsWith('28')?'昨天 ':'')+r.time
    const scope=r.task?'任务 #'+r.task:'项目操作'
    const name=`<b>${esc(r.graph)} <small class="muted mono">v${r.ver}</small></b>`
    const num=`<span class="mono tk-id">#${r.num}</span>`
    const retry=r.num===841?'重试 ':r.num===835?'入口 1 ':r.num===834?'入口 2 ':''
    let content=num+name+`<span>${retry}${scope}</span><time>${stamp}</time>`+stateMark(r.status)
    if(v==='b') content=num+stateMark(r.status)+name+`<span>${retry}${scope}</span><time>${stamp}</time>`
    if(v==='c') content=`<time>${stamp}</time><span>${name}　${num}</span><span>${retry}${scope}</span>`+stateMark(r.status)
    if(v==='d') content=`<span>${num}　${name}</span><span>${retry}${scope}</span>${icon('arrow',15)}<span>${r.step}</span>${stateMark(r.status)}<time>${stamp}</time>`
    if(v==='e') content=`<span class="tk-stack">${name}<small class="muted">${num}　${retry}${scope}　${stamp}</small></span>${stateMark(r.status)}`
    return `<button class="tk-run" data-tk="${key}" ${active?'aria-current="true"':''}>${content}</button>`
  }
  function runList(list,inspect=false) {
    if(!list.length) return empty('暂无执行记录','可更换筛选条件，或在看板上触发操作。')
    if(v==='e'&&inspect){
      const r=list.find(x=>x.num===s.tkActive)||list[0]
      const side=box(head('执行队列','history')+queue(list.map(x=>runRow(x,true,x===r)).join('')))
      const context=meta([['所属项目',esc(s.project)],['蓝图',esc(r.graph)+' v'+r.ver],['触发时间',r.date+' '+r.time],['最近步骤',r.no+'　'+r.step],['关联',r.task?taskLink(r.task,true):'项目操作']])
      const event=act('查看触发事件','source',()=>{s.tkEvent=({841:839,834:835})[r.num]||r.num;go('event')},'bolt')
      return split(box(row(head('执行 #'+r.num,'network')+stateMark(r.status),true)+context+(r.args?pre(r.args):'')+row(runBtn(r.num,'打开执行画布','primary')+event)),side)
    }
    return `<div class="tk-runs">${list.map(r=>runRow(r)).join('')}</div>`
  }
  function editor(){
    const edit=id==='editTask', key=edit?t.id:'New'
    const tkTitle='tkTitle'+key, tkBody='tkBody'+key, tkStage='tkStage'+key
    const status=s[tkStage] || (edit?t.status:s.newStatus||stages[0])
    const name=edit?'编辑任务':'新建任务'
    const titleText=s.inputs[tkTitle]??(edit?t.title:'')
    const contentText=s.inputs[tkBody]??(edit?t.content:'')
    const auto=edit?'修改后，蓝图可响应内容或状态变化。':s.flEnabled1===false?'默认开发已停用，任务将留在所选列。':status==='未完成'?'默认开发会接手新任务，开始时移至「进行中」。':'默认开发只接手新建的未完成任务。'
    const titleField=field(v==='c'?'01　任务标题':'任务标题',`<input required data-tk-title name="${tkTitle}" value="${esc(titleText)}" placeholder="用一句话说明要完成的工作">`)
    const bodyField=field(v==='c'?'02　任务内容':'任务内容',`<textarea rows="${v==='b'?10:6}" data-tk-body name="${tkBody}" placeholder="写下需求、限制和验收方式">${esc(contentText)}</textarea>`)
    const stage=block(head(v==='c'?'任务状态':'所在列','board','03')+statusBar(status,x=>s[tkStage]=x))
    function finish(save){
      if(save){
        const input=document.querySelector('[data-tk-title]')
        const data={title:input.value.trim(),content:document.querySelector('[data-tk-body]').value,status,time:'刚刚'}
        if(!data.title){input.setCustomValidity('请填写任务标题'); input.reportValidity(); return}
        if(edit) Object.assign(t,data)
        else {
          s.taskId=Math.max(0,...s.tasks.map(x=>x.id))+1
          s.tasks.unshift({...data,id:s.taskId,archived:false,progress:''})
          s.wbSelected=s.taskId
          s.query=''
        }
      }
      delete s.inputs[tkTitle];delete s.inputs[tkBody];delete s[tkStage]
      if(!edit) s.newStatus=''
      go(edit?'task':'board')
      if(save) notice(edit?'任务已更新':'已在「'+s.project+'」创建任务')
    }
    const footer=row(`<small class="muted">Ctrl / ⌘ + Enter</small>`+row(act('取消','dismiss',()=>finish(false),'','ghost')+act(edit?'保存修改':'创建任务','saveTask',()=>finish(true),edit?'save':'plus','primary')),true)
    const preview=box(row(head('看板预览','board')+stateMark(status),true)+`<b class="tk-preview" data-tk-preview>${esc(titleText||'任务标题')}</b><p class="muted tk-prose" data-tk-summary>${esc(contentText||'')}</p>`+hint(auto)+link('查看蓝图','blueprints','network'))
    let body=split(box(titleField+bodyField+stage+footer),preview)
    if(v==='b') body=split(box(titleField+bodyField+footer),box(head('任务属性','settings')+meta([['项目',esc(s.project)],['任务',edit?'#'+key:'待创建']])+stage+hint(auto)+link('管理蓝图','blueprints','network')))
    if(v==='c') body=split(box(titleField+bodyField+footer),block(box(stage)+preview))
    if(v==='d') body=split(block(path([edit?'编辑内容':'录入需求',status,edit?'保存修改':status==='未完成'&&s.flEnabled1!==false?'触发默认开发':'加入看板'])+box(titleField+bodyField+footer)),block(box(stage)+preview))
    if(v==='e') body=split(box(titleField+bodyField+stage+hint(auto)+footer),taskQueue())
    return title(name,link(edit?'返回详情':'返回看板',edit?'task':'board','left'),s.project+(edit?' / #'+key:''))+body
  }
  function detail(){
    const list=runs.filter(x=>x.task===t.id), sample=store&&t.id===128
    const menu=[['task','详情'],['taskRuns','执行 '+list.length],['delivery','成果 '+(sample?3:0)],['sessions','会话 '+(sample?2:0)]]
    if(sample||id==='legacy') menu.push(['legacy','旧版记录'])
    const top=title(t.title,link('返回看板','board','left')+btn('编辑','editTask','edit'),s.project+' / #'+t.id+(t.archived?' / 已归档':''))
    const bar=statusBar(t.status,status=>{t.status=status;t.time='刚刚';notice('已移至「'+status+'」')})
    const tools=row(act(t.archived?'恢复任务':'归档任务','archive',()=>{
      t.archived=!t.archived; go(t.archived?'archive':'board');notice(t.archived?'已归档，原任务状态已保留':'任务已恢复')
    },'inbox','mini')+btn('删除','deleteTask','trash','danger mini'),true)
    const info=meta([['当前项目',esc(s.project)],['创建时间',t.id>128?esc(t.time):'12 月 28 日 15:22'],['最近更新',esc(t.time)],...(t.status==='已完成'?[['完成时间',esc(t.time)]]:[]),...(t.archived?[['归档时间',esc(t.time)]]:[])])
    const stats=box(head('任务状态','board','02')+bar+info+tools)
    const requirement=box(head('任务内容','file','01')+`<p class="tk-text">${esc(t.content||'还没有补充说明').replace(/\*\*([^*]+)\*\*/g,'<strong>$1</strong>')}</p>`+row(act('导出确认','export',()=>{s.tkTaskOp='导出确认';go('trigger')},'bolt')+link('全部任务操作','trigger','list')))
    const waiting=sample&&!answers.answer&&!s.flStop842
    const alert=waiting?`<div class="tk-callout row spread">${block(row(icon('inbox')+'<b>请选择导出范围</b>')+hint('执行 #842 在等你回答。'))}${btn('现在回答','answer','arrow','primary')}</div>`:''
    const sessions=[['功能开发','Codex','98eb47a2','10:36',''],['代码审查','Claude Code','ba6383d4','昨天 16:42','目录已变更，无法续接']]
    const sessionsList=sample?sessions.map(([name,provider,uid,time,reason])=>`<div class="tk-item">${icon('session')}${block(`<b>${name}</b>`+hint(provider+'　'+uid)+(reason?badge(reason,'warn'):''))}<time>${time}</time></div>`).join(''):empty('暂无关联会话')
    let body
    if(id==='task'){
      const active=list.filter(x=>['执行中','等待交互','等待执行'].includes(x.status))
      const latest=list.length?box(row(head(active.length?'正在处理':'最近一次执行','history','03')+link('全部执行','taskRuns','right'),true)+runList(active.length?active:list.slice(0,1))):''
      const related=sample?box(row(head('关联会话','session','04')+link('查看全部','sessions','right'),true)+sessionsList):''
      body=block(alert+requirement+(related?`<div class="tk-related">${latest}${related}</div>`:latest))
      if(v==='c'&&latest)return top+block(tabs(menu,id)+split(block(alert+requirement+stats),block(latest+related)))
      if(v==='d') body=block(path(['创建任务',waiting?'等待回答':t.progress||t.status,'查看成果'],t.status==='已完成'?2:1)+alert+latest+requirement)
    } else if(id==='taskRuns') body=box(row(head('关联执行','history')+link('执行明细','history','right'),true)+runList(list))
    else if(id==='sessions') body=box(head('关联会话','session')+sessionsList+hint('蓝图按会话名称续接，沿用首轮模型和设置。')+link('查看相关执行','taskRuns','history'))
    else if(id==='legacy') body=sample?legacy():box(empty('暂无旧版记录'))
    else body=sample?delivery():box(empty('暂无成果','代理回复和工具输出会出现在这里。'))
    if(v==='b') return top+split(body,block(box(head('任务目录','folder')+menu.map(([key,name])=>btn(name,key,'',key===id?'primary':'ghost')).join(''))+stats))
    if(v==='e')return top+split(block(tabs(menu,id)+box(row(bar+tools,true))+body+box(info)),taskQueue())
    return top+block(tabs(menu,id)+split(body,stats))
  }
  function deletion(){
    const caution=box(row(icon('trash',22)+'<h2>删除这项任务？</h2>')+`<p class="tk-text">#${t.id}　${esc(t.title)}</p><p>删除后无法恢复，执行记录会保留。</p>`+row(btn('取消','task')+act('删除任务','delete',()=>{
      s.tasks.splice(s.tasks.indexOf(t),1);s.taskId=s.tasks[0]?.id;go('board');notice('任务已删除，已保留执行记录')
    },'trash','danger')))
    const keep=box(head('保留任务','inbox')+hint('归档会从当前看板移走任务，之后可以恢复。')+btn('返回任务详情','task','left'))
    return title('删除任务', '', s.project)+(v==='d'?path(['任务 #'+t.id,'确认删除','保留执行记录']):'')+split(caution,keep)
  }
  const diff=`<pre class="tk-pre tk-diff"><span>@@ -8,2 +8,2 @@</span> export function exportOrders(filters) {
<del>-  return orders</del><ins>+  return filterOrders(orders, filters)</ins></pre>`
  function delivery(){
    const parts=[
      ['分析报告','file',3,'10:36',`<p class="tk-text">已找到订单页的筛选条件。导出可沿用<b>时间、订单状态</b>和当前排序。请选择需要导出的范围。</p>`+fold('具名输出',pre({report:'筛选条件可复用',fields:['createdAt','status']}))+fold('原始回复',pre('已核对订单列表和筛选逻辑，等待确认范围。'))+hint('会话 98eb47a2')],
      ['变更对比','git',4,'昨天 15:32',row(icon('file',16)+'<b>src/orders/export.ts</b>')+diff+hint('任务记录已写入 #128')],
      ['命令输出','terminal',3,'昨天 15:28',row(badge('退出码 0','ok')+'<span class="mono">npm test</span>')+pre('PASS tests/orders.test.ts\n18 项测试全部通过')+fold('标准错误',pre('未检测到可用缓存，已重新构建。'))+fold('具名输出',pre({code:0,stdout:'18 项测试全部通过',stderr:'未检测到可用缓存，已重新构建。'}))]
    ]
    const item=([name,glyph,step,time,content],i)=>box(row(head(name,glyph,'0'+(i+1))+`<time>${time}</time>`,true)+act((i?'默认开发':'导出确认')+' / 步骤 '+step,'result'+i,()=>openRun(i?834:842,step-1),'network','mini ghost')+content)
    if(v==='b'||v==='e'){
      const index=Math.max(0,parts.findIndex(x=>x[0]===s.tkOutput))
      return block(choice('tkOutput',parts.map(x=>x[0]))+item(parts[index],index))
    }
    return block((v==='d'?path(['命令输出','变更对比','分析报告'],2):'')+parts.map(item).join(''))
  }
  function legacy(){
    const workspace='/work/cloud-order/.tasks/128'
    const old=box(row(head('升级前的任务','history','01')+badge('已完成','ok'),true)+hint('未保存验收时间，迁入时按最后更新时间推定。')+'<p>已补齐订单筛选逻辑和测试。</p>'+fold('原任务信息',pre({status:'done',baseCommit:'4ef37d10',updatedAt:'2026-12-27 16:08'})))
    const files=box(head('原工作目录','folder','02')+pre(workspace)+row('<b>变更文件</b>'+btn('下载补丁','!已模拟下载 orders.patch','download','mini'),true)+['src/orders/export.ts','tests/orders.test.ts'].map(p=>link(p,'!已模拟下载 '+p,'download')).join('')+hint('与 4ef37d10 的差异')+diff)
    const events=box(head('活动记录','history','03')+row('<time>16:02</time><b>系统</b> 开始执行')+row('<time>16:08</time><b>Codex</b> 完成开发')+fold('查看完整回复',pre('修改了订单筛选与导出逻辑。\n新增了按时间筛选的测试，所有测试均通过。')))
    return block((v==='d'?path(['执行','保存补丁','迁入看板'],2):'')+old+files+events)
  }
  function trigger(){
    const project=id==='projectTrigger'
    const name=project?'项目盘点':s.tkTaskOp||'导出确认'
    const scope=project?s.project:'#'+t.id+' '+t.title
    const enabled=project?s.flEnabled2!==false:name==='导出确认'&&s.flEnabled0!==false
    const picker=project?'':choice('tkTaskOp',['导出确认','代码审查'])
    const about=box(head('操作对象',project?'folder':'file','02')+`<b>${esc(scope)}</b>`+hint(project?'盘点代理会读取文档和看板。确认建议后，新任务会写入当前项目。':'仅对这张任务触发操作。参数只用于本次执行。')+row(link('管理操作','operations','settings')+link('编辑蓝图','blueprints','network')))
    const manage=act('设置蓝图','manage',()=>{s.flBP=project?2:0;go('blueprints')},'network','primary')
    let form=box(head('未关联有效蓝图','info')+hint('请在蓝图中添加同名事件入口并启用蓝图。')+row(manage))
    if(enabled){
      const profiles=['跟随项目','功能开发','代码审查','自定义']
      const custom=s.tkProfile==='自定义'
      const query=(s.inputs.tkFind||'').toLowerCase()
      const taskPick=`<div class="tk-options"><input name="tkFind" aria-label="查找参考任务" type="search" placeholder="查找任务名称或编号">${s.tasks.map(x=>{
        const label='#'+x.id+'　'+x.title+(x.archived?'（已归档）':'')
        return `<button data-tk-find ${label.toLowerCase().includes(query)?'':'hidden'} data-go="@tkRef=${x.id}" aria-pressed="${x.id===Number(s.tkRef||t.id)}">${icon(x.id===Number(s.tkRef||t.id)?'done':'todo',16)}${esc(label)}</button>`
      }).join('')}<p class="muted small">没有匹配的任务</p></div>`
      const fields=project?field('需求文档','<input name="tkDoc" value="docs/prd.md" required>','填入项目目录下的文档路径。')+block('<b>盘点代理</b>'+choice('tkProfile',profiles)+(custom?block(choice('tkClient',['Codex','Claude Code','Gemini CLI'])+field('模型','<input name="tkModel" placeholder="跟随客户端默认值">')+field('附加指令','<textarea name="tkInstructions" rows="2"></textarea>')):hint(s.tkProfile==='代码审查'?'Claude Code':'Codex'))):field('导出格式','<input name="tkFormat" value="CSV" required>')+block('<b>参考任务</b>'+taskPick)
      const run=act('执行'+name,'trigger',()=>{
        const input=document.querySelector(project?'[name=tkDoc]':'[name=tkFormat]')
        if(!input.reportValidity()) return
        const num=(s.tkRuns?.[0]?.num||842)+1
        const args=project?{文档:input.value,代理:s.tkProfile||'跟随项目',...(custom?{客户端:s.tkClient||'Codex',模型:s.inputs.tkModel||'默认',指令:s.inputs.tkInstructions||''}:{})}:{格式:input.value,参考任务:Number(s.tkRef||t.id)}
        s.tkRuns ||= []
        s.tkRuns.unshift({num,graph:name,ver:project?2:3,status:'执行中',time:'刚刚',step:'读取参数',no:1,date:'2026-12-29',task:project?0:t.id,args})
        if(!project&&!t.progress)t.progress='执行中'
        s.tkEvent=num;go('event');notice('已启动执行 #'+num)
      },'play','primary')
      form=box(head(name,'bolt','01')+fields+row(btn('取消',project?'board':'task','','ghost')+run,true))
    }
    return title(project?'项目操作':'任务操作',link('返回',project?'board':'task','left'),s.project)+block(picker+(v==='d'?path([project?'当前项目':'当前任务',name,enabled?'触发执行':'等待接入']):'')+split(form,about))
  }

  const questions={
    answer:['单选','请选择导出范围',842],
    answerMany:['多选','哪些建议需要加入看板？',840],
    answerInput:['填写信息','请补充订单导出的验收要求',842],
    answerNext:['选择下一步','检查完预览后，接下来要做什么？',842],
    answerConfirm:['请求确认','确认采用当前 CSV 字段顺序？',842],
    breakpoint:['执行已暂停','请检查即将写入的导出参数',842]
  }
  const options={
    answer:[['当前筛选结果','按页面上的时间、订单状态和排序导出。'],['全部订单','忽略筛选条件，导出所有订单。']],
    answerMany:[['导出文件名包含日期','使用下单日期范围，方便区分文件。'],['补充空订单提示','无匹配订单时，说明如何调整筛选。'],['记录导出历史','在订单页显示近期导出时间和操作人。']]
  }
  function messages(selected,inline){
    const list=pending.includes(selected)?pending:[selected,...pending]
    const items=list.map(key=>{
      const [kind,prompt,num]=questions[key]
      const r=runFor(num)
      return `<button class="tk-message" data-go="${inline?'@tkInbox=':''}${key}" aria-pressed="${selected===key}"><span>${badge(kind,'warn')}　${r.time}</span><b>${prompt}</b><small>#${num}　${r.graph}　${r.task?'任务 #'+r.task:'项目操作'}</small></button>`
    })
    return box(head('待回答 '+list.length,'inbox')+queue(items.join(''))+hint('稍后处理会保留当前进度。'))
  }
  function question(key,inline=false){
    const [kind,prompt,num]=questions[key],r=runFor(num)
    const paused=key==='breakpoint', many=key==='answerMany'
    const ctx=inline&&v==='b'?row(badge(kind,'warn')+hint(r.graph+' v'+r.ver)+hint(r.time)+(r.task?taskLink(r.task):'')):''
    const related=box(head('请求来源','network','02')+meta([['当前项目',esc(s.project)],['关联对象',r.task?taskLink(r.task,true):'项目操作'],['蓝图',r.graph+' v'+r.ver],['执行位置','#'+num+' / 步骤 '+r.no],['发出时间','12 月 29 日 '+r.time]])+runBtn(num,paused?'检查执行数据':'查看执行','')+hint(paused?'断点保留当前数据，继续后将执行下一步。':'稍后处理会保留进度。取消请求会让蓝图走取消分支。'))
    const top=inline?'':title(prompt,link('待处理请求','requests','left'),s.project)
    if(answers[key])return top+box(row(badge('请求已结束','ok')+(inline?'<b>'+prompt+'</b>':''))+`<p>${esc(answers[key])}</p>`+row(runBtn(num)+btn('返回待处理','requests','inbox')))
    const picked=s['tkPicked'+key]||[]
    function finish(value){
      if(key==='answer')submitExportAnswer(value)
      else {
        if(many)s.pending--
        answers[key]=value
      }
      if(many&&value!=='已取消请求') {
        let next=Math.max(128,...s.tasks.map(x=>x.id))+1
        s.tasks.unshift(...picked.map(i=>({id:next++,title:options[key][i][0],content:options[key][i][1],status:'未完成',archived:false,time:'刚刚',progress:''})))
      }
      go('requests');notice(value==='已取消请求'?value:many?'已加入 '+picked.length+' 项任务':'已提交，流程继续执行')
    }
    let form='',submit=''
    if(options[key]){
      const count=picked.length
      form=(many?row('<b>选择 1 至 2 项</b>'+badge('已选 '+count,count>2?'bad':'info'),true):'')+`<div class="tk-choices" role="group" aria-label="${prompt}">${options[key].map(([name,desc],i)=>{
        const chosen=picked.includes(i)
        const code='pick'+i
        actions[code]=()=>{
          s['tkPicked'+key]=many?(chosen?picked.filter(k=>k!==i):[...picked,i].sort()):[i]
          paint();document.querySelector('[data-tk='+code+']').focus({preventScroll:true})
        }
        return `<div class="tk-option"><button aria-pressed="${chosen}" data-tk="${code}"><span class="tk-mark ${many?'tk-square':''}">${chosen?icon('check',15):''}</span><span><b>${name}</b><small>${desc}</small></span>${v==='b'?'<kbd>'+'ASD'[i]+'</kbd>':''}</button>${many?fold('完整内容',pre({标题:name,内容:desc,优先级:i===1?'高':'普通',相关文件:['src/orders/index.ts']})):''}</div>`
      }).join('')}</div>`+(count>2?'<p class="tk-error" role="alert">最多选择 2 项，请取消 1 项。</p>':'')
      const label=many?'提交并加入看板':'提交回答'
      submit=count&&count<=2?act(label,'submitAnswer',()=>finish(picked.map(i=>options[key][i][0]).join('、')),'check','primary'):btn(label,'','check','primary')
    }else if(key==='answerInput'){
      form=field('验收要求','<textarea name="tkCriteria" rows="4" required placeholder="如，表头用中文，金额保留两位小数"></textarea>')+fold('补充可选参数',field('每个文件最多行数','<input name="tkLimit" type="number" min="1" placeholder="使用默认值">')+field('包含订单备注','<input name="tkNotes" type="checkbox">'))
      submit=act('提交回答','submitAnswer',()=>{
        const text=document.querySelector('[name=tkCriteria]')
        if(text.reportValidity()&&document.querySelector('[name=tkLimit]').reportValidity()) finish(text.value+(s.inputs.tkLimit?'，每个文件最多 '+s.inputs.tkLimit+' 行':'')+(s.inputs.tkNotes?'，包含备注':''))
      },'check','primary')
    }else if(paused){
      form=head('观察值','braces')+pre({format:'CSV',fields:['订单号','金额','状态'],rows:128,sort:'createdAt DESC'})+row(runBtn(num,'检查执行数据'))
      submit=act('继续执行','submitAnswer',()=>finish('已继续执行'),'play','primary')
    }else {
      const next=key==='answerNext'
      const branches=next?[['生成文件','按当前范围生成 CSV。'],['调整字段','返回字段选择。'],['重新分析','重新读取订单数据。']]:[['确认采用','保留当前字段顺序。'],['退回调整','返回上一步调整字段。']]
      form=(!next?pre('订单号，创建时间，订单金额，订单状态'):'')+`<div class="tk-branches">${branches.map(([name,info],i)=>block(hint(info)+act(name,'branch'+i,()=>finish(name),i===0?'check':'arrow',i===0?'primary':''))).join('')}</div>`
    }
    const later=btn('稍后处理',inline?'board':'requests','','ghost')
    const lower=row((paused?'':act('取消请求','cancelAnswer',()=>finish('已取消请求'),'','danger mini'))+row(later+submit),true)
    const main=box((v==='c'?head('请核对以下内容','inbox','01'):'')+ctx+(inline?`<h2>${prompt}</h2>`:'')+form+lower)
    if(v==='e')return top+split(block(main+related),messages(key,inline))
    if(inline)return block(main+row(runBtn(num,'查看执行 #'+num)+hint('取消请求会让蓝图走取消分支。'),true))
    const trail=v==='d'?path([r.graph,kind,paused?'下一步':'按回答继续']):''
    return top+block(trail+split(main,related))
  }
  function requests(){
    const top=title('待处理请求 '+pending.length,btn('刷新','!请求已更新','refresh'),s.project)
    if(!pending.length)return top+box(empty('没有待处理的请求','当前项目的蓝图需要输入或选择时，请求会出现在这里。',btn('返回看板','board','board')))
    if(v==='b'||v==='e'){
      const selected=pending.includes(s.tkInbox)?s.tkInbox:pending[0]
      const detail=question(selected,true)
      return top+(v==='e'?detail:split(detail,messages(selected,true)))
    }
    const rowFor=(key,i)=>{
      const [kind,prompt,num]=questions[key], r=runFor(num)
      const note=row(badge(kind,'warn')+hint(r.graph+' v'+r.ver+'　'+r.time)+(r.task?taskLink(r.task):hint('项目操作')))
      const open=btn('现在回答',key,'arrow','primary')
      if(v==='d')return box(path([r.graph,kind,'继续执行'])+row(block('<h3>'+prompt+'</h3>'+note)+row(runBtn(num)+open),true))
      if(v==='c'){
        const choices=options[key].map(([label,desc])=>`<li><b>${label}</b>${hint(desc)}</li>`).join('')
        return box(head(prompt,'inbox','0'+(i+1))+note+`<ol class="tk-index">${choices}</ol>`+row(runBtn(num,'查看执行 #'+num)+open,true))
      }
      return box(row(block(head(prompt,'inbox','0'+(i+1))+note)+row(runBtn(num)+open),true))
    }
    const body=pending.map(rowFor).join('')
    return top+block((v==='d'||v==='c'?`<div class="tk-pair">${body}</div>`:block(body))+hint('稍后处理会保留当前进度。'))
  }
  const historyTabs=tabs([['history','执行明细'],['events','按事件分组'],['monitor','运行监控']],id)
  const reload=act('刷新','refresh',()=>{paint();notice('已更新'+(id==='monitor'?'监控数据':'执行记录'))},'refresh')
  function paginate(list,size,render){
    const key='tkPage'+id
    const index=Math.min(Number(s[key]||0),Math.max(0,Math.ceil(list.length/size)-1))
    const page=list.slice(index*size,index*size+size)
    const nav=list.length<=size?'':row(hint('共 '+list.length+' 项　 第 '+(index+1)+' 页')+row((index?link(id==='monitor'?'上一页':'返回第一页','@'+key+'='+(id==='monitor'?index-1:0),'left'):'')+(list.length>(index+1)*size?btn('下一页','@'+key+'='+(index+1),'right','mini'):'')),true)
    return block(render(page)+nav)
  }
  function history(){
    const heading=title('执行记录',reload,s.project)
    const dates=['tkNumber','tkFrom','tkTo']
    const graphs=choice('tkGraph',['全部蓝图','默认开发','导出确认','项目盘点'])
    const statuses=choice('tkStatus',['全部状态','等待执行','执行中','等待交互','已完成','已失败','已停止'])
    const filters=row(graphs+statuses)
    const fields=field('任务编号','<input name="tkNumber" type="number" min="1" placeholder="输入编号">')+field('开始日期','<input name="tkFrom" type="date">')+field('结束日期','<input name="tkTo" type="date">')
    const apply=act('筛选','apply',()=>{
      if(s.inputs.tkFrom&&s.inputs.tkTo&&s.inputs.tkFrom>s.inputs.tkTo){notice('结束日期不能早于开始日期');return}
      s.tkDates=dates.map(x=>s.inputs[x])
      s.tkPagehistory=0;paint()
    },'filter','primary')
    const reset=act('重置','reset',()=>{
      dates.forEach(x=>delete s.inputs[x])
      delete s.tkGraph;delete s.tkStatus;delete s.tkDates;s.tkPagehistory=0;paint()
    },'refresh','ghost')
    const [num,from,to]=s.tkDates||[]
    const filtered=runs.filter(r=>(!s.tkGraph||s.tkGraph==='全部蓝图'||r.graph===s.tkGraph)&&(!s.tkStatus||s.tkStatus==='全部状态'||r.status===s.tkStatus)&&(!num||r.task===+num)&&(!from||r.date>=from)&&(!to||r.date<=to))
    const tools=`<div class="tk-fields">${fields}${row(apply+reset)}</div>`
    const rows=paginate(filtered,6,rows=>runList(rows,true))
    const list=box(row(head('执行明细','history')+hint(filtered.length+' 次执行'),true)+rows)
    let body
    if(v==='b')body=split(list,box(head('筛选条件','filter')+filters+tools))
    else if(v==='c')body=block(split(block(graphs+statuses),tools)+list)
    else if(v==='d')body=block(box(filters+fold('按任务编号或日期筛选',tools,!!s.tkDates))+list)
    else if(v==='e')body=block(row(statuses+hint(filtered.length+' 次执行'),true)+`<div class="tk-filters">${graphs}${tools}</div>`+rows)
    else body=block(box(filters+tools)+list)
    return heading+block(historyTabs+body)
  }
  function events(){
    const samples=store?[
      [842,'导出确认',[842]],
      [840,'项目盘点',[840]],
      [839,'任务添加',[839,841]],
      [838,'任务添加',[838],840],
      [837,'任务添加',[837]],
      [836,'项目盘点',[836]],
      [835,'任务状态变化',[835,834],837],
      [833,'任务添加',[833]],
      [832,'任务删除',[]]
    ]:historyRows.map(x=>[x.num,'任务添加',[x.num]])
    const groups=[...(s.tkRuns||[]).map(x=>[x.num,x.graph,[x.num]]),...samples]
    function eventGroup([num,kind,ids,parent],single=false){
      const info=runFor(num)
      const target=info?.task
      const text=(parent?'蓝图触发':'用户触发')+'　'+(info?.date.endsWith('28')?'昨天 ':'')+(info?.time||'昨天 14:23')
      const task=target?taskLink(target,true):num===832?hint('#112 旧版搜索栏（已删除）'):hint('项目操作')
      const heading=single?head(v==='e'?kind+' #'+num:'本次触发','bolt','01'):act(kind,'event'+num,()=>{s.tkEvent=num;go('event')},'bolt','mini')
      const source=row(heading+hint(text)+(parent?runBtn(parent,'上游执行 #'+parent):'')+badge(ids.length+' 次执行',ids.length?'info':''))
      const data={eventId:'ev-'+num,project:s.project,event:kind,source:parent?'blueprint':'user',...(target?{taskId:target}:{}),...(parent?{parentRunId:parent,parentStepId:5}:{}),...(info?.args?{args:info.args}:{}),...(num===842?{args:{format:'CSV',reference:128}}:{})}
      const list=ids.length?runList(ids.map(runFor)):hint('该事件没有关联执行。')
      const branch=v==='d'&&ids.length?path([parent?'上游执行':'用户操作',kind,ids.length+' 次执行'],2):''
      const details=box(head('事件数据','braces','02')+pre(data))
      if(single){
        const body=branch+box(source+task)+box(head('关联执行','network','03')+list)
        return v==='e'?block(body+details):split(block(body),details)
      }
      if(v==='c')return `<div class="tk-ledger">${block(source+task)}${list}</div>`
      return box(branch+row(source+task,true)+list)
    }
    function eventQueue(items){
      if(!items.length)return empty('暂无匹配事件','请更换筛选条件。')
      const selected=items.find(x=>x[0]===s.tkEvent)||items[0]
      const entries=items.map(([num,kind,ids,parent])=>{
        actions['event'+num]=()=>{s.tkEvent=num;paint()}
        return `<button class="tk-message" data-tk="event${num}" aria-pressed="${selected[0]===num}"><span>#${num}　${runFor(num)?.time||'昨天 14:23'}</span><b>${kind}</b><small>${parent?'蓝图触发':'用户触发'}　${ids.length} 次执行</small></button>`
      })
      return split(eventGroup(selected,true),box(head('触发事件','bolt')+queue(entries.join(''))))
    }
    if(id==='event'){
      if(!groups.length)return title('执行记录',reload,s.project)+block(historyTabs+empty('暂无事件','当前项目还没有触发记录。'))
      if(v==='e')return title('触发事件',btn('全部事件','events','history'),s.project)+eventQueue(groups)
      const group=groups.find(x=>x[0]===s.tkEvent)||groups[0]
      return title(group[1],btn('全部事件','events','history'),s.project+' / 事件 #'+group[0])+eventGroup(group,true)
    }
    const filters=['全部事件','导出确认','项目盘点','代码审查','任务添加','任务状态变化','任务删除']
    const filtered=groups.filter(x=>!s.tkOperation||s.tkOperation==='全部事件'||x[1]===s.tkOperation)
    const reset=act('重置','reset',()=>{delete s.tkOperation;s.tkPageevents=0;paint()},'refresh','ghost mini')
    const picker=row(choice('tkOperation',filters)+reset,true)
    const list=v==='e'?eventQueue(filtered):paginate(filtered,3,rows=>rows.length?block(rows.map(x=>eventGroup(x)).join('')):empty('暂无匹配事件','请更换筛选条件。'))
    return title('执行记录',reload,s.project)+block(historyTabs+(v==='b'?split(list,box(head('触发事件','bolt')+picker)):block(picker+list)))
  }
  function monitor(){
    const stepState=s.tkStep||'全部步骤'
    const samples=store?[
      [842,answers.answer?'运行中':'等待','04:12'],
      [841,'运行中','08:21'],
      [840,answers.answerMany?'运行中':'等待','14:06'],
      [833,'排队','16:03','正在等待同一会话'],
      [839,'失败','10:25','调用超时，已达到 30 分钟上限'],
      [836,'受阻','昨天 17:41','找不到 docs/spec.md'],
    ]:s.projectKind==='docs'?[[831,'运行中','03:52']]:s.projectKind==='components'?[[830,'失败','09:40','测试命令返回退出码 1']]:[]
    const steps=[...(s.tkRuns||[]).map(r=>[r.num,'运行中','00:01']),...samples].filter(([num])=>!s['flStop'+num])
    const states=['全部步骤','运行中','排队','等待','受阻','失败']
    const counts=`<div class="tk-counts">${states.map((label,i)=>{
      const n=i?steps.filter(x=>x[1]===label).length:steps.length
      const command='filter'+i
      actions[command]=()=>{s.tkStep=label;s.tkPagemonitor=0;paint()}
      return `<button data-tone="${tones(label)}" data-tk="${command}" aria-pressed="${label===stepState}"><span>${label}</span><b>${n}</b></button>`
    }).join('')}</div>`
    const providers=[
      ['Codex',32,'1 小时 12 分',31,'126,480'],
      ['Claude Code',8,'26 分 48 秒',8,'41,230'],
      ['Gemini CLI',2,'4 分 16 秒',0,'未上报']
    ]
    const usage=store?providers.slice(0,2):s.projectKind==='docs'?providers.slice(2):[]
    const usagePanel=box(row(head('客户端用量','robot','02')+hint('近 24 小时'),true)+hint('仅统计已结束步骤的实际调用，含自动修正。词元只累计已上报的数量。')+(usage.length?usage.map(([provider,calls,duration,reports,tokens])=>`<div class="tk-usage">${row('<b>'+provider+'</b>'+hint(calls+' 次调用'),true)}<div class="tk-meter"><span style="width:${100*reports/calls}%"></span></div>${meta([['上报次数',reports+' / '+calls],['已报词元',tokens],['累计耗时',duration]])}</div>`).join(''):empty('暂无已结束的调用')))
    const filtered=steps.filter(x=>stepState==='全部步骤'||x[1]===stepState)
    const selected=filtered.find(x=>x[0]===s.tkMonitorStep)||filtered[0]
    const stepRows=items=>items.length?`<div class="tk-runs">${items.map(([num,status,time,reason])=>{
      const r=runFor(num)
      const task=r.task?s.tasks.find(x=>x.id===r.task):null
      const scope=r.graph+' v'+r.ver+(task?'　#'+task.id+' '+task.title:'')
      if(v==='e'){
        actions['step'+num]=()=>{s.tkMonitorStep=num;paint()}
        return `<button class="tk-message" data-tk="step${num}" aria-pressed="${selected[0]===num}"><span>${stateMark(status)}　#${num}　${time}</span><b>${esc(r.step)}</b><small>${esc(scope)}</small></button>`
      }
      actions['step'+num]=()=>openRun(num,r.no-1)
      return `<button class="tk-step" data-tk="step${num}">${stateMark(status)}<span><b>${esc(r.step)}</b>　<small class="mono muted">#${num} / 步骤 ${r.no}</small><small class="muted">${esc(scope)}</small>${reason?'<small class="tk-error">'+reason+'</small>':''}</span><time>${time}</time></button>`
    }).join('')}</div>`:empty('暂无符合条件的步骤')
    const stepList=v==='e'?queue(stepRows(filtered)):paginate(filtered,5,stepRows)
    const panel=box(head('执行步骤','activity','01')+hint('运行、排队和等待显示当前步骤。受阻与失败包含近 24 小时内已由失败分支处理的记录。')+stepList)
    let content=split(panel,usagePanel)
    if(v==='e'){
      let detail=''
      if(selected){
        const [num,status,time,reason]=selected,r=runFor(num)
        detail=box(row(head(r.step,'activity')+stateMark(status),true)+meta([['执行位置','#'+num+' / 步骤 '+r.no],['蓝图',r.graph+' v'+r.ver],['关联',r.task?taskLink(r.task,true):'项目操作'],[reason&&status!=='排队'?'发生时间':'已用时间',time]])+(reason?hint(reason):'')+act('打开执行步骤','openStep',()=>openRun(num,r.no-1),'network','primary'))
      }
      content=split(block(detail+usagePanel),panel)
    }
    return title('运行监控',reload,s.project)+block(historyTabs+counts+content)
  }
  function system(){
    const online=box(row(head('看板服务','activity','01')+badge('已连接','ok'),true)+meta([['当前账号','本机免登录'],['单次调用时限','30 分钟'],['当前版本','dev']])+row(btn('系统设置','settings','settings')))
    const load=box(row(head('运行中代理','robot','02')+'<b class="tk-large">2 / 4</b>',true)+'<div class="tk-slots"><span></span><span></span><span></span><span></span></div>'+row(hint('还有 2 个可用名额')+link('待处理 '+s.pending+' 项','requests','inbox'),true)+row(btn('运行监控','monitor','activity','primary')+link('执行明细','history','history')))
    return title('运行状态',link('返回','back','left'),s.project)+block((v==='d'?path(['服务已连接','2 个代理运行中',s.pending+' 项待处理']):'')+split(load,online))
  }
  if(!t&&['task','editTask','deleteTask','delivery','taskRuns','sessions','legacy','trigger'].includes(id))return title('任务详情','',s.project)+empty('此项目还没有任务','创建任务后可查看详情和执行记录。',btn('新建任务','newTask','plus','primary')+btn('返回看板','board','left','ghost'))
  let page
  if(id==='newTask'||id==='editTask')page=editor()
  else if(id==='deleteTask')page=deletion()
  else if(id==='trigger'||id==='projectTrigger')page=trigger()
  else if(id==='requests')page=requests()
  else if(questions[id])page=store?question(id):requests()
  else if(id==='history')page=history()
  else if(id==='events'||id==='event')page=events()
  else if(id==='monitor')page=monitor()
  else if(id==='system')page=system()
  else page=detail()
  return `<div class="tk-page" data-page="${id}">${page}</div>`
}

document.addEventListener('click',e=>{
  const button=e.target.closest('[data-tk]')
  if(button)taskPage.actions[button.dataset.tk]()
})
document.addEventListener('input',e=>{
  const el=e.target
  if(el.matches('[data-tk-title]')){
    el.setCustomValidity('')
    const preview=document.querySelector('[data-tk-preview]')
    if(preview)preview.textContent=el.value||'任务标题'
  }
  if(el.matches('[data-tk-body]')){
    const summary=document.querySelector('[data-tk-summary]')
    if(summary)summary.textContent=el.value
  }
  if(el.name==='tkFind')for(const b of document.querySelectorAll('[data-tk-find]')) b.hidden=!b.textContent.toLowerCase().includes(el.value.trim().toLowerCase())
})
document.addEventListener('keydown',e=>{
  if(e.isComposing||!document.querySelector('.tk-page'))return
  if(e.key==='Enter'&&(e.ctrlKey||e.metaKey)){
    const submit=document.querySelector('[data-tk=saveTask],[data-tk=submitAnswer],[data-tk=trigger]')
    if(submit){e.preventDefault();submit.click()}
  }
  if(e.key==='Enter'&&e.target.closest('.tk-fields'))document.querySelector('[data-tk=apply]').click()
  if(variant==='b'&&!e.ctrlKey&&!e.metaKey&&!e.altKey&&!e.target.closest('input,textarea')){
    const index=['a','s','d'].indexOf(e.key.toLowerCase())
    if(index>=0)document.querySelector('[data-tk=pick'+index+']')?.click()
  }
})
