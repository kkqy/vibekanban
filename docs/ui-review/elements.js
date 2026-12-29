// 控件比较与整页原型使用同一组基础控件。每个示例的输入彼此独立。
function elementPage(el,v,s) {
  const {id,key,name,kind,values,names}=el
  const selected=s[id]||values[0]
  const row=(html,cls='')=>`<div class="row ${cls}">${html}</div>`
  const group=(html)=>`<div class="stack ex-block">${html}</div>`
  const mark=(value,active,glyph)=>`<button aria-pressed="${active}" data-go="@${id}=${esc(value)}">${glyph?icon(glyph,16):''}${esc(value)}${active?icon('check',15):''}</button>`
  function showOptions(){
    if(kind==='preset')return group(field('工具',choice('exTool',['Go','npm','自定义']))+(s.exTool==='自定义'?field('程序','<input name="exCmd" placeholder="输入命令">'):field('用途',choice('exUse',['测试','构建','格式化','静态检查']))))
    if(kind==='search'){
      const q=s.inputs[id+'Query']||''
      const result=values.map(option=>`<button data-ex-hit aria-pressed="${option===selected}" data-go="@${id}=${esc(option)}" ${option.toLowerCase().includes(q.toLowerCase())?'':'hidden'}>${icon(option===selected?'check':key==='taskRef'||key==='replaceTask'?'file':'right',15)}${esc(option)}</button>`).join('')
      return `<div class="ex-search"><input name="${id}Query" data-ex-query type="search" aria-label="查找${name}" placeholder="搜索${name}"><div data-scroll="${id}" class="ex-results">${result}<small class="muted">没有匹配结果</small></div></div>`
    }
    if(kind==='stage')return taskStage(s[id]||'进行中',name=>`data-go="@${id}=${name}"`)
    if(kind==='filter'&&['b','d'].includes(v))return `<div class="ex-filters">${values.map(val=>mark(val,selected===val)).join('')}</div>`
    if(v==='e'&&values.some(n=>n.length>5))return `<div class="ex-tall">${values.map(val=>mark(val,val===selected)).join('')}</div>`
    return choice(id,values)
  }
  function meta(){
    const label=(i)=>esc(names[i])
    const val=(i)=>esc(values[i])
    if(key==='fileInfo')return `<div class="ex-path">${values.map((n,i)=>btn(n,i===0?'projects':'files',i===0?'folder':'','ghost mini')).join(icon('right',13))}</div>`
    if(v==='a')return group(`<h3>${val(0)}</h3>`+row(values.slice(1).map((n,i)=>`<div class="ex-data"><small>${label(i+1)}</small><strong>${esc(n)}</strong></div>`).join('')))
    if(v==='b')return `<dl class="ex-matrix">${values.map((_,i)=>`<dt>${label(i)}</dt><dd>${val(i)}</dd>`).join('')}</dl>`
    if(v==='c')return group(`<h2>${val(0)}</h2><div class="line"></div>`+values.slice(1).map((_,i)=>row(`<small class="muted">${label(i+1)}</small><b>${val(i+1)}</b>`,'spread')).join(''))
    if(v==='d')return `<div class="ex-meta-flow">${values.map((n,i)=>`<span><small>${label(i)}</small><b>${esc(n)}</b></span>`).join('')}</div>`
    return group(row(`<strong>${val(0)}</strong>`+badge(values.at(-1),'info'),'spread')+row(values.slice(1,-1).map((n,i)=>`<small class="muted">${label(i+1)}　${esc(n)}</small>`).join('')))
  }
  if(key==='project'||key==='nav'){
    const names=v==='c'?[s.project,...projectList().filter(n=>n!==s.project)]:projectList()
    const features=navigation.slice(0,key==='nav'?6:3).map(n=>navItem(n,v!=='a')).join('')
    const nav=`<nav class="ex-nav" aria-label="${esc(s.project)}的功能">${features}</nav>`
    if(v==='a')return `<div class="ex-projects project-tree">${names.map(n=>projectButton(n)+(n===s.project?nav:'')).join('')}</div>`
    const projects=`<div class="ex-project-list">${names.map(projectButton).join('')}</div>`
    if(v==='b'){
      const recent=[...new Set([...s.trail.slice().reverse().filter(k=>pages[k]),'board'])].slice(0,2)
      return `<div class="ex-projects">${projects}<div class="ex-console">${nav}
        <div class="ex-recent">${btn('查找功能','more','search','mini')}<small class="muted">最近打开</small>
          ${recent.map(k=>btn(pages[k].name,k,groups[pages[k].group][1],'ghost mini')).join('')}
        </div></div></div>`
    }
    return `<div class="ex-projects">${projects}${nav}</div>`
  }
  if(kind==='meta')return meta()
  if(kind!=='sample')return group('<h3>'+esc(name)+'</h3>'+showOptions())
  switch(key){
    case 'card':return boardCard({id:128,title:'订单列表支持导出 CSV',content:'保留订单状态和时间筛选条件。',status:'进行中',progress:'待回答',time:'刚刚'},v)
    case 'new':return row(btn('项目盘点','projectTrigger','bolt')+btn('新建任务','newTask','plus','primary'),'spread')
    case 'creationMode':return `<div class="ex-tall">${starts.map(([k,n,g])=>`<button data-go="${k}">${icon(g)}${n}${icon('right',16)}</button>`).join('')}</div>`
    case 'projectSearch':return group('<input type="search" data-ex-query placeholder="搜索名称或路径" aria-label="搜索项目"><div class="ex-results">'+s.projects.map((n,i)=>`<button data-ex-hit data-project="${esc(n)}">${icon('folder',16)}${esc(n)} <small>${esc(s.projectPaths[n])}</small></button>`).join('')+'<small>没有匹配的项目</small></div>')
    case 'limits':return group(field('并发上限',choice(id,['跟随全局','逐个执行','自定义']))+(s[id]==='自定义'?field('最多同时运行','<input type="number" min="1" value="2" name="exCap">'):'<small class="muted">所有项目共享 4 个运行名额。</small>'))
    case 'answer':return group('<h3>请选择导出范围</h3><div class="ex-tall">'+['当前筛选结果','全部订单'].map(n=>mark(n,n===(s[id]||'当前筛选结果'))).join('')+'</div>'+row(btn('稍后处理','requests','','ghost')+btn('提交答复','!已提交','check','primary'),'spread'))
    case 'multiple':case 'compat':{
      const options=key==='multiple'?['补充空订单提示','记录导出历史','文件名包含日期']:['Responses','Chat','Messages','Gemini']
      const count=options.filter((_,i)=>s.inputs[id+i]??(i===0)).length
      return group(row('<h3>'+name+'</h3><small class="muted" data-ex-count>已选 '+count+' 项</small>','spread')+options.map((n,i)=>`<label class="ex-check"><input type="checkbox" data-ex-check name="${id+i}" ${i===0?'checked':''}>${n}</label>`).join(''))
    }
    case 'timeFilter':return group(row(field('开始日期','<input type="date" value="2026-12-20" name="exStart">')+field('结束日期','<input type="date" value="2026-12-29" name="exEnd">'))+btn('应用筛选','history','filter'))
    case 'capacity':return group(row('<h3>运行中代理</h3><span class="mono">2 / 4</span>','spread')+'<div class="ex-slots"><i></i><i></i><i></i><i></i></div>'+row('<small>还有 2 个可用名额</small>'+btn('运行监控','monitor','activity','mini'),'spread'))
    case 'diffText':return group(row('<strong class="mono">src/export.ts</strong>'+btn('打开文件','files','file','mini'),'spread')+'<pre class="ex-diff"><del>− return orders</del><ins>+ return filterOrders(orders)</ins></pre>')
    case 'waiting':return group(row(badge('待回答','warn')+'<small>来自导出确认</small>','spread')+'<h2>请选择导出范围</h2>'+row(btn('查看执行','run','network','ghost')+btn('回答','answer','arrow','primary'),'spread'))
    case 'stateBadges':return row([['执行中','info'],['排队',''],['等待','warn'],['受阻','warn'],['失败','bad'],['已完成','ok']].map(([x,t])=>badge(x,t)).join(''))
    case 'toggleGraph':return row('<b>默认开发</b>'+badge(s[id]==='off'?'已停用':'已启用',s[id]==='off'?'':'ok')+btn(s[id]==='off'?'启用':'停用','@'+id+'='+(s[id]==='off'?'on':'off'),s[id]==='off'?'play':'pause'),'spread')
    case 'param':return group(row('<h3>操作参数</h3>'+btn('添加','@x-param=2','plus','mini'),'spread')+row('<span>需求文档</span>'+badge('文本')+btn('编辑','operationEdit','edit','mini'),'spread')+(s[id]==='2'?row(field('名称','<input name="exParam" placeholder="新参数">')+tool('移除新参数','@x-param=1','trash'),'spread'):''))
    case 'outlets':return flowNodeSample(v,s)
    case 'pin':return group(row(btn('继续','wiring','play')+icon('arrow')+btn('执行','wiring','play'),'spread')+
      row(btn('目标任务','wiring','todo')+icon('arrow')+btn('任务','wiring','todo'),'spread')+
      ['提示语','候选项'].map(label=>row('<span>'+label+'</span>'+flowSampleInput(s,{label,type:flowPortType(label)}),'spread')).join(''))
    case 'zoom':{
      const z=+(s[id]||100)
      return row(tool('缩小',z>50?'@x-zoom='+(z-25):'!已缩至最小','minus')+`<b class="mono">${z}%</b>`+tool('放大',z<250?'@x-zoom='+(z+25):'!已放至最大','plus')+btn('看全图','@x-zoom=100','expand','mini'))
    }
    case 'trace':return group(['任务触发','读取订单','确认导出范围'].map((n,i)=>row(icon(i===2?'pause':'done',16)+'<strong>'+n+'</strong>'+badge(i===2?'待回答':'已完成',i===2?'warn':'ok'),'spread')).join(''))
    case 'clientSwitch':return row(['Codex','Claude Code','Gemini CLI','OpenCode'].map((n,i)=>{
      const active=(s['exCL'+i]??(i<2?'1':'0'))==='1'
      return btn(n,'@exCL'+i+'='+(active?'0':'1'),active?'check':'plus',active?'primary':'')
    }).join(''))
    case 'input':return field('单次调用时限','<input name="exTime" value="30m">','适用于代理和 MCP 服务，例如 30m 或 2h。')
    case 'error':return group(field('项目名称',`<input aria-invalid="${!s[id]}" name="exNew" placeholder="${s[id]?'云舟商城-2':'云舟商城'}">`)+(!s[id]?row('<span class="ex-warn">项目名称已被使用</span>'+btn('使用建议','@x-error=yes','','mini'),'spread'):badge('名称可用','ok')))
    case 'password':return group(field('密码',`<input type="${s[id]?'text':'password'}" value="demo-only" autocomplete="off" name="exPw">`)+btn(s[id]?'隐藏密码':'显示密码','@x-password='+(s[id]?'':'show'),s[id]?'eyeOff':'eye','ghost'))
    case 'destructive':return group('<h3>删除 #128 订单列表支持导出 CSV？</h3><p class="muted">删除后无法恢复，执行记录会保留。</p>'+row(btn('取消','task')+btn('改为归档','archive','inbox','ghost')+btn('删除任务','!已在示例中删除','trash','danger')))
    case 'empty':return group(icon('search',24)+'<h3>没有匹配的任务</h3>'+row(btn('清除搜索','list','close')))
    case 'loading':return group(row('<h3>安装 OpenCode</h3>'+badge(s[id]?'已取消':'正在下载',s[id]?'':'info'),'spread')+'<progress max="100" value="'+(s[id]?0:56)+'"></progress>'+row(btn(s[id]?'重新安装':'取消安装','@x-loading='+(s[id]?'':'cancel'))))
    case 'toast':return row(icon('check',19)+'<b>已保存订单导出.md</b>'+btn('返回文件','files','file','mini'),'spread')
    case 'tree':return `<div class="ex-tree">${['docs','assets'].map((n,i)=>`<details open><summary>${icon('folder',16)} ${n}</summary>${storeFiles.slice(i, i?4:1).map(x=>btn(fileName(x),x[0],x[2],'ghost')).join('')}</details>`).join('')}</div>`
    case 'save':return group(field('订单导出.md','<textarea data-ex-text name="exDoc" rows="3">保留当前筛选条件。</textarea>')+row('<small data-ex-note>未保存</small><button data-ex-save class="btn primary">保存</button>','spread'))
    case 'picture':return group(choice(id,['适应窗口','原尺寸'])+`<div class="ex-picture"><img alt="欢迎插图" src="${media.image}" style="width:${s[id]==='原尺寸'?'590px':'100%'}"></div>`)
    case 'sound':case 'video':return group('<b>'+fileName(storeFiles[key==='sound'?2:3])+'</b>'+(key==='sound'?`<audio controls aria-label="示例提示音" src="${media.audio}"></audio>`:`<video controls muted aria-label="导出动画" src="${media.video}"></video>`))
    case 'views':return tabs([['board','看板'],['list','列表'],['archive','已归档']],'board')
    case 'actions':return row(btn('取消','board','','ghost')+btn('编辑任务','editTask','edit')+btn('新建任务','newTask','plus','primary'))
    case 'text':return group('<small class="mono muted">#128</small><h1>订单列表支持导出 CSV</h1><p>支持按时间与订单状态筛选，保留当前排序。</p><small class="muted">刚刚更新</small>')
    case 'palette':return group(row('<b>界面配色</b>'+themeTool(),'spread')+`<div class="ex-colors">${['accent','ink','soft','ok','warn','bad'].map((n,i)=>`<span><i style="background:var(--${n})"></i>${['强调','正文','背景','成功','注意','危险'][i]}</span>`).join('')}</div>`)
    case 'keyboard':return group(row(btn('新建任务','newTask','plus','ghost')+'<kbd>C</kbd>','spread')+row(btn('查找功能','more','search','ghost')+'<kbd>G</kbd>','spread')+row(btn('键盘快捷键','shortcuts','keyboard','ghost')+'<kbd>?</kbd>','spread'))
  }
}
document.addEventListener('input',e=>{
  if(e.target.matches('[data-ex-query]'))for(const el of e.target.closest('.ex-search,.ex-block').querySelectorAll('[data-ex-hit]'))el.hidden=!el.textContent.toLowerCase().includes(e.target.value.trim().toLowerCase())
  if(e.target.matches('[data-ex-check]'))$('[data-ex-count]').textContent='已选 '+document.querySelectorAll('[data-ex-check]:checked').length+' 项'
  if(e.target.matches('[data-ex-text]')){$('[data-ex-note]').textContent='未保存';$('[data-ex-save]').disabled=false}
})
document.addEventListener('click',e=>{
  if(e.target.closest('[data-ex-save]')){$('[data-ex-note]').textContent='已保存';$('[data-ex-save]').disabled=true}
})
