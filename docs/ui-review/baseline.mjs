// 只在构建时运行。现版组件使用固定示例数据，评审页只收到 HTML、样式和本地图标。
import { source } from './reference.mjs'
import { createContext, runInContext } from 'node:vm'
import MarkdownIt from '../../web/vendor/markdown.js'
import baselineFlow from './baseline-flow.mjs'

const web = file => source('web/' + file)
const svg = file => 'data:image/svg+xml;base64,' + Buffer.from(web(file)).toString('base64')
const logo = svg('logo.svg')
const body = file => web(file).split('<body>')[1].split('</body>')[0].replace('/logo.svg',logo)

export default async function baseline() {
  const docs = {}
  const css = ['style','workspace','files','manage','suppliers'].map(file=>web(file+'.css')).join('\n')+`
    html:has(dialog[open]) body::after {content:"";position:fixed;inset:0;background:#0d201c4d;z-index:10;pointer-events:none}
    dialog[open] {z-index:11;animation:none;overflow:hidden}
    dialog[open]:not(.drawer) {position:fixed;inset:0;margin:auto;height:fit-content}
    dialog[open].directory-picker {z-index:12;box-shadow:0 0 0 100vmax #0d201c4d,var(--float)}
    dialog[open] > form {overflow:hidden}
    .baseline-projects {position:absolute;left:0;top:100%;z-index:5;min-width:100%;width:max-content;
      border:1px solid #888;background:var(--paper);color:var(--ink);font:14px/1.55 var(--sans);box-shadow:var(--float)}
    .baseline-projects span {display:block;padding:3px 10px}
    .baseline-projects [aria-selected=true] {background:Highlight;color:HighlightText}
    .baseline-navigation {display:grid;align-content:center;gap:14px;height:100dvh;padding:14px}
    .baseline-navigation nav {display:flex;order:0;flex-wrap:wrap;gap:3px;justify-content:flex-start;padding-bottom:10px;border-bottom:1px solid var(--line)}
    .baseline-navigation nav a {flex:none;flex-direction:row;padding:6px 8px;font-size:13px;gap:5px}
    .baseline-navigation .counter {position:static}
    .baseline-navigation .project-switch select {max-width:190px}
    .settings-grid[data-focus] {display:block;max-width:700px;margin-inline:auto}
    .settings-grid[data-focus] > :not([data-current]),
    [data-focus=commands] .project-setup,
    [data-focus=commands] .project-options > :not(.project-commands),
    [data-focus=sessions] .detail-section > :not(.stack,.stack ~ *) {display:none}
    .file-tree {overflow:auto}
  `
  // 这些容器只收集组件写出的 HTML。没有浏览器、文件系统或网络对象传入渲染上下文。
  let slots = {}
  const slot = key => slots[key] ||= {
    innerHTML:'', value:'', dataset:{}, querySelector:slot, querySelectorAll:()=>[],
    showModal(){}, remove(){}, scrollIntoView(){}, addEventListener(){}, focus(){}, closest:slot,
    setAttribute(key,value){this[key]=value},
    insertAdjacentHTML(pos,html){this.innerHTML=pos==='afterbegin'?html+this.innerHTML:this.innerHTML+html},
    append(html){this.innerHTML+=html},
    replaceChildren(html){this.innerHTML=String(html)}
  }
  // 字段编辑器按层级拼接容器。这里只记下静态内容，不读取实际控件。
  function createElement(tag){
    return {
      ...slot('容器'),dataset:{},children:[],
      get childElementCount(){return this.children.length+Number(!!this.innerHTML)},
      append(...children){for(const child of children)child.parentElement=this;this.children.push(...children)},
      replaceChildren(...children){this.children=children},
      querySelector(key){
        if(key==='select')return {value:this.innerHTML.match(/<option value="([^"]*)" selected/)?.[1]}
        return slot(key)
      },
      toString(){
        if(this.hidden)return ''
        return `<${tag} class="${this.className}">${this.innerHTML}${this.children.join('')}</${tag}>`
      }
    }
  }
  const now = new Date(2026,11,29,10,40).getTime()
  const ago = minutes => new Date(now-minutes*60000).toISOString()
  let seq = 0
  const ui = createContext({
    MarkdownIt, URLSearchParams, AbortController, structuredClone,
    Date: class extends Date {static now(){return now}},
    document:{createElement,querySelector:key=>key==='#runtime-settings'&&!slot('#main').innerHTML?null:slot(key), querySelectorAll:()=>[]},
  })
  // 每个模块在单独的函数内保留其私有变量，按依赖顺序提供导出的渲染函数。
  function load(name,extras=[]){
    const exports = [...extras]
    const code=web(name+'.js')
      .replace(/^import [\s\S]*? from '[^']+'$/gm,'')
      .replace(/^export ((?:async )?(?:function|const) ([\w$]+))/gm,(_,decl,key)=>{exports.push(key);return decl})
      .replace("localStorage.getItem('vk-view') || ","")
      .replace(/const uid = .*$/m,'const uid = nextId')
    const rendered=runInContext(`(()=>{${code}\nreturn {${exports.join(',')}}})()`,ui,{filename:'web/'+name+'.js'})
    Object.assign(ui,rendered)
  }
  ui.nextId=()=>String(++seq)
  load('icons')
  load('ui')
  const S=ui.S=ui.state
  for(const name of ['board','detail','model-options','supplier-forms','fields','project-setup','forms','monitor','files','manage-forms','clients','manage','suppliers','maintenance','settings'])load(name)
  load('catalog',['blueprintForm','verificationForm','copyOperation','operationForm','typeForm'])
  load('pages',['group'])
  const {icon,esc}=ui
  const project={id:'cloud',name:'云舟商城',defaultProfileId:'dev',path:'/workspace/yunzhou',description:'订单、优惠券与移动端体验',commands:[{id:'test',name:'单元测试',program:'npm',args:['test']}]}
  const profiles=[['dev','功能开发','codex'],['check','代码审查','claude']].map(([id,name,provider])=>({id,name,value:{provider}}))
  const providers=[['codex','Codex','0.118.0'],['claude','Claude Code','2.1.20'],['gemini','Gemini CLI','0.25.0'],['opencode','OpenCode','']].map(([id,name,version],i)=>({
    id,name,available:!!version,launches:{items:[]},executable:version?'/opt/agents/'+id:'',
    managed:version?{version}:null,defaultSupplierId:i<2?'gateway':'',package:id,
    protocols:[['responses'],['anthropic'],['gemini'],['openai']][i]
  }))
  const baseUrl='https://gateway.example.com/v1'
  const suppliers=[{id:'gateway',name:'研发网关',keyEnv:'TEAM_API_KEY',baseUrl,defaultModel:'gpt-5.4',
    clients:{codex:{baseUrl,protocol:'responses',models:['gpt-5.4']},claude:{baseUrl,protocol:'anthropic',models:['claude-sonnet-4-6']}},
    catalog:[{id:'gpt-5.4',contextWindow:400000,maxOutputTokens:128000,reasoning:true},{id:'claude-sonnet-4-6',contextWindow:200000,maxOutputTokens:64000,reasoning:true}]
  }]
  const extensions=[
    {id:'repo',name:'代码仓库',kind:'mcp',transport:'http',source:'https://mcp.example.com',clients:['codex','claude']},
    {id:'lint',name:'代码规范',kind:'skill',source:'skills/code-style/SKILL.md',clients:['codex']}
  ]
  const runs=[[842,'export',3,'waiting',[128],4],[841,'dev',6,'running',[127],8],[840,'inventory',2,'waiting',[],14],[839,'dev',6,'failed',[127],45],[838,'dev',6,'completed',[126],54],[837,'dev',6,'stopped',[128],62]]
    .map(([id,blueprintId,version,status,taskIds,minutes])=>({id,blueprintId,version,status,taskIds,createdAt:ago(minutes)}))
  const requests=runs.filter(r=>r.status==='waiting').map((r,i)=>({
    id:'req'+i,kind:'choice',projectId:project.id,runId:r.id,createdAt:r.createdAt,stepId:i?5:4,taskIds:r.taskIds,
    multiple:!!i,prompt:i?'哪些建议需要加入看板？':'请选择导出范围'
  }))
  const blueprints=[['export','导出确认',3],['dev','默认开发',6],['inventory','项目盘点',2]]
    .map(([id,name,version])=>({id,name,savedVersion:version,activeVersion:version,enabled:true,activeRuns:1}))
  const operations=[['inventory','项目盘点','project',1],['export','导出确认','task',1],['review','代码审查','task',0]]
    .map(([id,name,target,listenerCount])=>({id,name,target,listenerCount,pinned:!!listenerCount,params:[{},{}],builtinKey:id==='inventory'}))
  operations[0].params=[{name:'需求文档',type:'text',rule:{default:'docs/prd.md'}},{name:'盘点代理',type:'agent',rule:{default:{resolve:'projectAgent'}}}]
  operations[1].params=[{name:'导出格式',type:'text',rule:{default:'CSV'}},{name:'参考任务',type:'task',rule:{default:{taskId:128}}}]
  const fields=names=>names.map(name=>({name,type:'text'}))
  const types=[{kind:'struct',id:'suggestion',name:'任务建议',fields:fields(['标题','内容','优先级','相关文件'])},{kind:'enum',id:'priority',name:'优先级',members:[{name:'高',value:'high'},{name:'普通',value:'normal'}]}]
  const builtins=[{kind:'struct',id:'task',name:'任务',fields:fields(['标识','标题','内容','状态'])},{kind:'struct',id:'agent',name:'代理',fields:fields(['客户端','供应商','模型'])}]
  const cards=[
    [131,'为订单增加批量备注','选中多笔订单后统一填写备注，保留已有内容。','todo',6],
    [130,'优化地址表单的校验提示','在对应字段下显示错误，提交后保留已填写的内容。','todo',28],
    [129,'搜索结果支持按库存筛选','无库存的商品可单独查看。','todo',1440],
    [128,'订单列表支持导出 CSV','支持按时间与订单状态筛选，保留当前排序。','doing',0],
    [127,'补齐优惠券过期校验','结算时重新核对有效期，过期后恢复原价。','doing',8],
    [125,'收货地址支持一键复制','复制完整的收货人、电话和地址。','doing',16],
    [126,'统一移动端空状态','购物车与订单列表使用一致的空状态插图。','done',60],
    [124,'补全退款进度说明','展示发起、审核与到账时间。','done',120],
    [123,'修正商品图片裁切','不同尺寸缩略图采用统一比例。','done',1440],
    [119,'订单号支持复制','点击编号旁的按钮即可复制。','done',10080,true],
    [114,'合并发票抬头入口','将个人和企业抬头放在同一处。','todo',43200,true]
  ].map(([id,title,content,status,minutes,archived])=>({
    task:{id,title,content,status,projectId:project.id,updatedAt:ago(minutes),createdAt:ago(minutes+1200),archivedAt:archived?ago(minutes):null},
    requestIds:requests.filter(x=>x.taskIds.includes(id)).map(x=>x.id),
    activeRuns:runs.slice(0,3).filter(r=>r.taskIds.includes(id))
  }))
  Object.assign(S,{project,projects:[project,{id:'docs',name:'文档站'},{id:'lib',name:'组件库'}],cards,profiles,providers,suppliers,requests,blueprints,catalog:{operations,types},builtins,
    query:new URLSearchParams(),session:{local:true},data:{extensions,concurrency:4,activeAgents:2,timeout:'30m',version:'dev',projectsDir:'/workspace'}})
  const header=body('index.html').split('<main')[0]
    .replace('class="connection"','class="connection online"').replace('正在连接','已连接')
    .replace(/data-icon="(\w+)"([^>]*)>/g,(_,key,rest)=>'data-icon="'+key+'"'+rest+'>'+icon(key))
    .replace('aria-label="切换主题">','aria-label="切换主题">'+icon('moon'))
  function navLinks(active){
    return Object.entries(ui.pages).map(([key,[name,glyph]])=>
      `<a ${key===active?'aria-current="page"':''}>${icon(glyph)}${name}${key==='requests'?'<span class="counter">2</span>':''}</a>`).join('')
  }
  function shell(content,active='board'){
    const bar=active==='settings'?header.replace('id="settings-link"','id="settings-link" aria-current="page"'):header
    return bar.replace('</nav>',navLinks(active)+'</nav>')+`<main class="frame" id="main">${content}</main>`
  }
  docs['x-nav']=`<div class="baseline-navigation"><nav aria-label="主导航">${navLinks('board')}</nav>${ui.projectPicker()}</div>`
  docs['x-project']=`<div class="baseline-navigation">${ui.projectPicker()}</div>`
  // 复用现版卡片、列表、空状态和任务抽屉。只收集组件的首帧，不绑定事件。
  for(const id of ['board','list','archive','emptyBoard']){
    S.view=id==='list'?'list':'board'
    S.archived=id==='archive'
    S.cards=id==='emptyBoard'?[]:cards
    slots={}
    ui.renderTasks()
    docs[id]=shell(ui.boardPage()
      .replace('id="total">','id="total">'+slot('#total').textContent)
      .replace('class="capacity" data-do="system" title="查看运行状态"></button>','class="capacity" data-do="system" title="查看运行状态">'+slot('.capacity').innerHTML+'</button>')
      .replace('<span id="project-requests"></span>',slot('#project-requests').innerHTML)
      .replace('<section id="tasks"',`<section class="${slot('#tasks').className}" id="tasks"`)
      .replace('aria-label="项目任务"></section>','aria-label="项目任务">'+slot('#tasks').innerHTML+'</section>'))
  }
  // 原生选单无法在只读页面内自动展开，沿用项目切换器的选项和选中项。
  docs.projects=docs.board.replace(/<select id="project"[^>]*>([\s\S]*?)<\/select>/,(control,options)=>{
    const menu=options.replace(/<option ([^>]*)>([^<]*)<\/option>/g,(_,attrs,name)=>
      `<span role="option" aria-selected="${attrs.includes(' selected')}">${name}</span>`)
    return control+'<span class="baseline-projects" role="listbox" aria-label="切换项目">'+menu+'</span>'
  })
  Object.assign(S,{cards,archived:false,view:'board',page:'task',id:'128'})
  const detail={card:cards[3],runs:runs.filter(x=>x.taskIds.includes(128)),
    sessions:[{name:'功能开发',provider:'codex',id:'98eb47a2',updatedAt:ago(4)},{name:'代码审查',provider:'claude',id:'ba6383d4',updatedAt:ago(1020),directoryChanged:true}],
    results:[{runId:842,stepId:3,finishedAt:ago(4),outputs:{text:'已找到订单页的筛选条件。可复用**时间和订单状态**。',session:{id:'98eb47a2'}}},
      {runId:837,stepId:2,finishedAt:ago(60),outputs:{comparison:{title:'导出范围',before:'所有订单',after:'当前筛选结果'}}}],
    legacy:{status:'done',result:'已补齐订单筛选逻辑和测试。',events:[{actor:'Codex',at:ago(2880),text:'完成开发',kind:'result'}]}}
  for(const [id,tab] of Object.entries({task:'overview',sessions:'overview',taskRuns:'runs',delivery:'results',legacy:'legacy'})){
    S.tab=tab
    await ui.renderDetail('128',tab,detail)
    docs[id]=docs.board+`<dialog open class="drawer" id="task" data-focus="${id}">${slot('#task').innerHTML}</dialog>`
  }
  docs.welcome=shell(ui.onboarding().replace('/welcome.svg',svg('welcome.svg')))
  docs.login='<style>'+web('login.css')+'</style>'+body('login.html').replace(/ action="[^"]+"/,'').replace(/<noscript>.*?<\/noscript>/,'').replace('aria-controls="password">','aria-controls="password">'+icon('eye'))
  docs.requests=shell(ui.requestsPage(),'requests')
  S.page='history'
  const event={event:{id:'ev842',projectId:project.id,task:cards[3].task,operationName:'导出确认',createdAt:ago(4),source:'user'},runs:[runs[0]]}
  const group={event:{id:'ev839',projectId:project.id,task:cards[4].task,kind:'task.added',createdAt:ago(45),source:'user'},runs:[runs[3],{...runs[1],retryOf:839}]}
  docs.history=shell(ui.historyPage().replace('<div id="history"></div>','<div class="history-list">'+runs.map(ui.runRow).join('')+'</div>'),'history')
  S.query.set('events','1')
  docs.events=shell(ui.historyPage().replace('<div id="history"></div>','<div class="stack">'+ui.group(event)+ui.group(group)+'</div>'),'history')
  docs.event=shell(ui.eventPage(event),'history')
  S.query.delete('events')
  S.page='monitor'
  const steps=[['waiting','选择导出范围',4],['running','调用开发代理',3],['waiting','挑选任务建议',5],['failed','调用开发代理',3]].map(([state,label,stepId],i)=>{
    const r=runs[i],task=cards.find(c=>c.task.id===r.taskIds[0])?.task
    return {state,label,stepId,runId:r.id,at:r.createdAt,projectName:project.name,blueprintName:ui.graphName(r.blueprintId),version:r.version,taskId:task?.id,taskTitle:task?.title,reason:i===3?'调用超时，已达到 30 分钟上限':''}
  })
  const monitor=ui.monitorContent(S.query,{steps,total:4,offset:0,limit:50,counts:{running:1,waiting:2,queued:0,blocked:0,failed:1},usage:[{provider:'codex',calls:32,durationMs:4320000,usageCalls:31,totalTokens:126480},{provider:'claude',calls:8,durationMs:1608000,usageCalls:8,totalTokens:41230}]})
  docs.monitor=shell(ui.historyPage().replace('<div id="monitor"></div>',monitor),'history')
  for(const page of ['blueprints','operations','types']){
    S.page=page
    docs[page]=shell(ui.catalogPage(),'blueprints')
  }

  // 文件目录和编辑区在现版中逐项创建，保留外壳与样式，按相同结构填入示例内容。
  ui.request=()=>[]
  const main=slot('#main')
  ui.renderFiles(main)
  const tree=[['docs',true],['src',true],['tests',true],['README.md'],['package.json'],['logo.svg'],['notify.wav'],['export.webm'],['orders.zip']]
  for(const [id,current] of Object.entries({emptyFiles:'',files:'README.md',binary:'orders.zip',image:'logo.svg',audio:'notify.wav',video:'export.webm'})){
    const list=tree.map(([name,dir])=>`<button ${dir?'aria-expanded="false"':'class="file-leaf"'} ${current===name?'aria-current="true"':''}>${dir?icon('right',13):''}${icon(dir?'folder':'file',16)}<span>${name}</span></button>`).join('')
    const text=id==='files'
    const content={
      files:'<textarea wrap="off" readonly># 云舟商城\n\n订单、优惠券与移动端体验。\n\n## 本地开发\n\nnpm install\nnpm run dev\n\n## 运行测试\n\nnpm test</textarea>',
      image:'<img alt="logo.svg" src="'+logo+'">',
      audio:'<audio controls src="REVIEW_AUDIO"></audio>',
      video:'<video controls src="REVIEW_VIDEO"></video>',
      binary:ui.empty('file','无法预览此文件','请下载后使用本地应用打开。')
    }[id]||''
    const view=`<div class="file-bar"><strong>${current}</strong><a class="icon-btn">${icon('download')}</a>${text?'<small></small><button disabled class="btn primary compact">'+icon('save',15)+'保存</button>':''}</div><div class="file-body">${content}</div>`
    let page=main.innerHTML.replace('<div class="file-tree"></div>','<div class="file-tree">'+list+'</div>')
    if(current)page=page.replace(/<section class="file-view">[\s\S]*?<\/section>/,'<section class="file-view">'+view+'</section>')
    docs[id]=shell(page,'files')
  }
  for(const id of ['agents','clients','extensions','skills']){
    S.page=['extensions','skills'].includes(id)?'extensions':'agents'
    S.id=id
    slots={}
    ui.renderManager(slot('#main'),true)
    docs[id]=shell(slot('#main').innerHTML.replace('id="manage-results">','id="manage-results">'+slot('#manage-results').innerHTML),'agents')
  }
  slots={}
  S.id='gateway'
  ui.renderSuppliers(slot('#main'),true)
  docs.suppliers=shell(slot('#main').innerHTML
    .replace('class="supplier-list">','class="supplier-list">'+slot('.supplier-list').innerHTML)
    .replace('id="model-results">','id="model-results">'+slot('#model-results').innerHTML),'suppliers')

  slots={}
  ui.request=()=>({databaseBytes:80740352,walBytes:8192,records:{events:316,runs:842,steps:4256,logs:7458,interactions:172,versions:35},eligible:{events:62,runs:145,steps:817,logs:1293}})
  ui.renderSettings(slot('#main'),{defaultAgent:'codex',concurrency:4,timeout:'30m',chainLimit:100,retentionDays:30,projectsDir:'/workspace',importDir:'/config'},[{name:'TEAM_API_KEY',saved:true,environment:false},{name:'ANTHROPIC_API_KEY',environment:true}])
  await Promise.resolve()
  let settings=slot('#main').innerHTML
  for(const key of ['runtime-settings','key-list','storage','backup']){
    settings=settings.replace(new RegExp('id="'+key+'"[^>]*>'),match=>match+slot('#'+key).innerHTML)
  }
  settings=settings.replace('正在统计…',slot('.storage-stats').innerHTML)
  docs.settings=shell(settings,'settings')
  // 原版多个入口共用长页。静态预览只截取目标板块，让窄屏也能直接读到该区域。
  for(const key of ['keys','storage','backup']){
    docs[key]=docs.settings.replace('class="settings-grid"',`class="settings-grid" data-focus="${key}"`)
      .replace(`aria-labelledby="${key}-title"`,`aria-labelledby="${key}-title" data-current`)
  }
  slot('form').elements={days:{value:30}}
  await slot('form').onsubmit({preventDefault(){}})
  docs.cleanup=docs.storage.replace('class="cleanup-result" role="status">','class="cleanup-result" role="status">'+slot('.cleanup-result').textContent)
  // 现版弹窗复用对应组件。静态预览将 dialog[open] 固定在原页面前景。
  function modal(id,base='board',edit=html=>html){
    const dialog=slot('#modal')
    docs[id]=docs[base]+`<dialog id="modal" open class="${dialog.className}">${edit(dialog.innerHTML)}</dialog>`
  }
  ui.taskEditor()
  modal('newTask')
  ui.FormData=class {}
  ui.taskEditor(cards[3].task)
  modal('editTask')
  ui.confirmAction('删除任务？','将删除「'+cards[3].task.title+'」并保留执行记录。删除后无法恢复。','删除任务')
  docs.deleteTask=docs.board+'<dialog open class="small">'+slot('#confirm').innerHTML+'</dialog>'
  ui.keyboardHelp();modal('shortcuts')
  ui.systemInfo(true);modal('system')
  ui.setupAgent('codex');modal('clientAuth','clients')
  ui.settingsActions['key-edit']({});modal('keyEdit','keys')
  ui.blueprintForm();modal('newBlueprint','blueprints')
  ui.verificationForm();modal('verification','blueprints')
  for(const op of operations.slice(0,2)){
    slot('.arguments').innerHTML=''
    await ui.triggerOperation(op,op.target==='task'?128:null)
    modal(op.target==='task'?'trigger':'projectTrigger','board',html=>html.replace('class="arguments">','class="arguments">'+slot('.arguments').innerHTML))
  }
  slot('#modal form').elements={kind:{value:'struct'}}
  await ui.copyOperation(operations[0]);modal('operationCopy','operations')
  ui.operationForm(operations[1])
  modal('operationEdit','operations',html=>html.replace('id="params">','id="params">'+slot('#params').innerHTML))
  ui.typeForm(types[0])
  modal('typeEdit','types',html=>html.replace('class="type-fields">','class="type-fields">'+slot('.type-fields').innerHTML))
  slot('#modal form').elements={file:slot('file')}
  slot('[data-do=backup-restore]').onclick()
  modal('restore','backup',html=>html.replace('type="submit"','type="submit" disabled'))
  const projectTabs=['blank','existing','clone'].map(mode=>({dataset:{mode},setAttribute(){}}))
  for(const [id,mode] of Object.entries({newProject:'blank',openProject:'existing',cloneProject:'clone',projectSettings:''})){
    slots={}
    slot('#modal form').elements=Object.fromEntries(['name','path','repository','branch','initGit'].map(k=>[k,slot(k)]))
    slot('.project-setup').querySelectorAll=()=>projectTabs
    ui.clearTimeout=()=>{}
    ui.projectEditor(mode?null:{...project,concurrency:0})
    if(mode)projectTabs.find(tab=>tab.dataset.mode===mode).onclick()
    const setup=slot('.project-setup').innerHTML
      .replace('data-mode="'+mode+'"','data-mode="'+mode+'" aria-pressed="true"')
      .replace('id="path-note">','id="path-note">'+slot('#path-note').textContent)
      .replace('class="clone-fields" hidden',mode==='clone'?'class="clone-fields"':'class="clone-fields" hidden')
      .replace('class="check-line row"',mode==='blank'?'class="check-line row"':'class="check-line row" hidden')
      .replace('placeholder="如，订单服务"','placeholder="'+esc(slot('name').placeholder||'如，订单服务')+'"')
      .replace('name="path"', 'name="path" placeholder="'+esc(slot('path').placeholder)+'"')
      .replace('for="project-path">项目目录','for="project-path">'+(slot('[for=project-path]').textContent||'项目目录'))
    modal(id,'board',html=>html.replace('class="project-setup stack">','class="project-setup stack">'+setup)
      .replace('class="project-commands stack">','class="project-commands stack">'+slot('.project-commands').innerHTML)
      .replace('class="command-list stack">','class="command-list stack">'+slot('.command-list').innerHTML)
      .replace('>创建项目</button>', '>'+slot('[type=submit]').textContent+'</button>'))
    if(mode==='blank'){
      let preview
      ui.setTimeout=fn=>{preview=fn}
      ui.post=async()=>({name:project.name+'-2',path:project.path+'-2',conflict:'项目名称和目标目录均已被占用'})
      slot('.project-suggestion').classList={toggle(){}}
      slot('name').value=project.name
      slot('path').value=project.path
      slot('path').oninput()
      await preview()
      docs.conflict=docs.newProject
        .replace('name="name" value=""',`name="name" value="${esc(project.name)}"`)
        .replace(/(name="path"[^>]*?)value=""/,`$1value="${esc(project.path)}"`)
        .replace('data-do="reset-path" hidden','data-do="reset-path"')
        .replace('默认位置为 '+S.data.projectsDir,slot('#path-note').textContent)
        .replace('class="project-suggestion" role="status">','class="project-suggestion conflict" role="status">'+slot('.project-suggestion').innerHTML)
    }
    if(mode==='existing'){
      let picker
      ui.document.body={append(dialog){picker=dialog}}
      slot('form').elements={address:slot('address')}
      const path=S.data.projectsDir
      ui.request=()=>({path,parent:'/',directories:['components','docs','storefront','yunzhou'].map(name=>path+'/'+name)})
      slot('[data-do=browse]').onclick()
      await Promise.resolve()
      const content=picker.innerHTML.replace('name="address"',`name="address" value="${esc(slot('address').value)}"`)
        .replace('aria-label="子目录">','aria-label="子目录">'+slot('.directory-list').innerHTML)
      docs.directory=docs.openProject+`<dialog open class="${picker.className}" aria-label="${picker['aria-label']}">${content}</dialog>`
    }
  }
  docs.commands=docs.projectSettings.replace('id="modal" open','id="modal" data-focus="commands" open')
    .replace('<details class="addon">','<details class="addon" open>')
  slots={}
  slot('#modal form').elements={reasoning:slot('reasoning'),reasoningEffort:slot('effort'),transport:slot('transport')}
  ui.modelEditor(suppliers[0],'gpt-5.4')
  modal('modelEdit','suppliers')
  ui.applySupplier(suppliers[0])
  modal('supplierApply','suppliers',html=>html.replace(/<div class="field"><label([^>]*)>所选代理配置的主模型[\s\S]*?<\/select><\/div><div class="field">[\s\S]*?<\/select><\/div>/,''))
  const skill={...extensions[1],description:'提交前检查改动范围。',content:'## 提交流程\n\n1. 核对订单相关改动\n2. 运行相关测试\n3. 总结影响范围'}
  const help=html=>html.replace('class="enabled-help">','class="enabled-help">'+slot('.enabled-help').textContent)
  ui.extensionEditor('skill',skill)
  modal('skillEdit','skills',help)
  ui.request=()=>skill
  await ui.skillPreview(skill.id)
  modal('skillView','skills')
  ui.extensionEditor('mcp',{...extensions[0],server:{transport:'http',url:extensions[0].source}})
  modal('mcpEdit','extensions',html=>help(html).replace('class="stack local-server"','class="stack local-server" hidden'))
  ui.importForm()
  modal('extImport','extensions')
  ui.document.querySelectorAll=selector=>selector==='.pick-ext:checked'?[{value:'repo'}]:[]
  ui.manageActions['extension-batch']()
  modal('extBatch','extensions')
  ui.document.querySelectorAll=()=>[]
  slots={}
  ui.api=()=>({current:'0.118.0',latest:'0.118.0',versions:['0.118.0','0.117.0']})
  await ui.clientActions['client-versions']({agent:'codex'})
  modal('install','clients',html=>html.replace('正在检查版本…',slot('#version-state').textContent))
  slot('[name=reasoningEffort]').options=[{}]
  slot('#modal form').elements={activeId:slot('activeId')}
  ui.launchEditor({...providers[0],launches:{activeId:'default',items:[{id:'default',name:'默认开发',config:'work'}]}})
  modal('launch','clients',html=>html.replace('</select>',slot('activeId').innerHTML+'</select>').replace('class="launch-fields stack">','class="launch-fields stack">'+slot('.launch-fields').innerHTML))
  ui.profileEditor(profiles[0])
  modal('agentEdit','agents',html=>html
    .replace('class="profile-control">','class="profile-control">'+slot('.profile-control').innerHTML)
    .replace('class="profile-links two-col">','class="profile-links two-col">'+slot('.profile-links').innerHTML)
    .replace('class="model-editor">','class="model-editor">'+slot('.model-editor').innerHTML)
    .replace('class="ability">','class="ability">'+slot('.ability').innerHTML))
  slots={}
  const form=slot('#modal form')
  form.elements=Object.fromEntries(['apiKey','keyEnv','keyMode','primary','auth','claude-auth','opencode-protocol'].map(k=>[k,slot(k)]))
  form.elements.keyMode.value='ref'
  form.elements.primary.value='responses'
  form.elements['opencode-protocol'].options=[]
  const checks=Object.keys(ui.protocols).map(value=>({...slot(value),value,checked:value==='anthropic'}))
  form.querySelectorAll=selector=>selector==='[name=protocols]'?checks:[]
  ui.request=()=>[{name:'TEAM_API_KEY',saved:true}]
  await ui.supplierEditor({...suppliers[0],protocols:['responses','anthropic']})
  modal('supplierEdit','suppliers',html=>html.replace('id="compatible" aria-live="polite">','id="compatible" aria-live="polite">'+slot('#compatible').innerHTML)
    .replace('<div class="check-line row">','<div class="check-line row" hidden>')
    .replace(/<div class="field">(?=<label[^>]*>API 密钥)/,'<div class="field" hidden>'))
  // 请求由固定值提供，组件显示真实的选项、确认按钮、断点信息及取消入口。
  const examples={
    answer:{itemType:'text',items:['当前筛选结果','全部订单']},
    answerMany:{min:1,max:2,itemType:'struct:suggestion',items:[{title:'导出文件名包含日期',content:'使用下单日期范围，方便区分文件。'},{title:'补充空订单提示',content:'无匹配订单时，说明如何调整筛选。'},{title:'记录导出历史',content:'在订单页显示近期导出时间和操作人。'}]},
    answerNext:{kind:'buttons',prompt:'检查完预览后，接下来要做什么？',buttons:[{id:'create',name:'生成文件'},{id:'edit',name:'调整字段'},{id:'analyse',name:'重新分析'}]},
    answerConfirm:{kind:'buttons',prompt:'确认采用当前 CSV 字段顺序？',buttons:[{id:'confirm',name:'确认'},{id:'reject',name:'拒绝'}]},
    breakpoint:{kind:'breakpoint',prompt:'请检查即将写入的导出参数',value:{format:'CSV',fields:['订单号','金额','状态'],rows:128,sort:'createdAt DESC'}},
    answerInput:{kind:'input',prompt:'请补充订单导出的验收要求',fields:[{name:'验收要求',type:'text',rule:{default:''}}]}
  }
  for(const [id,props] of Object.entries(examples)){
    slots={}
    const q={...requests[id==='answerMany'?1:0],state:'pending',...props}
    const run=runs.find(r=>r.id===q.runId)
    ui.request=key=>key.startsWith('requests/')?q:key.startsWith('runs/')?{run}:{blueprint:blueprints.find(b=>b.id===run.blueprintId),catalog:S.catalog}
    await ui.answerRequest(q.id)
    modal(id,'requests',html=>{
      let result=html.replace('<footer>','<footer>'+slot('footer').innerHTML).replace('class="arguments">','class="arguments">'+slot('.arguments').innerHTML)
      if(q.kind==='buttons')result=result.replace('<button type="submit" class="btn primary">继续执行</button>','')
      if(q.multiple)result=result.replace('</legend>',' · 已选 0 项</legend>').replace('<button type="submit"','<button disabled type="submit"')
      return result
    })
  }
  const flow=await baselineFlow({ui,S,slot,shell,load,ago})
  return {docs:{...docs,...flow.docs},css:css+'\n'+flow.css}
}
