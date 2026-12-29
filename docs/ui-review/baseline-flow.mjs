// 在现版组件使用的静态渲染上下文内生成蓝图编辑和执行参照。
import { source } from './reference.mjs'

export default async function baselineFlow({ui, S, slot, shell, load, ago}) {
  const docs = {}
  const css = ['studio','cards'].map(name=>source('web/blueprint/'+name+'.css')).join('\n') + `
    .baseline-flow-node {display:flex;align-items:center;height:100dvh;background:#141c31 radial-gradient(circle,#2e3a52 1px,transparent 1px) 0 0/16px 16px;padding:12px}
    .baseline-flow-node>svg {width:100%;height:100%;max-height:260px;min-width:0;display:block}
    .studio #graph {display:flex;align-items:center;overflow:auto;scrollbar-width:thin}
    .studio #graph > svg {width:100%;height:calc(100% - 115px);min-width:0;min-height:180px;flex:none}
    .studio #graph .bp-card {cursor:default}
    .studio #graph .bp-source,.studio #graph .bp-start {display:flex}
    .studio #graph .bp-card * {animation:none}
    .studio .review-static-caption {position:absolute;left:14px;bottom:62px;color:#c1cde7;font-size:11px;padding:3px 6px;background:#141c31d9;border-radius:4px}
    @media (max-width:1090px) {
      .studio .with-left.with-right #library {display:none}
    }
  `
  load('blueprint/document')
  load('blueprint/options',['fieldOptions'])
  for(const name of ['cards','config','versions']) load('blueprint/'+name)
  load('blueprint/palette',['library','search'])
  load('blueprint/inspector',['stepDetails'])
  load('blueprint/studio',['structure','header'])
  const {esc,icon,option,select,input,button} = ui
  // 直接读取现版菜单的分组、名称和顺序，运行时由项目生成的操作、变量和类型使用同一批示例。
  S.nodes = []
  let menu
  for(const line of source('internal/blueprint/library.go').split('\n')){
    const group = line.match(/\{"([^"]+)", "(\w+)", (true|false), \[\]nodeEntry/)
    if(group) menu = {group:group[1],style:group[2],open:group[3]==='true'}
    const entry = line.match(/^\s*\{"([a-z.]+)", "([^"]+)", (?:nil|Values)/)
    if(entry) S.nodes.push({kind:entry[1],name:entry[2],menu:{...menu,order:S.nodes.length,preset:entry[1].startsWith('array.')?{itemType:'task'}:{}}})
  }

  const variables = [
    {id:'settings',name:'导出设置',type:'struct:export',scope:'blueprint',initial:{format:'CSV',header:true}},
    {id:'tries',name:'修复次数',type:'int',scope:'run',initial:0},
    {id:'session',name:'开发会话',type:'session',scope:'branch',initial:null},
  ]
  S.catalog.types.push({id:'export',name:'导出配置',kind:'struct',fields:[
    {id:'format',type:'text',name:'导出格式'},{id:'header',type:'bool',name:'包含列名'},
  ]})
  S.builtins[0].fields = ['标识','标题','内容','状态'].map((name,i)=>({
    id:['id','title','content','status'][i],name,type:['int','text','text','enum:status'][i],
  }))
  S.builtins.push({kind:'enum',id:'status',name:'任务状态',members:[
    {value:'todo',name:'未完成'},{value:'doing',name:'进行中'},{value:'done',name:'已完成'},
  ]})
  const config = {
    args:[{id:'card',type:'task',name:'任务',rule:{optional:true},description:'当前任务'}],
    template:[{text:'分析「'},{input:'card',path:['title']},{text:'」的需求，列出可选的导出范围。\n'},{input:'card',path:['content']}],
    outputs:[{id:'choices',name:'候选项',type:'text[]',description:'导出范围'}],
  }
  const conditions = [
    {id:'first',type:'task',path:['status'],op:'eq'},
    {id:'second',type:'task',path:['title'],op:'contains'},
  ]
  const graph = ui.normalize({
    nodes:[
      {id:'start',kind:'event.operation',at:[0,28],config:{operationId:'export'}},
      {id:'test',kind:'branch',at:[223,28],label:'检查任务状态',config:{logic:'all',conditions}},
      {id:'profile',kind:'agent.profile',at:[275,322],config:{profileId:'dev'}},
      {id:'work',kind:'agent.call',at:[508,28],label:'分析导出范围',config},
      {id:'ask',kind:'ui.choose',at:[800,28],label:'选择导出范围',config:{itemType:'text',multiple:false}},
      {id:'error',kind:'ui.show',at:[800,330],label:'展示错误',config:{format:'plain'}},
    ],
    edges:[
      ['start','next','test','in'],['test','yes','work','in'],['work','next','ask','in'],['work','fail','error','in'],
      ['start','task','test','first.left'],['start','task','test','second.left'],
      ['profile','value','work','agent'],['start','task','work','card'],
      ['work','choices','ask','items'],['work','error','error','text'],
    ].map(([a,b,c,d])=>({kind:d==='in'?'exec':'data',from:[a,b],to:[c,d]})),variables,
  })
  // 引脚描述在正式应用中由服务端计算。此处按示例蓝图固定下来，仍交给现版节点组件排版。
  const port = (direction,id,name,type,initial) => ({
    direction,id,name,type,kind:type?'data':'exec',rule:initial===undefined?{optional:true}:{default:initial},
  })
  const enter = (...args)=>port('in',...args)
  const exit = (...args)=>port('out',...args)
  const action = enter('in','执行'), next = exit('next','成功'), fail = exit('fail','失败')
  const error = exit('error','错误信息','text')
  const layout = {
    start:{name:'导出确认',category:'event',ports:[exit('next','继续'),exit('task','目标任务','task'),exit('format','导出格式','text'),exit('reference','参考任务','task')]},
    test:{name:'检查任务状态',category:'action',ports:[action,exit('yes','真'),exit('no','假'),fail,error,
      enter('first.left','条件 1 左值','task'),enter('first.right','条件 1 比较值','enum:status','doing'),
      enter('second.left','条件 2 左值','task'),enter('second.right','条件 2 比较值','text','导出')]},
    profile:{name:'读取代理配置',category:'function',ports:[exit('value','值','agent')]},
    work:{name:'分析导出范围',category:'action',ports:[action,next,fail,
      enter('agent','代理','agent',{resolve:'projectAgent'}),enter('model','模型','text'),enter('prompt','提示词','text'),
      enter('mcpIds','MCP 服务','text[]'),enter('skillIds','技能','text[]'),enter('directory','工作目录','text'),
      enter('timeout','超时秒数','int',1800),enter('card','任务','task'),exit('session','会话','session'),
      exit('choices','候选项','text[]'),exit('raw','原始回复','text'),error]},
    ask:{name:'选择导出范围',category:'action',ports:[action,next,exit('cancel','取消'),fail,
      enter('prompt','提示语','text','请选择导出范围'),enter('items','候选项','text[]'),exit('selected','所选内容','text'),error]},
    error:{name:'展示错误',category:'action',ports:[action,next,fail,enter('text','内容','text',''),error]},
  }
  for (const n of graph.nodes) layout[n.id].kind=n.kind
  const current = {id:'export',name:'导出确认',projectId:'cloud',activeVersion:3,savedVersion:4,activeRuns:1,busy:true,enabled:true}
  function stateFor(id) {
    const failed = id==='runFailure', preview = id==='versions', run = id.startsWith('run')
    const g = structuredClone(graph)
    const head = failed ? {...current,id:'dev',name:'默认开发',savedVersion:6,activeVersion:6} : {...current}
    const desc = structuredClone(layout)
    if(failed) {
      const start = g.nodes[0]
      start.kind='event.task'
      start.config={event:'task.added'}
      desc.start={name:'任务添加',kind:start.kind,category:'event',ports:[exit('next','继续'),exit('task','变更后','task')]}
      desc.work.name=g.nodes[3].label='调用开发代理'
      g.nodes[3].config.template=[{text:'请实现下列需求。'},{input:'card',path:['content']}]
      desc.test.ports.find(p=>p.id==='second.right').rule.default='优惠券'
      desc.ask.name=g.nodes[4].label='确认开发结果'
    }
    if(id==='diagnostics') {
      desc.work.ports.find(p=>p.id==='choices').type='text'
      g.nodes[3].config.outputs[0].type='text'
    }
    if(id==='groups'){
      const c={id:'group',name:'确认导出',members:['work','ask'],ports:[]}
      ui.boundaries(g,desc,c)
      g.composites.push(c)
    }
    const runId=failed?839:842
    const at = seconds=>ago((failed?45:4)-seconds/60)
    const marks = [0,1,2,18.2,19]
    const steps = ['start','test','work','ask'].slice(0,failed?3:4).map((nodeId,i)=>({
      id:i+1,runId,nodeId,branchId:'a17c2',createdAt:at(marks[i]),
      phase:'succeeded',finishedAt:at(marks[i+1]),
    }))
    if(failed) Object.assign(steps[2],{phase:'failed',finishedAt:at(1802),error:{message:'调用超时，已达到 30 分钟上限',nodeId:'work'}})
    else Object.assign(steps[3],{phase:'waiting',finishedAt:null,requestId:'req0'})
    const detail = run ? {
      run:{id:runId,taskIds:[failed?127:128],status:failed?'failed':'waiting',version:head.activeVersion,
        createdAt:steps[0].createdAt,finishedAt:failed?ago(15):null},
      event:{id:'ev'+runId,kind:failed?'task.added':undefined,operationName:failed?undefined:'导出确认'},
      steps,joinCounts:{},retryIds:failed?[841]:[],childEventIds:[],
      branches:failed?[]:[{id:'a17c2',nodeId:'ask',phase:'waiting',waitingFor:'choice',stepId:4}],
    } : null
    const selected = {runStep:'work',runFailure:'work',runLogs:'ask',groups:'group',nodeConfig:'work',conditions:'test',wiring:'work',diagnostics:'ask'}[id]
    const s = {
      bid:head.id,id:run?runId:head.id,version:run||preview||id==='versionDiff'?head.activeVersion:head.savedVersion,
      g,layout:desc,head,preview,detail,readonly:run||preview,steps:run?steps:[],ids:selected?[selected]:[],
      stepId:steps.find(st=>st.nodeId===selected)?.id,live:[{variableId:'settings',value:{format:'CSV',header:true}}],
      catalog:S.catalog,baseCatalog:S.catalog,issues:[],undo:[],redo:[],saved:JSON.stringify(g),
    }
    if (id==='diagnostics') s.issues.push({nodeId:'ask',portId:'items',message:'候选项需要文本数组，当前收到文本。',expected:'text[]'})
    if (id==='versionDiff') s.saved=''
    s.view=ui.visibleGraph(g,desc)
    s.view.links=new Map()
    for(const n of s.view.nodes.values()){
      n.at=[n.at[0]*1.5,n.at[1]]
      s.view.links.set(n.id,new Map())
    }
    for(const e of s.view.edges) for(const [node,pin] of [e.from,e.to]) s.view.links.get(node).set(pin,e)
    return s
  }


  // nodeShape 提供原卡片内容、尺寸和每个端口坐标。用静态 SVG 补上 X6 在浏览器里绘制的连线和端点。
  function drawing(s,sample=false){
    const xy = new Map()
    const cards = [...s.view.nodes.values()].filter(n=>!sample || n.id==='ask').map(n=>{
      const {x,y,width,height,attrs,ports}=ui.nodeShape(s,n)
      const content = attrs.content
      const sockets = ports.items.map(p=>{
        const {x:dx,y:dy}=p.args
        xy.set(n.id+'-'+p.id,[x+dx,y+dy])
        const {mark,rim,tip}=p.attrs
        const shape = mark.d ? `<path d="${mark.d}"/>` : mark.rx ? `<rect x="-5" y="-5" width="10" height="10" rx="2"/>` : `<circle r="${mark.r}"/>`
        return `<g class="x6-port" transform="translate(${dx},${dy})"><title>${esc(tip.text)}</title>
          <circle r="${rim.r}" fill="${rim.fill}"/><g stroke="${mark.stroke}" stroke-width="2" stroke-linejoin="round" fill="${mark.fill}">${shape}</g></g>`
      }).join('')
      return `<g transform="translate(${x},${y})" class="x6-node${s.ids.includes(n.id)?' x6-node-selected':''}">
        <foreignObject width="${width}" height="${height}" overflow="visible">
          <div xmlns="http://www.w3.org/1999/xhtml" class="${content.class}" data-state="${content['data-state']}">${content.html}</div>
        </foreignObject>${sockets}</g>`
    })
    const edges=(sample?[]:s.view.edges).map(e=>{
      const [x,y]=xy.get(e.from.join('-')), [tx,ty]=xy.get(e.to.join('-'))
      const mid=(x+tx)/2
      const color=ui.pinColor(ui.portAt(s.view.nodes.get(e.from[0]),e.from[1]))
      const curve=e.from[0]==='start'&&e.to[0]!=='test'
        ? `C${x+45} ${y} ${x+25} 270 ${x+68} 270 H${tx-67} Q${tx-36} 270 ${tx-36} ${ty} H${tx}`
        : `C${mid} ${y} ${mid} ${ty} ${tx} ${ty}`
      return `<path fill="none" stroke="${color}" stroke-width="${e.kind==='exec'?3.2:2.7}" d="M${x} ${y} ${curve}"/>`
    })
    const viewBox=sample?'1186 14 370 204':'-25 -8 1590 560'
    return `<svg viewBox="${viewBox}" aria-label="现版蓝图画布静态示意">${edges.join('')}${cards.join('')}</svg>`
  }

  const revision = structuredClone(graph)
  revision.nodes[3].config.template[0].text='请评估「'
  revision.variables=revision.variables.slice(1)
  revision.edges=revision.edges.filter(e=>e.to[0]!=='error')
  revision.nodes.pop()
  const versions=[4,3,2,1].map((version,i)=>({version,createdAt:ago([1,180,360,1440][i])}))
  const latest = {g:revision,layout}
  const contents = key => slot(key).innerHTML
  const dialog = (html=contents('#modal')) => `<dialog id="modal" open class="${slot('#modal').className}">${html}</dialog>`
  const fill = (html,selector,value) => html.replace(selector,match=>match+value)
  function overlay(id,s){
    if(id==='nodeConfig'){
      ui.configureNode(s,'work')
      const options = [option('','选择输入或属性'),...['任务','任务.标题','任务.内容','任务.状态'].map(v=>option(v,v))].join('')
      const content=fill(contents('.node-config'),/<select [^>]*name="symbol"[^>]*>/,options)
        .replace(/^(<div class="stack">)(<p class="hint">.*?<\/p>)([\s\S]*)(<\/div>)$/,'$1$3$2$4')
      return dialog(fill(contents('#modal'),'class="node-config">',content))
    }
    if(id==='conditions'){
      // 条件行由浏览器逐行更新，静态参照用现版类型、属性、比较运算和表单组件填充同样的字段。
      const tests=conditions.map(c=>{
        const key=ui.properties(c.type).find(p=>p.path[0]===c.path[0])
        return `<div class="condition-entry subfields stack">
          <div class="row spread"><b>条件</b>${ui.iconButton('delete-condition','移除条件','close')}</div>
          ${select('left','左值类型',ui.typeChoices(c.type))}
          <div class="two-col">${select('path','比较字段',ui.fieldOptions(c.type,c.path))}
          ${select('op','比较方式',ui.operators(key.type,c.op))}</div></div>`
      }).join('')
      const body=input('label','显示名称',layout.test.name,'placeholder="留空使用默认名称"')+
        '<div class="node-config"><div class="stack">'+
        select('mode','判断方式',option('simple','使用逻辑输入')+option('advanced','组合条件','advanced'))+
        '<div class="conditions stack">'+select('logic','组合条件',option('all','全部满足','all')+option('any','满足任意一个'))+
        '<div class="condition-rows stack">'+tests+'</div>'+button('add-condition','添加条件','plus','btn compact')+
        '<small>在节点上填写比较值或连接数据。判断范围时可以组合上下限两个条件。</small></div></div></div>'
      ui.modalForm('配置 · '+layout.test.name,body,'应用到画布',null,'editor')
      return dialog()
    }
    if(id==='groups'){
      ui.boundaryForm(s,'group')
      return dialog()
    }
    if(id==='liveVariable'){
      slot('#modal form').elements={property:{value:'0'}}
      slot('footer').innerHTML=''
      ui.liveForm(s,'settings')
      return dialog(fill(fill(contents('#modal'),'class="slot">',contents('.slot')),'<footer>',contents('footer')))
    }
    if(id==='versionDiff'){
      const changes=ui.graphChanges(latest,s).replace('<details class="values">','<details class="values" open>')
      ui.showModal('蓝图已更新至 v4',`<div class="modal-body">
        <p>草稿已保留。保存为新版本会采用整份草稿，不会自动合并他人的修改。</p>
        <h3>v4 → 当前草稿</h3>${changes}</div>
        <footer>${button('close','返回')}${button('load-latest','载入新版','refresh')}
          ${button('publish-draft','将草稿保存为新版','save','btn primary')}</footer>`,'editor')
      return dialog()
    }
    return ''
  }

  async function inspection(s) {
    ui.inspect(s)
    if(!s.detail || !s.stepId) return contents('#inspection')
    const step=s.steps.find(x=>x.id===s.stepId)
    const folder='/workspace/yunzhou'
    const failed=!!step.error
    const payload=step.nodeId==='work' ? {
      inputs:{card:s.detail.run.taskIds[0],agent:'功能开发',timeout:1800},
      outputs:failed ? {error:step.error.message} : {choices:['当前筛选结果','全部订单'],session:'dev-128'},
      functions:{projectPath:folder},logs:[{kind:'progress',createdAt:step.createdAt,message:'正在调用开发代理'}],
      call:{
        requested:{agent:{provider:'codex'},source:'profile',profileName:'功能开发',effectiveModel:'gpt-5.4',
          directory:folder,timeout:1800,prompt:failed?'补齐优惠券过期校验':'列出订单列表可选的导出范围。'},
        reported:failed ? {} : {model:'gpt-5.4',calls:1,usageCalls:1,durationMs:16200,summary:'已整理当前筛选结果和全部订单两种范围。',usage:{inputTokens:3276,outputTokens:684,totalTokens:3960}},
      },
    } : {
      inputs:{prompt:'请选择导出范围',items:['当前筛选结果','全部订单']},outputs:{},
      logs:['读取候选项，共 2 项','已创建选择请求','等待用户回答'].map((message,i)=>({message,createdAt:ago(4-(18+i)/60),kind:'progress'})),
    }
    const holder={dataset:{id:String(s.stepId)},isConnected:true}
    ui.request=()=>({step,...payload})
    await ui.stepDetails(s,holder,0,[])
    return fill(contents('#inspection'),/<div class="stack" id="step-output"[^>]*>/,holder.innerHTML)
  }

  const palette = () => `<div class="palette-tabs" role="group" aria-label="节点分类">
    <button type="button" data-kind="flow" aria-pressed="true">${icon('workflow',16)}流程</button>
    <button type="button" data-kind="data" aria-pressed="false">${icon('braces',16)}数据</button>
    </div>${ui.search}` + ui.library(ui.palette({g:graph}).filter(item=>['action','event'].includes(item.style)),['事件入口','任务管理'])
  slot('#version').classList={toggle(){}}
  // 步骤结果等示例数据由上面的静态渲染器在对应容器中插入。
  ui.$=selector=>selector==='#step-output'||selector==='[name=visit]' ? null : slot(selector)
  for(const id of ['run','runStep','runLogs','runFailure','blueprint','palette','nodeConfig','conditions','wiring','groups','variables','liveVariable','diagnostics','versions','versionDiff']){
    const s=stateFor(id)
    const variable=id==='variables'||id==='liveVariable'
    const left=id==='palette'||variable||s.preview||id==='runStep'
    const right=!!s.detail || ['wiring','diagnostics','groups'].includes(id)
    slot('#dirty').textContent=''
    ui.header(s)
    let html=ui.structure(s)
      .replace('<h1></h1>','<h1>'+esc(slot('.graph-title h1').textContent)+'</h1>')
      .replace('<span id="enabled"></span>','<span id="enabled">'+contents('#enabled')+'</span>')
      .replace('<b id="dirty"></b>','<b id="dirty">'+esc(slot('#dirty').textContent)+'</b>')
      .replace('<div id="version"></div>','<div id="version" class="'+(s.head.savedVersion===s.head.activeVersion?'':'pending')+'">'+esc(slot('#version').textContent)+'</div>')
      .replace('id="studio-actions" class="actions wrap">','id="studio-actions" class="actions wrap">'+contents('#studio-actions'))
      .replace('class="workspace"','class="workspace'+(left?' with-left':'')+(right?' with-right':'')+'"')
      .replace('id="graph"></div>','id="graph">'+drawing(s)+'</div><span class="review-static-caption">示例蓝图，连线与缩放为静态示意</span>')
      .replace('aria-label="定位节点">','aria-label="定位节点">'+option('','定位节点')+s.g.nodes.map(n=>option(n.id,s.layout[n.id].name)).join(''))
      .replace('>100%</button>',right||left?'>62%</button>':'>78%</button>')
    if(contents('#issues')) html=html.replace('id="issues" hidden>','id="issues">'+contents('#issues'))
    if(!s.readonly) for(const key of ['undo','redo','paste','copy-nodes','delete-nodes','group']){
      if(slot('.edit-tools [data-do='+key+']').disabled) html=html.replace('data-do="'+key+'"','disabled data-do="'+key+'"')
    }
    if(left){
      html=html.replace('id="library"','id="library" class="docked"')
        .replace('aria-pressed="false" data-panel="'+Number(variable)+'"','aria-pressed="true" data-panel="'+Number(variable)+'"')
      if(variable){
        ui.variableList(s)
        html=html.replace('<div id="palette"','<div hidden id="palette"')
          .replace('id="variables" class="side-scroll stack" hidden>','id="variables" class="side-scroll stack">'+contents('#variables'))
          .replace('aria-label="节点库">\n      <div class="side-head">','aria-label="变量">\n      <div class="side-head">')
          .replace(icon('layers',17)+'节点库</b>',icon('cube',17)+'变量</b>')
      }else if(s.preview){
        ui.request=key=>key.endsWith('/versions') ? versions : {blueprint:s.head,graph:revision,catalog:S.catalog}
        ui.post=()=>layout
        slot('[name=compareVersion]').value='4'
        await ui.versionPanel(s)
        const versionsHTML=fill(contents('#versions'),'aria-live="polite">',contents('[aria-live]'))
        html=fill(html,'id="versions" class="side-scroll">',versionsHTML)
      }else if(s.detail){
        ui.timeline(s)
        html=fill(html,'id="timeline" class="side-scroll">',contents('#timeline'))
      }else html=fill(html,'id="palette" class="side-scroll">',palette())
    }
    if(right){
      html=html.replace('id="inspector"','id="inspector" class="docked"')
        .replace('aria-pressed="false" aria-controls="inspector"','aria-pressed="true" aria-controls="inspector"')
      html=fill(html,'id="inspection" class="side-scroll stack">',await inspection(s))
    }
    docs[id]=shell(html,s.detail?'history':'blueprints').replace('<main class="frame"','<main class="frame studio"')+overlay(id,s)
  }
  docs['x-outlets']='<div class="baseline-flow-node">'+drawing(stateFor('blueprint'),true)+'</div>'
  return {docs,css}
}
