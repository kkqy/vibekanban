const starts=[
  ['newProject','新建空白项目','folder','创建一个空目录，可同时初始化 Git。'],
  ['openProject','打开已有目录','file','关联服务端已有的项目，保留原文件。'],
  ['cloneProject','克隆 Git 仓库','git','从仓库获取代码，可指定分支。']
]
const projectAgents=()=>state.adProfiles?.map(p=>p.name)||['功能开发','代码审查','文档整理','回归验证']
const defaultAgent=()=>state['adDefault'+state.project]??({docs:2,components:1}[state.projectKind]??0)
function projectPage(id,v,s){
  const data=s.inputs
  const row=html=>`<div class="row">${html}</div>`
  const box=html=>`<section class="panel stack">${html}</section>`
  const input=(key,value,attrs='')=>`<input name="${key}" value="${esc(data[key]??value)}" ${attrs}>`
  const back=btn('返回','back','left','ghost')
  const choiceStart=starts.map(([key,n,g,what],i)=>`<button class="pr-start" data-go="${key}" aria-pressed="${key===id}"><span>${v==='c'?'0'+(i+1):icon(g,22)}</span><b>${n}</b><small>${what}</small></button>`).join('')
  const grid=`<div class="pr-grid">${choiceStart}</div>`
  const connected=btn('默认开发','blueprints','network','mini')+btn(projectAgents()[defaultAgent()]||'选择代理','agents','robot','mini')
  const layout=(body,aside)=>`<div class="pr-layout"><div class="stack">${body}</div><aside class="stack">${aside}</aside></div>`
  if(id==='welcome'){
    const text=`<div class="pr-intro stack"><h1>从一个项目开始</h1><p>写下需求，在看板跟进进度。让蓝图安排代理开发和检查成果。</p></div>`
    return `<div class="pr-welcome stack">${text}${grid}${row(btn('配置代理','agents','robot')+btn('从备份恢复','restore','undo','ghost'))}</div>`
  }
  if(id==='login'){
    const login=`<form class="stack pr-login" data-login>${logo}<h1>登录看板</h1>
      ${field('用户名','<input autocomplete="off" name="prUser" value="demo" required>')}
      <div class="ui-field"><label for="pr-pass">密码</label><div class="pr-password"><input type="password" id="pr-pass" autocomplete="off" value="demo-only" required>
      <button type="button" aria-label="显示密码" data-show-pass>${icon('eye')}</button></div></div>
      <button type="submit" class="btn primary">登录</button><p class="muted small">已填入示例账号，请勿输入真实凭据。</p></form>`
    const art=`<div class="pr-art"><svg width="352" height="244" viewBox="0 0 352 244" fill="none" aria-hidden="true"><g fill="var(--paper)" stroke="var(--accent)" stroke-width="1.5">${[0,1,2].map(i=>`<rect x="${14+i*114}" y="${34+i*12}" width="98" height="158" rx="11"/>${[0,1,2].slice(i).map((_,j)=>`<rect fill="var(--tint)" x="${26+i*114}" y="${73+i*12+j*37}" width="74" height="30" rx="4"/>`).join('')}`).join('')}</g><path d="M57 92C134 210 210 2 289 112" stroke="var(--accent)" stroke-width="3" stroke-dasharray="5 5"/><circle cx="289" cy="112" r="20" fill="var(--solid)"/><path d="m279 112 7 7 13-14" stroke="var(--on)" stroke-width="4" stroke-linecap="round"/></svg></div>`
    return `<div class="pr-login-box">${art}${login}</div>`
  }
  if(id==='shortcuts'){
    const keys=[['新建任务','C'],['定位搜索框','/'],['查找功能','G'],['提交任务','Ctrl / ⌘ + Enter'],['保存文件或蓝图','Ctrl / ⌘ + S'],['撤销蓝图编辑','Ctrl / ⌘ + Z'],['重做蓝图编辑','Ctrl / ⌘ + Shift + Z'],['返回','Esc'],['查看快捷键','?']]
    return title('键盘快捷键',back)+layout(box(keys.map(([name,k])=>`<div class="row spread pr-key"><b>${name}</b><kbd>${k}</kbd></div>`).join('')),box('<h3>常用入口</h3>'+row(btn('任务看板','board','board')+btn('编辑文件','files','file')+btn('蓝图画布','blueprint','network'))))
  }
  if(id==='projects'){
    const cards=s.projects.map(name=>{
      const space=workspaces.get(name)
      const tasks=space.tasks.filter(t=>!t.archived)
      const active=name===s.project
      const open=(target,label,glyph)=>`<button class="btn mini ghost" data-project="${esc(name)}" data-section="${target}">${icon(glyph,15)}${label}</button>`
      const tools=open('board','看板','board')+open('files','文件','folder')+open('blueprints','蓝图','network')+open('projectSettings','设置','settings')
      const info=`<div class="pr-counts"><span>${tasks.length} 项任务</span><span>${tasks.filter(t=>t.status===stages[1]).length} 项进行中</span>${space.pending?open('requests',space.pending+' 项待处理','inbox'):''}</div>`
      return `<article data-project-row class="pr-tile${active?' pr-active':''}"><button data-project="${esc(name)}">${projectMark(name)}
        <span><strong>${esc(name)}</strong><small class="mono">${esc(s.projectPaths[name])}</small></span>${active?badge('当前','info'):icon('right',16)}</button>
        ${info}<div class="pr-shortcuts">${tools}</div></article>`
    }).join('')
    const actions=btn('打开已有目录','openProject','folder')+btn('克隆 Git 仓库','cloneProject','git')+btn('恢复备份','restore','undo','ghost')
    const library=`<div class="stack"><input type="search" aria-label="搜索项目" data-project-query placeholder="按名称或目录查找项目"><div class="pr-tiles">${cards}</div><p class="muted" id="pr-none" hidden>没有匹配的项目</p></div>`
    const chosen=v==='e'?layout(library,box('<h3>添加项目</h3>'+grid+btn('从备份恢复','restore','undo','ghost'))):library+row(actions)
    return title('全部项目',back+btn('新建项目','newProject','plus','primary'))+chosen
  }
  if(id==='directory'){
    const dir=s.prDir??'/projects'
    const entries={'/':['projects','home','srv'],'/projects':['components','docs','storefront','yunzhou'],'/projects/storefront':['docs','src','tests'],'/home':['developer'],'/srv':['orders']}
    const segments=dir.split('/').filter(Boolean)
    const folders=entries[dir]||[]
    const crumbs=['',...segments].map((n,i)=>`<button data-folder="/${segments.slice(0,i).join('/')}">${n||'根目录'}</button>`).join(icon('right',14))
    return title('浏览服务端目录',back)+layout(box(`<div class="row pr-crumbs">${crumbs}</div><div class="pr-folders">${folders.map(n=>`<button data-folder="${dir==='/'?'':dir}/${n}">${icon('folder',19)}<span>${n}</span>${icon('right',15)}</button>`).join('')||'<p class="muted">没有下级目录</p>'}</div>`),box('<h3>当前位置</h3><p class="mono">'+esc(dir)+'</p><button class="btn primary" data-folder-ok>选择此目录</button>'))
  }
  if(id==='commands'){
    const presets={Go:['go test ./...','go build ./...','go fmt ./...','go vet ./...'],npm:['npm test','npm run build','npm run format','npm run lint']}
    const toolName=s.prTool||'Go',purpose=s.prPurpose||'测试',uses=['测试','构建','格式化','静态检查']
    const [prog,...args]=(presets[toolName]?.[uses.indexOf(purpose)]||'').split(' ')
    const key='prCmd'+toolName+purpose
    const fields=field('命令名称',input(key+'Name',purpose==='测试'?'单元测试':purpose))+field('可执行程序',input(key+'Prog',prog,'spellcheck="false"'))+field('参数',`<textarea name="${key}Args" rows="3" spellcheck="false">${esc(args.join('\n'))}</textarea>`,'每行一个参数。')+`<div class="cols">${field('工作目录',input(key+'Cwd','','placeholder="项目根目录"'))}${field('超时秒数',input(key+'Time','300','type="number" min="0"'))}</div>`
    return title('项目命令',btn('项目设置','projectSettings','left','ghost'))+layout(box(field('工具',choice('prTool',['Go','npm','自定义']))+(toolName==='自定义'?'':field('预设用途',choice('prPurpose',uses)))+fields+`<div class="row"><button class="btn primary" data-save-command="${key}">保存命令</button>${btn('取消','projectSettings','','ghost')}</div>`),box('<h3>执行预览</h3><pre class="pr-path" data-cmd-preview>'+esc([data[key+'Prog']??prog,data[key+'Args']??args.join(' ')].join(' '))+'</pre><p class="muted">命令由蓝图调用，在项目目录下执行。</p>'+btn('开发验收模板','verification','workflow')))
  }
  if(id==='projectSettings'){
    const cmds=s.prCmds||['单元测试','前端检查']
    const details=field('项目名称',input('prTitle',s.project,'required'))+field('项目目录',input('prRoot',s.projectPaths[s.project],'readonly'))+field('项目说明',`<textarea name="prDesc" rows="2">${esc(s.prDescription??({store:'商城订单、优惠与结算体验。',docs:'安装指南和接口文档。',components:'共享表单组件和交互示例。'}[s.projectKind]||''))}</textarea>`)+
      field('默认代理',choice('prAgent',[...projectAgents(),'暂不设置'],projectAgents()[defaultAgent()]||'暂不设置'))+field('并发上限',choice('prCap',['跟随全局','逐个执行','自定义']),'所有项目共享 4 个运行名额。')+
      (s.prCap==='自定义'?field('最多同时运行',input('prMax',2,'type="number" min="1"')):'')+
      row('<button class="btn primary" data-save-project>保存设置</button>'+btn('取消','board','','ghost'))
    const side=box(`<div class="row spread"><h3>项目命令</h3>${btn('添加','commands','plus','mini')}</div>`+cmds.map((n,i)=>`<div class="row spread"><span>${esc(n)}</span>${tool('编辑命令','commands','edit','mini ghost')}<button data-del-command="${i}" aria-label="移除${esc(n)}">${icon('trash',16)}</button></div>`).join(''))+box('<h3>项目自动化</h3>'+row(connected)+btn('管理操作','operations','bolt'))
    return title('项目设置',back)+layout(box(details),side)
  }
  const open=id==='openProject',clone=id==='cloneProject',conflict=id==='conflict'
  const kind=conflict?'newProject':id
  const projectName=data[kind+'Name']??(conflict?'云舟商城':open?'storefront':clone?'orders':'订单服务')
  const path=data[kind+'Root']??('/projects/'+(conflict?'yunzhou':projectName))
  const pathInput=field(open?'项目目录':'目标目录',`<div class="pr-path-line"><input name="${kind}Root" value="${esc(path)}" aria-label="服务端路径" required data-output-dir><button class="btn" data-browse="${kind}">${icon('folder',16)}浏览</button></div>`,'相对路径从服务端 /projects 开始。')
  const nameField=field('项目名称',input(kind+'Name',projectName,'data-name-input required'))
  const source=clone?field('仓库地址',input('prRepo','https://example.com/store/orders.git','data-repo required'))+field('分支',input('prBranch','','placeholder="使用默认分支"')):''
  const advice=conflict?`<div class="pr-warning stack"><b>名称和目录已被使用</b><p>可以使用“云舟商城-2”，文件会写到新目录 /projects/yunzhou-2。</p><div class="row"><button class="btn" data-use-advice>使用建议</button><button class="btn ghost" data-project="云舟商城">打开已有项目</button></div></div>`:''
  const inputs=source+(open?pathInput+nameField:nameField+pathInput)+(open||clone?'':'<label class="row"><input type="checkbox" name="prGit" checked>初始化 Git 仓库</label>')+advice
  const settings=`<details class="pr-options"><summary>代理与项目说明</summary><div class="stack">${field('默认代理',choice('prDefault',['自动选择','功能开发','代码审查']))}${field('项目说明','<textarea name="prDetails" rows="2"></textarea>')}</div></details>`
  const footer=`<div class="row"><button class="btn primary" data-create-project="${kind}">${open?'打开项目':clone?'克隆并创建':'创建项目'}</button>${btn('取消','projects','','ghost')}</div>`
  const hints=box('<h3>创建后</h3><p>手动添加未完成任务后，默认开发蓝图会调用代理，直接在项目目录中修改文件。</p>'+row(connected))
  const form=box(inputs+settings+footer)
  const bar=title('新建项目',back)
  if(v==='b')return bar+layout(form,grid+hints)
  if(v==='e')return bar+layout(grid,form+hints)
  return bar+grid+layout(form,hints)
}
document.addEventListener('submit',e=>{
  if(e.target.matches('[data-login]'))go('board')
})
document.addEventListener('input',e=>{
  const el=e.target
  if(el.matches('[data-project-query]')){
    for(const node of document.querySelectorAll('[data-project-row]'))node.hidden=!node.textContent.toLowerCase().includes(el.value.trim().toLowerCase())
    $('#pr-none').hidden=!!$('[data-project-row]:not([hidden])')
  }
  if(el.matches('[data-repo]')){
    const name=el.value.split('/').pop().replace(/\.git$/,'')
    $('[data-name-input]').value=state.inputs.cloneProjectName=name
  }
  const path=$('[data-output-dir]')
  if(path&&state.page!=='openProject'&&el.matches('[data-name-input],[data-repo]')){
    path.value=state.inputs[path.name]='/projects/'+$('[data-name-input]').value
  }
  if($('[data-cmd-preview]')&&el.name?.startsWith('prCmd'))$('[data-cmd-preview]').textContent=[$('[name$=Prog]').value,$('[name$=Args]').value.replaceAll('\n',' ')].join(' ')
})
document.addEventListener('click',e=>{
  const b=e.target.closest('button')
  if(!b)return
  const d=b.dataset,s=state,inputs=s.inputs
  if(d.showPass!==undefined){
    const field=$('#pr-pass')
    field.type=field.type==='password'?'text':'password'
    b.setAttribute('aria-label',field.type==='password'?'显示密码':'隐藏密码')
    b.innerHTML=icon(field.type==='password'?'eye':'eyeOff')
  }
  if(d.project)return switchProject(d.project,b.closest('.ex-projects')?s.page:d.section)
  if(d.browse){s.prFrom=d.browse;go('directory')}
  if(d.folder!==undefined){s.prDir=d.folder;paint()}
  if(d.folderOk!==undefined){
    const kind=s.prFrom||'openProject', dir=s.prDir??'/projects'
    inputs[kind+'Root']=kind==='openProject'?dir:dir.replace(/\/$/,'')+'/'+(inputs[kind+'Name']||(kind==='cloneProject'?'orders':'订单服务'))
    if(kind==='openProject')inputs.openProjectName=dir.split('/').pop()
    go(kind)
  }
  if(d.useAdvice!==undefined){inputs.newProjectName='云舟商城-2';inputs.newProjectRoot='/projects/yunzhou-2';go('newProject')}
  if(d.createProject){
    for(const el of document.querySelectorAll('main input[required]'))if(!el.reportValidity())return
    const name=$('[data-name-input]').value.trim()
    const path=$('[data-output-dir]').value.trim()
    const atPath=s.projects.find(n=>s.projectPaths[n]===path)
    if(s.projects.includes(name)||atPath){
      if(d.createProject==='openProject')return switchProject(atPath||name)
      return go('conflict')
    }
    activateProject(name,path)
    state.prDescription=inputs.prDetails||''
    state['adDefault'+name]=Math.max(0,projectAgents().indexOf(s.prDefault))
    go('board');notice('已打开项目“'+name+'”')
  }
  if(d.saveProject!==undefined){
    const name=inputs.prTitle?.trim()||s.project
    const old=s.project
    if(name!==old&&s.projects.includes(name))return notice('项目名称已被使用')
    if(name!==old)renameProject(name)
    if(s.prAgent)s['adDefault'+name]=projectAgents().indexOf(s.prAgent)
    delete s.prAgent
    go('board');notice('已保存项目设置')
  }
  if(d.saveCommand){
    const name=inputs[d.saveCommand+'Name']||$('[name$=Name]').value
    s.prCmds??=['单元测试','前端检查']
    if(!s.prCmds.includes(name))s.prCmds.push(name)
    go('projectSettings');notice('已保存命令')
  }
  if(d.delCommand!==undefined){
    s.prCmds??=['单元测试','前端检查']
    s.prCmds.splice(+d.delCommand,1);paint()
  }
})
